package handler

import (
	"log"
	"net/http"
	"time"

	"school-management-system/internal/middleware"
	"school-management-system/internal/models"
	"school-management-system/internal/service"
)

type DashboardHandler struct {
	render    *Renderer
	users     *service.UserService
	admin     *service.AdminService
	teachers  *service.TeacherService
	students  *service.StudentService
	notifier  *service.NotificationService
	resources *service.ResourceService
}

func NewDashboardHandler(render *Renderer, users *service.UserService, admin *service.AdminService,
	teachers *service.TeacherService, students *service.StudentService, notifier *service.NotificationService,
	resources *service.ResourceService) *DashboardHandler {
	return &DashboardHandler{render: render, users: users, admin: admin, teachers: teachers, students: students, notifier: notifier, resources: resources}
}

// DashboardData is everything the dashboard template can show; only the part for the user's role is filled.
type DashboardData struct {
	Name, Role, OK, Err, Today string

	Unread        int
	Notifications []models.Notification
	Resources     []models.ResourceRow

	// admin
	Users, Teachers, Students []models.UserLite
	Courses                   []models.CourseRow
	Enrollments               []models.EnrollmentRow
	Schedules                 []models.ScheduleRow
	Leaves                    []models.LeaveRow
	ProxyDuties               []models.ProxyDuty

	// teacher
	MyCourses     []models.CourseRow
	MySchedule    []models.ScheduleRow
	MyDuties      []models.ProxyDuty
	MyAssignments []models.AssignmentRow

	// student
	Student *service.StudentDashboard
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func (h *DashboardHandler) Render(w http.ResponseWriter, r *http.Request) {
	uid := middleware.UserID(r.Context())
	role := middleware.Role(r.Context())

	data := DashboardData{
		Name:  middleware.Name(r.Context()),
		Role:  role,
		OK:    clip(r.URL.Query().Get("ok"), 300),
		Err:   clip(r.URL.Query().Get("err"), 300),
		Today: time.Now().Format("2006-01-02"),
	}

	var failed bool
	check := func(err error) {
		if err != nil {
			failed = true
			log.Printf("dashboard load failed for user %d: %v", uid, err)
		}
	}

	var err error
	data.Notifications, err = h.notifier.ListForUser(uid, 30)
	check(err)
	data.Unread, err = h.notifier.UnreadCount(uid)
	check(err)

	switch role {
	case "admin":
		data.Users, err = h.users.ListUsers()
		check(err)
		data.Teachers, err = h.users.ListByRole("teacher")
		check(err)
		data.Students, err = h.users.ListByRole("student")
		check(err)
		data.Courses, err = h.admin.Courses()
		check(err)
		data.Enrollments, err = h.admin.Enrollments()
		check(err)
		data.Schedules, err = h.admin.Schedules()
		check(err)
		data.Leaves, err = h.admin.Leaves()
		check(err)
		data.ProxyDuties, err = h.admin.ProxyDuties()
		check(err)
		data.Resources, err = h.resources.All()
		check(err)

	case "teacher":
		data.MyCourses, err = h.teachers.Courses(uid)
		check(err)
		data.MySchedule, err = h.teachers.Schedule(uid)
		check(err)
		data.MyDuties, err = h.teachers.ProxyDuties(uid)
		check(err)
		data.MyAssignments, err = h.teachers.Assignments(uid)
		check(err)
		data.Resources, err = h.resources.ByUploader(uid)
		check(err)

	case "student":
		data.Student, err = h.students.Dashboard(uid)
		check(err)
		if data.Student == nil {
			data.Student = &service.StudentDashboard{}
		}
		data.Resources, err = h.resources.ForStudent(uid)
		check(err)
	}

	if failed && data.Err == "" {
		data.Err = "Some information could not be loaded. Please refresh the page."
	}
	h.render.Render(w, "dashboard.html", data)
}
