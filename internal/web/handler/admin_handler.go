package handler

import (
	"fmt"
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
}

func NewAdminHandler(users *service.UserService, admin *service.AdminService, schedules *service.ScheduleService,
	proxy *service.ProxyEngine, chat *service.ChatService, notifier *service.NotificationService) *AdminHandler {
	return &AdminHandler{users: users, admin: admin, schedules: schedules, proxy: proxy, chat: chat, notifier: notifier}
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
