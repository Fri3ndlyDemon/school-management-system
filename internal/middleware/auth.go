package middleware

import (
	"context"
	"net/http"
	"strings"

	"school-management-system/internal/service"

	"github.com/golang-jwt/jwt/v5"
)

type contextKey string

const UserContextKey contextKey = "userClaims"

// AuthMiddleware reads the JWT from the Authorization header or the "token" cookie,
// validates it and puts the claims into the request context.
func AuthMiddleware(authService *service.AuthService) func(http.Handler) http.Handler {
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
				http.SetCookie(w, &http.Cookie{Name: "token", Value: "", Path: "/", MaxAge: -1})
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}

			ctx := context.WithValue(r.Context(), UserContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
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
