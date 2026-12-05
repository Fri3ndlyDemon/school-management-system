package handler

import (
	"encoding/csv"
	"fmt"
	"mime"
	"net/http"
	"strings"

	"school-management-system/internal/middleware"
	"school-management-system/internal/models"
	"school-management-system/internal/service"
)

type ReportHandler struct {
	reports *service.ReportService
}

func NewReportHandler(reports *service.ReportService) *ReportHandler {
	return &ReportHandler{reports: reports}
}

// csvSafe stops spreadsheet programs from running a cell that starts like a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func writeReportCSV(w http.ResponseWriter, filename, firstColumn string, rep *models.AttendanceReport) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))

	cw := csv.NewWriter(w)
	cw.Write([]string{firstColumn, "Present", "Absent", "Recorded", "Attendance %"})
	for _, row := range rep.Rows {
		cw.Write([]string{
			csvSafe(row.Name),
			fmt.Sprint(row.Present), fmt.Sprint(row.Absent), fmt.Sprint(row.Total),
			fmt.Sprintf("%.1f", row.Pct),
		})
	}
	cw.Flush()
}

func (h *ReportHandler) CourseCSV(w http.ResponseWriter, r *http.Request) {
	rep, err := h.reports.Course(middleware.UserID(r.Context()), middleware.Role(r.Context()),
		formInt(r, "course_id"), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		http.Error(w, flashMessage(r, err), http.StatusBadRequest)
		return
	}
	writeReportCSV(w, "attendance-course-"+rep.From+"-to-"+rep.To+".csv", "Student", rep)
}

func (h *ReportHandler) StudentCSV(w http.ResponseWriter, r *http.Request) {
	rep, err := h.reports.Student(formInt(r, "student_id"), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		http.Error(w, flashMessage(r, err), http.StatusBadRequest)
		return
	}
	writeReportCSV(w, "attendance-student-"+rep.From+"-to-"+rep.To+".csv", "Course", rep)
}
