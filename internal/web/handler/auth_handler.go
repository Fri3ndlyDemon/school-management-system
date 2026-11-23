package handler

import (
	"errors"
	"log"
	"net/http"
	"time"

	"school-management-system/internal/service"
)

type AuthHandler struct {
	auth         *service.AuthService
	users        *service.UserService
	render       *Renderer
	secureCookie bool
}

func NewAuthHandler(auth *service.AuthService, users *service.UserService, render *Renderer, secureCookie bool) *AuthHandler {
	return &AuthHandler{auth: auth, users: users, render: render, secureCookie: secureCookie}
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
	case "server":
		msg = "Something went wrong. Please try again."
	}
	h.render.Render(w, "auth/login.html", struct{ Msg string }{msg})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}

	user, err := h.users.Authenticate(r.FormValue("email"), r.FormValue("password"))
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
			return
		}
		log.Printf("login failed: %v", err)
		http.Redirect(w, r, "/login?error=server", http.StatusSeeOther)
		return
	}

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
