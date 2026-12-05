package handler

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"school-management-system/internal/middleware"
	"school-management-system/internal/service"
)

type AdminHandler struct {
	users     *service.UserService
	admin     *service.AdminService
	schedules *service.ScheduleService
	proxy     *service.ProxyEngine
	chat      *service.ChatService
	notifier  *service.NotificationService
	imports   *service.ImportService
	resources *service.ResourceService
}

func NewAdminHandler(users *service.UserService, admin *service.AdminService, schedules *service.ScheduleService,
	proxy *service.ProxyEngine, chat *service.ChatService, notifier *service.NotificationService,
	imports *service.ImportService, resources *service.ResourceService) *AdminHandler {
	return &AdminHandler{users: users, admin: admin, schedules: schedules, proxy: proxy, chat: chat,
		notifier: notifier, imports: imports, resources: resources}
}

func (h *AdminHandler) HandleOnboarding(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.users.OnboardUser(r.FormValue("name"), r.FormValue("email"), r.FormValue("password"), r.FormValue("role"))
	redirectTab(w, r, "users", "User account created.", err)
}

func (h *AdminHandler) HandleCourseCreation(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.admin.CreateCourse(r.FormValue("title"), r.FormValue("code"), r.FormValue("description"), formInt(r, "teacher_id"))
	redirectTab(w, r, "courses", "Course created.", err)
}

func (h *AdminHandler) HandleEnroll(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.admin.Enroll(formInt(r, "student_id"), formInt(r, "course_id"))
	redirectTab(w, r, "enrollments", "Student enrolled.", err)
}

func (h *AdminHandler) HandleUnenroll(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.admin.Unenroll(formInt(r, "enrollment_id"))
	redirectTab(w, r, "enrollments", "Enrollment removed.", err)
}

func (h *AdminHandler) HandleScheduleCreation(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}

	var proxyPool []int
	for _, raw := range r.Form["proxy_pool"] {
		if id, err := strconv.Atoi(raw); err == nil {
			proxyPool = append(proxyPool, id)
		}
	}

	err := h.schedules.SetMasterSchedule(
		formInt(r, "course_id"), formInt(r, "teacher_id"), proxyPool,
		r.FormValue("day_of_week"), r.FormValue("start_time"), r.FormValue("end_time"), r.FormValue("room"))
	redirectTab(w, r, "schedule", "Schedule saved.", err)
}

func (h *AdminHandler) HandleLeaveSubmission(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	assigned, uncovered, err := h.proxy.ProcessTeacherLeave(
		formInt(r, "teacher_id"), r.FormValue("start_date"), r.FormValue("end_date"), r.FormValue("reason"))

	msg := fmt.Sprintf("Leave saved. %d class(es) covered by a proxy", assigned)
	if uncovered > 0 {
		msg += fmt.Sprintf(", %d class(es) still need a proxy", uncovered)
	}
	redirectTab(w, r, "leaves", msg+".", err)
}

func (h *AdminHandler) PostAnnouncement(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	adminID := middleware.UserID(r.Context())
	content := r.FormValue("content")

	if err := h.chat.Post("official", adminID, "admin", content); err != nil {
		redirectTab(w, r, "announce", "", err)
		return
	}
	// failing to notify must not hide the fact that the announcement is already published
	_ = h.notifier.NotifyAll("A new official announcement was posted.", adminID)
	redirectTab(w, r, "announce", "Announcement published.", nil)
}

func (h *AdminHandler) HandleUserUpdate(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.users.UpdateUser(formInt(r, "user_id"), r.FormValue("name"), r.FormValue("email"))
	redirectTab(w, r, "users", "User updated.", err)
}

func (h *AdminHandler) HandleUserActive(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	active := r.FormValue("active") == "1"
	err := h.users.SetActive(middleware.UserID(r.Context()), formInt(r, "user_id"), active)
	msg := "User deactivated. They are logged out and can no longer sign in."
	if active {
		msg = "User reactivated."
	}
	redirectTab(w, r, "users", msg, err)
}

func (h *AdminHandler) HandleUserReset(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.users.ResetPassword(formInt(r, "user_id"), r.FormValue("temp_password"))
	redirectTab(w, r, "users", "Temporary password set. The user must choose a new one at next login.", err)
}

func (h *AdminHandler) HandleCourseUpdate(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.admin.UpdateCourse(formInt(r, "course_id"), r.FormValue("title"), r.FormValue("code"),
		r.FormValue("description"), formInt(r, "teacher_id"))
	redirectTab(w, r, "courses", "Course updated.", err)
}

func (h *AdminHandler) HandleCourseDelete(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.admin.DeleteCourse(formInt(r, "course_id"))
	redirectTab(w, r, "courses", "Course deleted.", err)
}

func (h *AdminHandler) HandleScheduleDelete(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.admin.DeleteSchedule(formInt(r, "schedule_id"))
	redirectTab(w, r, "schedule", "Schedule slot deleted.", err)
}

func (h *AdminHandler) HandleLeaveDelete(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.admin.DeleteLeave(formInt(r, "leave_id"))
	redirectTab(w, r, "leaves", "Leave deleted and its upcoming proxy assignments were removed.", err)
}

func (h *AdminHandler) HandleResourceDelete(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.resources.AdminDelete(formInt(r, "resource_id"))
	redirectTab(w, r, "resources", "Resource deleted.", err)
}

func (h *AdminHandler) HandleImportUsers(w http.ResponseWriter, r *http.Request) {
	h.importCSV(w, r, "users", "users", h.imports.ImportUsers)
}

func (h *AdminHandler) HandleImportEnrollments(w http.ResponseWriter, r *http.Request) {
	h.importCSV(w, r, "enrollments", "enrollments", h.imports.ImportEnrollments)
}

func (h *AdminHandler) importCSV(w http.ResponseWriter, r *http.Request, tab, noun string,
	run func(io.Reader) (*service.ImportResult, error)) {

	r.Body = http.MaxBytesReader(w, r.Body, 3<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		redirectTab(w, r, tab, "", &service.UserError{Msg: "Could not read the file (max 2 MB)."})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, _, err := r.FormFile("csv_file")
	if err != nil {
		redirectTab(w, r, tab, "", &service.UserError{Msg: "Choose a CSV file to import."})
		return
	}
	defer f.Close()

	res, err := run(f)
	if err != nil {
		redirectTab(w, r, tab, "", err)
		return
	}
	if res.Done == 0 {
		redirectTab(w, r, tab, "", &service.UserError{Msg: res.Summary(noun)})
		return
	}
	redirectTab(w, r, tab, res.Summary(noun), nil)
}
