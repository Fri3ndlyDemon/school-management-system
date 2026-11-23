package middleware

import "net/http"

// RequireRole allows the request through only if the user's role is one of allowedRoles.
func RequireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := GetClaims(r.Context()); !ok {
				http.Error(w, "Unauthorized: No user session found", http.StatusUnauthorized)
				return
			}

			role := Role(r.Context())
			if role == "" {
				http.Error(w, "Forbidden: Invalid role claims", http.StatusForbidden)
				return
			}

			for _, allowed := range allowedRoles {
				if role == allowed {
					next.ServeHTTP(w, r)
					return
				}
			}
			http.Error(w, "Forbidden: Insufficient permissions for this action", http.StatusForbidden)
		})
	}
}
