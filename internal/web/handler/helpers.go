package handler

import (
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"school-management-system/internal/service"
)

// flashMessage turns an error into text that is safe to show; unexpected errors are only logged.
func flashMessage(r *http.Request, err error) string {
	if msg, ok := service.UserMessage(err); ok {
		return msg
	}
	log.Printf("%s %s failed: %v", r.Method, r.URL.Path, err)
	return "Something went wrong. Please try again."
}

// redirectTab sends the user back to a dashboard tab with a success or error message.
func redirectTab(w http.ResponseWriter, r *http.Request, tab, okMsg string, err error) {
	q := url.Values{}
	if tab != "" {
		q.Set("tab", tab)
	}
	if err != nil {
		q.Set("err", flashMessage(r, err))
	} else if okMsg != "" {
		q.Set("ok", okMsg)
	}
	http.Redirect(w, r, "/dashboard?"+q.Encode(), http.StatusSeeOther)
}

// clientIP is the address used for login throttling. Only trust the proxy headers when the app
// really sits behind a reverse proxy that sets them, otherwise clients could fake them.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
		if rip := r.Header.Get("X-Real-IP"); rip != "" {
			return strings.TrimSpace(rip)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form data", http.StatusBadRequest)
		return false
	}
	return true
}

func formInt(r *http.Request, key string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.FormValue(key)))
	return n
}

func formFloat(r *http.Request, key string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue(key)), 64)
	return f, err == nil
}
