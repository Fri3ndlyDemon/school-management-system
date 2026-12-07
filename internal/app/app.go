// Package app builds the whole application (repositories, services, handlers and routes)
// so that main.go and the integration tests start exactly the same thing.
package app

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"school-management-system/internal/config"
	"school-management-system/internal/middleware"
	"school-management-system/internal/repository"
	"school-management-system/internal/service"
	"school-management-system/internal/web/handler"
)

type Options struct {
	TemplatesDir string
	StaticDir    string
	UploadsDir   string // base folder; resources and submissions get their own sub-folders
}

func DefaultOptions() Options {
	return Options{
		TemplatesDir: "internal/web/templates",
		StaticDir:    "internal/web/static",
		UploadsDir:   "uploads",
	}
}

type App struct {
	Handler http.Handler
	Proxy   *service.ProxyEngine
	Users   *service.UserService
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func New(db *sql.DB, cfg *config.Config, opt Options) (*App, error) {
	render, err := handler.NewRenderer(opt.TemplatesDir)
	if err != nil {
		return nil, err
	}

	// repositories
	userRepo := repository.NewUserRepository(db)
	scheduleRepo := repository.NewScheduleRepository(db)
	adminRepo := repository.NewAdminRepository(db)
	teacherRepo := repository.NewTeacherRepository(db)
	studentRepo := repository.NewStudentRepository(db)
	chatRepo := repository.NewChatRepository(db)
	resourceRepo := repository.NewResourceRepository(db)
	submissionRepo := repository.NewSubmissionRepository(db)
	reportRepo := repository.NewReportRepository(db)
	examRepo := repository.NewExamRepository(db)

	// services
	authService := service.NewAuthService(cfg.JWTSecret)
	userService := service.NewUserService(userRepo)
	notifier := service.NewNotificationService(db)
	chatService := service.NewChatService(chatRepo)
	scheduleService := service.NewScheduleService(scheduleRepo, userRepo)
	adminService := service.NewAdminService(adminRepo, userRepo)
	proxyEngine := service.NewProxyEngine(db, notifier)
	teacherService := service.NewTeacherService(teacherRepo, chatService, notifier)
	studentService := service.NewStudentService(studentRepo)
	resourceService := service.NewResourceService(resourceRepo, teacherRepo, notifier, service.NewFileStore(opt.UploadsDir+"/resources"))
	submissionService := service.NewSubmissionService(submissionRepo, teacherRepo, userRepo, service.NewFileStore(opt.UploadsDir+"/submissions"), notifier)
	reportService := service.NewReportService(reportRepo, teacherRepo)
	importService := service.NewImportService(userService, adminRepo)
	limiter := service.NewLoginLimiter()
	fileStore := service.NewFileStore(opt.UploadsDir + "/exams")
	examService := service.NewExamService(examRepo, teacherRepo, fileStore, notifier, cfg.JWTSecret)

	// handlers
	authHandler := handler.NewAuthHandler(authService, userService, render, limiter, cfg.CookieSecure, cfg.TrustProxy)
	dashboardHandler := handler.NewDashboardHandler(render, userService, adminService, teacherService, studentService, notifier, resourceService, reportService)
	adminHandler := handler.NewAdminHandler(userService, adminService, scheduleService, proxyEngine, chatService, notifier, importService, resourceService)
	teacherHandler := handler.NewTeacherHandler(teacherService)
	chatHandler := handler.NewChatHandler(chatService, render)
	commonHandler := handler.NewCommonHandler(userService, notifier)
	resourceHandler := handler.NewResourceHandler(resourceService)
	submissionHandler := handler.NewSubmissionHandler(submissionService, render)
	reportHandler := handler.NewReportHandler(reportService)
	examHandler := handler.NewExamHandler(examService, teacherService, studentService, render)

	ctx := context.Background()
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				examService.RunMaintenance(ctx)
			}
		}
	}()

	auth := middleware.AuthMiddleware(authService, userService)
	guard := func(h http.HandlerFunc, roles ...string) http.Handler {
		return auth(middleware.RequireRole(roles...)(h))
	}
	everyone := []string{"admin", "teacher", "student"}

	mux := http.NewServeMux()

	// --- public ---
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir(opt.StaticDir))))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := db.PingContext(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /login", authHandler.LoginPage)
	mux.HandleFunc("POST /api/auth/login", authHandler.Login)
	mux.HandleFunc("POST /logout", authHandler.Logout)

	// --- any logged-in user ---
	mux.Handle("GET /change-password", guard(authHandler.ChangePasswordPage, everyone...))
	mux.Handle("GET /dashboard", guard(dashboardHandler.Render, everyone...))
	mux.Handle("GET /channels", guard(chatHandler.View, everyone...))
	mux.Handle("POST /channels/message", guard(chatHandler.Post, everyone...))
	mux.Handle("POST /api/notifications/read", guard(commonHandler.MarkNotificationsRead, everyone...))
	mux.Handle("POST /api/account/password", guard(commonHandler.ChangePassword, everyone...))
	mux.Handle("GET /resources/{id}/download", guard(resourceHandler.Download, everyone...))
	mux.Handle("GET /submissions/{id}/download", guard(submissionHandler.Download, everyone...))
	mux.Handle("GET /exams/{attemptID}/questions/{questionID}/work", guard(examHandler.DownloadWorkImage, everyone...))

	// --- admin ---
	mux.Handle("POST /api/admin/onboarding", guard(adminHandler.HandleOnboarding, "admin"))
	mux.Handle("POST /api/admin/users/update", guard(adminHandler.HandleUserUpdate, "admin"))
	mux.Handle("POST /api/admin/users/active", guard(adminHandler.HandleUserActive, "admin"))
	mux.Handle("POST /api/admin/users/reset-password", guard(adminHandler.HandleUserReset, "admin"))
	mux.Handle("POST /api/admin/import/users", guard(adminHandler.HandleImportUsers, "admin"))
	mux.Handle("POST /api/admin/import/enrollments", guard(adminHandler.HandleImportEnrollments, "admin"))
	mux.Handle("POST /api/admin/courses", guard(adminHandler.HandleCourseCreation, "admin"))
	mux.Handle("POST /api/admin/courses/update", guard(adminHandler.HandleCourseUpdate, "admin"))
	mux.Handle("POST /api/admin/courses/delete", guard(adminHandler.HandleCourseDelete, "admin"))
	mux.Handle("POST /api/admin/enrollments", guard(adminHandler.HandleEnroll, "admin"))
	mux.Handle("POST /api/admin/enrollments/remove", guard(adminHandler.HandleUnenroll, "admin"))
	mux.Handle("POST /api/admin/schedules", guard(adminHandler.HandleScheduleCreation, "admin"))
	mux.Handle("POST /api/admin/schedules/delete", guard(adminHandler.HandleScheduleDelete, "admin"))
	mux.Handle("POST /api/admin/leaves", guard(adminHandler.HandleLeaveSubmission, "admin"))
	mux.Handle("POST /api/admin/leaves/delete", guard(adminHandler.HandleLeaveDelete, "admin"))
	mux.Handle("POST /api/admin/announce", guard(adminHandler.PostAnnouncement, "admin"))
	mux.Handle("POST /api/admin/resources/delete", guard(adminHandler.HandleResourceDelete, "admin"))
	mux.Handle("GET /api/admin/reports/student.csv", guard(reportHandler.StudentCSV, "admin"))

	// --- teacher ---
	mux.Handle("GET /api/teacher/roster", guard(teacherHandler.Roster, "teacher"))
	mux.Handle("POST /api/teacher/assignments", guard(teacherHandler.HandleCreateAssignment, "teacher"))
	mux.Handle("POST /api/teacher/assignments/delete", guard(submissionHandler.DeleteAssignment, "teacher"))
	mux.Handle("GET /teacher/assignments/{id}/submissions", guard(submissionHandler.Review, "teacher"))
	mux.Handle("POST /api/teacher/submissions/grade", guard(submissionHandler.Grade, "teacher"))
	mux.Handle("POST /api/teacher/attendance", guard(teacherHandler.HandleMarkAttendance, "teacher"))
	mux.Handle("GET /api/teacher/attendance/dates", guard(teacherHandler.AttendanceDates, "teacher"))
	mux.Handle("POST /api/teacher/results", guard(teacherHandler.HandleAddResult, "teacher"))
	mux.Handle("POST /api/teacher/resources", guard(resourceHandler.Add, "teacher"))
	mux.Handle("POST /api/teacher/resources/delete", guard(resourceHandler.Delete, "teacher"))
	mux.Handle("GET /teacher/exams", guard(examHandler.TeacherExamsPage, "teacher"))
	mux.Handle("POST /api/teacher/exams", guard(examHandler.CreateExam, "teacher"))
	mux.Handle("GET /teacher/exams/{id}/submissions", guard(examHandler.ReviewExamSubmissions, "teacher"))
	mux.Handle("POST /api/teacher/exams/grade", guard(examHandler.GradeExamSubmission, "teacher"))

	// --- teacher and admin ---
	mux.Handle("GET /api/reports/attendance.csv", guard(reportHandler.CourseCSV, "teacher", "admin"))

	// --- student ---
	mux.Handle("POST /api/student/submissions", guard(submissionHandler.Submit, "student"))
	mux.Handle("GET /exams", guard(examHandler.StudentExamsPage, "student"))
	mux.Handle("GET /exams/{id}/take", guard(examHandler.TakeExamPage, "student"))
	mux.Handle("POST /api/student/exams/{id}/submit", guard(examHandler.SubmitExam, "student"))

	return &App{Handler: securityHeaders(mux), Proxy: proxyEngine, Users: userService}, nil
}
