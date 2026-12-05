package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"school-management-system/internal/middleware"
	"school-management-system/internal/service"
)

type AuthHandler struct {
	auth         *service.AuthService
	users        *service.UserService
	render       *Renderer
	limiter      *service.LoginLimiter
	secureCookie bool
	trustProxy   bool
}

func NewAuthHandler(auth *service.AuthService, users *service.UserService, render *Renderer,
	limiter *service.LoginLimiter, secureCookie, trustProxy bool) *AuthHandler {
	return &AuthHandler{auth: auth, users: users, render: render, limiter: limiter, secureCookie: secureCookie, trustProxy: trustProxy}
}

func (h *AuthHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("token"); err == nil {
		if _, err := h.auth.ValidateJWT(c.Value); err == nil {
			http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
			return
		}
	}

	msg := ""
	switch r.URL.Query().Get("error") {
	case "1":
		msg = "Invalid email or password."
	case "disabled":
		msg = "This account has been deactivated. Please contact the school office."
	case "locked":
		mins, _ := strconv.Atoi(r.URL.Query().Get("wait"))
		if mins < 1 || mins > 60 {
			mins = 15
		}
		msg = "Too many failed attempts. Please wait " + strconv.Itoa(mins) + " minute(s) and try again."
	case "server":
		msg = "Something went wrong. Please try again."
	}
	h.render.Render(w, "auth/login.html", struct{ Msg string }{msg})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	ip := clientIP(r, h.trustProxy)
	email := r.FormValue("email")

	if blocked, wait := h.limiter.Check(ip, email); blocked {
		mins := int(wait/time.Minute) + 1
		http.Redirect(w, r, "/login?error=locked&wait="+strconv.Itoa(mins), http.StatusSeeOther)
		return
	}

	user, err := h.users.Authenticate(email, r.FormValue("password"))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidCredentials):
			h.limiter.Fail(ip, email)
			http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
		case errors.Is(err, service.ErrAccountDisabled):
			http.Redirect(w, r, "/login?error=disabled", http.StatusSeeOther)
		default:
			log.Printf("login failed: %v", err)
			http.Redirect(w, r, "/login?error=server", http.StatusSeeOther)
		}
		return
	}
	h.limiter.Success(ip, email)

	token, err := h.auth.GenerateJWT(user.ID, user.Name, user.Role)
	if err != nil {
		log.Printf("token generation failed: %v", err)
		http.Redirect(w, r, "/login?error=server", http.StatusSeeOther)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(service.TokenLifetime),
	})
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// ChangePasswordPage is where people with a temporary password are sent before they can use the app.
func (h *AuthHandler) ChangePasswordPage(w http.ResponseWriter, r *http.Request) {
	h.render.Render(w, "auth/change_password.html", struct{ Name, Msg string }{
		Name: middleware.Name(r.Context()),
		Msg:  clip(r.URL.Query().Get("err"), 300),
	})
}
