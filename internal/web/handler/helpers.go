package handler

import (
	"log"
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
