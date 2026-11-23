package handler

import (
	"net/http"

	"school-management-system/internal/middleware"
	"school-management-system/internal/service"
)

// CommonHandler holds the actions every logged-in user has: notifications and password change.
type CommonHandler struct {
	users    *service.UserService
	notifier *service.NotificationService
}

func NewCommonHandler(users *service.UserService, notifier *service.NotificationService) *CommonHandler {
	return &CommonHandler{users: users, notifier: notifier}
}

func (h *CommonHandler) MarkNotificationsRead(w http.ResponseWriter, r *http.Request) {
	err := h.notifier.MarkAllRead(middleware.UserID(r.Context()))
	redirectTab(w, r, "notifications", "", err)
}

func (h *CommonHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.users.ChangePassword(
		middleware.UserID(r.Context()),
		r.FormValue("current_password"), r.FormValue("new_password"), r.FormValue("confirm_password"))
	redirectTab(w, r, "account", "Password updated.", err)
}
