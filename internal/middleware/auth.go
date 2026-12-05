package middleware

import (
	"context"
	"log"
	"net/http"
	"strings"

	"school-management-system/internal/service"

	"github.com/golang-jwt/jwt/v5"
)

type contextKey string

const UserContextKey contextKey = "userClaims"

// SessionChecker lets the middleware ask whether a user is still allowed in.
type SessionChecker interface {
	SessionStatus(userID int) (service.SessionStatus, error)
}

// paths a user who must change their password is still allowed to reach
func allowedWhilePasswordChange(path string) bool {
	return path == "/change-password" || path == "/api/account/password" || path == "/logout"
}

// AuthMiddleware reads the JWT from the Authorization header or the "token" cookie, validates it,
// checks the account is still active, and puts the claims into the request context.
func AuthMiddleware(authService *service.AuthService, sessions SessionChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tokenStr := ""
			if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
				tokenStr = strings.TrimPrefix(h, "Bearer ")
			} else if c, err := r.Cookie("token"); err == nil {
				tokenStr = c.Value
			}

			if tokenStr == "" {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			claims, err := authService.ValidateJWT(tokenStr)
			if err != nil {
				clearTokenCookie(w)
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			id, _ := claims["user_id"].(float64)
			status, err := sessions.SessionStatus(int(id))
			if err != nil {
				log.Printf("session check failed: %v", err)
				http.Error(w, "Something went wrong. Please try again.", http.StatusServiceUnavailable)
				return
			}
			if !status.Active {
				clearTokenCookie(w)
				http.Redirect(w, r, "/login?error=disabled", http.StatusSeeOther)
				return
			}
			if status.MustChange && !allowedWhilePasswordChange(r.URL.Path) {
				http.Redirect(w, r, "/change-password", http.StatusSeeOther)
				return
			}

			ctx := context.WithValue(r.Context(), UserContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func clearTokenCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: "token", Value: "", Path: "/", HttpOnly: true, MaxAge: -1})
}

func GetClaims(ctx context.Context) (jwt.MapClaims, bool) {
	claims, ok := ctx.Value(UserContextKey).(jwt.MapClaims)
	return claims, ok
}

func UserID(ctx context.Context) int {
	claims, ok := GetClaims(ctx)
	if !ok {
		return 0
	}
	f, _ := claims["user_id"].(float64)
	return int(f)
}

func Role(ctx context.Context) string {
	claims, _ := GetClaims(ctx)
	role, _ := claims["role"].(string)
	return role
}

func Name(ctx context.Context) string {
	claims, _ := GetClaims(ctx)
	name, _ := claims["name"].(string)
	if name == "" {
		return "User"
	}
	return name
}
