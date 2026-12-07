package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"school-management-system/internal/middleware"
	"school-management-system/internal/service"
)

type TeacherHandler struct {
	teachers *service.TeacherService
}

func NewTeacherHandler(teachers *service.TeacherService) *TeacherHandler {
	return &TeacherHandler{teachers: teachers}
}

func (h *TeacherHandler) HandleCreateAssignment(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	maxMarks := 100.0
	if strings.TrimSpace(r.FormValue("max_marks")) != "" {
		v, ok := formFloat(r, "max_marks")
		if !ok {
			redirectTab(w, r, "assignments", "", &service.UserError{Msg: "Maximum marks must be a number."})
			return
		}
		maxMarks = v
	}
	// the teacher is always taken from the login token, never from the form
	err := h.teachers.CreateAssignment(
		middleware.UserID(r.Context()), formInt(r, "course_id"),
		r.FormValue("title"), r.FormValue("description"), r.FormValue("due_date"), maxMarks)
	redirectTab(w, r, "assignments", "Assignment published and students notified.", err)
}

// HandleMarkAttendance expects one field per student named status_<studentID> with Present or Absent.
func (h *TeacherHandler) HandleMarkAttendance(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	statuses := map[int]string{}
	for key, vals := range r.PostForm {
		if !strings.HasPrefix(key, "status_") || len(vals) == 0 {
			continue
		}
		if id, err := strconv.Atoi(strings.TrimPrefix(key, "status_")); err == nil {
			statuses[id] = vals[0]
		}
	}

	n, err := h.teachers.MarkAttendance(middleware.UserID(r.Context()), formInt(r, "course_id"), r.FormValue("date"), statuses)
	redirectTab(w, r, "attendance", fmt.Sprintf("Attendance saved for %d student(s).", n), err)
}

func (h *TeacherHandler) HandleAddResult(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	score, ok1 := formFloat(r, "score")
	max, ok2 := formFloat(r, "max_score")
	if !ok1 || !ok2 {
		redirectTab(w, r, "results", "", &service.UserError{Msg: "Enter the score and maximum score as numbers."})
		return
	}
	err := h.teachers.AddExamResult(
		middleware.UserID(r.Context()), formInt(r, "course_id"), formInt(r, "student_id"),
		r.FormValue("exam_title"), score, max)
	redirectTab(w, r, "results", "Result saved and the student was notified.", err)
}

// AttendanceDates returns the days with saved attendance for a course as JSON.
func (h *TeacherHandler) AttendanceDates(w http.ResponseWriter, r *http.Request) {
	days, err := h.teachers.AttendanceDates(middleware.UserID(r.Context()), formInt(r, "course_id"))
	if err != nil {
		http.Error(w, flashMessage(r, err), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(days)
}

// Roster returns the class list as JSON for the attendance and results forms.
func (h *TeacherHandler) Roster(w http.ResponseWriter, r *http.Request) {
	roster, err := h.teachers.Roster(middleware.UserID(r.Context()), formInt(r, "course_id"), r.URL.Query().Get("date"))
	if err != nil {
		msg := flashMessage(r, err)
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(roster)
}
