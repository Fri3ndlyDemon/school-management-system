package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"school-management-system/internal/config"
	"school-management-system/internal/cron"
	"school-management-system/internal/database"
	"school-management-system/internal/middleware"
	"school-management-system/internal/repository"
	"school-management-system/internal/service"
	"school-management-system/internal/web/handler"
)

func main() {
	cfg := config.LoadConfig()
	log.Printf("Configuration loaded successfully. Target address: %s", cfg.ServerAddress)

	db, err := database.ConnectDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Critical error: Failed to connect to the database: %v", err)
	}
	defer db.Close()

	if err := database.RunMigrations(db, "internal/database/migrations"); err != nil {
		log.Fatalf("Critical error: database migration failed: %v", err)
	}

	render, err := handler.NewRenderer("internal/web/templates")
	if err != nil {
		log.Fatalf("Critical error: failed to load templates: %v", err)
	}

	// repositories
	userRepo := repository.NewUserRepository(db)
	scheduleRepo := repository.NewScheduleRepository(db)
	adminRepo := repository.NewAdminRepository(db)
	teacherRepo := repository.NewTeacherRepository(db)
	studentRepo := repository.NewStudentRepository(db)
	chatRepo := repository.NewChatRepository(db)
	resourceRepo := repository.NewResourceRepository(db)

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
	resourceService := service.NewResourceService(resourceRepo, teacherRepo, notifier, "uploads/resources")

	if cfg.AdminEmail != "" && cfg.AdminPassword != "" {
		if err := userService.EnsureAdmin(cfg.AdminName, cfg.AdminEmail, cfg.AdminPassword); err != nil {
			log.Fatalf("Critical error: could not create the initial admin: %v", err)
		}
	}

	// handlers
	authHandler := handler.NewAuthHandler(authService, userService, render, cfg.CookieSecure)
	dashboardHandler := handler.NewDashboardHandler(render, userService, adminService, teacherService, studentService, notifier, resourceService)
	adminHandler := handler.NewAdminHandler(userService, adminService, scheduleService, proxyEngine, chatService, notifier)
	teacherHandler := handler.NewTeacherHandler(teacherService)
	chatHandler := handler.NewChatHandler(chatService, render)
	commonHandler := handler.NewCommonHandler(userService, notifier)
	resourceHandler := handler.NewResourceHandler(resourceService)

	auth := middleware.AuthMiddleware(authService)
	guard := func(h http.HandlerFunc, roles ...string) http.Handler {
		return auth(middleware.RequireRole(roles...)(h))
	}
	everyone := []string{"admin", "teacher", "student"}

	mux := http.NewServeMux()

	// --- public ---
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("internal/web/static"))))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /login", authHandler.LoginPage)
	mux.HandleFunc("POST /api/auth/login", authHandler.Login)
	mux.HandleFunc("POST /logout", authHandler.Logout)

	// --- any logged-in user ---
	mux.Handle("GET /dashboard", guard(dashboardHandler.Render, everyone...))
	mux.Handle("GET /channels", guard(chatHandler.View, everyone...))
	mux.Handle("POST /channels/message", guard(chatHandler.Post, everyone...))
	mux.Handle("POST /api/notifications/read", guard(commonHandler.MarkNotificationsRead, everyone...))
	mux.Handle("POST /api/account/password", guard(commonHandler.ChangePassword, everyone...))
	mux.Handle("GET /resources/{id}/download", guard(resourceHandler.Download, everyone...))

	// --- admin ---
	mux.Handle("POST /api/admin/onboarding", guard(adminHandler.HandleOnboarding, "admin"))
	mux.Handle("POST /api/admin/courses", guard(adminHandler.HandleCourseCreation, "admin"))
	mux.Handle("POST /api/admin/enrollments", guard(adminHandler.HandleEnroll, "admin"))
	mux.Handle("POST /api/admin/enrollments/remove", guard(adminHandler.HandleUnenroll, "admin"))
	mux.Handle("POST /api/admin/schedules", guard(adminHandler.HandleScheduleCreation, "admin"))
	mux.Handle("POST /api/admin/leaves", guard(adminHandler.HandleLeaveSubmission, "admin"))
	mux.Handle("POST /api/admin/announce", guard(adminHandler.PostAnnouncement, "admin"))

	// --- teacher ---
	mux.Handle("GET /api/teacher/roster", guard(teacherHandler.Roster, "teacher"))
	mux.Handle("POST /api/teacher/assignments", guard(teacherHandler.HandleCreateAssignment, "teacher"))
	mux.Handle("POST /api/teacher/attendance", guard(teacherHandler.HandleMarkAttendance, "teacher"))
	mux.Handle("POST /api/teacher/results", guard(teacherHandler.HandleAddResult, "teacher"))
	mux.Handle("POST /api/teacher/resources", guard(resourceHandler.Add, "teacher"))
	mux.Handle("POST /api/teacher/resources/delete", guard(resourceHandler.Delete, "teacher"))

	srv := &http.Server{
		Addr:              cfg.ServerAddress,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cron.NewScheduler(proxyEngine).Start(ctx)

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	log.Printf("School Management System initialized successfully! Starting server on %s...", cfg.ServerAddress)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("Server failed to start: %v", err)
	}
}
