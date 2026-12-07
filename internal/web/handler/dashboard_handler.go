package handler

import (
	"log"
	"net/http"
	"strconv"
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
	reports   *service.ReportService
}

func NewDashboardHandler(render *Renderer, users *service.UserService, admin *service.AdminService,
	teachers *service.TeacherService, students *service.StudentService, notifier *service.NotificationService,
	resources *service.ResourceService, reports *service.ReportService) *DashboardHandler {
	return &DashboardHandler{render: render, users: users, admin: admin, teachers: teachers, students: students,
		notifier: notifier, resources: resources, reports: reports}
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

	// attendance reports (teacher and admin)
	Report        *models.AttendanceReport
	StudentReport *models.AttendanceReport
	LowAttendance []models.AttendanceReportRow

	// the attendance rule, so templates never hard-code the numbers
	AttendanceLimit      float64
	AttendanceMinRecords int
	ReportFrom           string
	ReportTo             string
	ReportCourse         int
	ReportStudent        int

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
		OK:    clip(r.URL.Query().Get("ok"), 600),
		Err:   clip(r.URL.Query().Get("err"), 600),
		Today: time.Now().Format("2006-01-02"),

		AttendanceLimit:      models.LowAttendancePercent,
		AttendanceMinRecords: models.MinRecordsForWarning,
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

	data.ReportFrom, data.ReportTo = service.DefaultRange()
	q := r.URL.Query()
	if v := q.Get("rf"); v != "" {
		data.ReportFrom = v
	}
	if v := q.Get("rt"); v != "" {
		data.ReportTo = v
	}
	data.ReportCourse, _ = strconv.Atoi(q.Get("rc"))
	data.ReportStudent, _ = strconv.Atoi(q.Get("rs"))

	// a report problem is shown to the user instead of being logged as a failure
	reportErr := func(err error) {
		if err != nil && data.Err == "" {
			data.Err = flashMessage(r, err)
		}
	}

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
		data.LowAttendance, err = h.reports.LowAttendance(uid, role)
		check(err)
		if data.ReportCourse > 0 {
			data.Report, err = h.reports.Course(uid, role, data.ReportCourse, data.ReportFrom, data.ReportTo)
			reportErr(err)
		}
		if data.ReportStudent > 0 {
			data.StudentReport, err = h.reports.Student(data.ReportStudent, data.ReportFrom, data.ReportTo)
			reportErr(err)
		}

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
		data.LowAttendance, err = h.reports.LowAttendance(uid, role)
		check(err)
		if data.ReportCourse > 0 {
			data.Report, err = h.reports.Course(uid, role, data.ReportCourse, data.ReportFrom, data.ReportTo)
			reportErr(err)
		}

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
