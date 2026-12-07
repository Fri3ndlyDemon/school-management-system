package repository

import (
	"database/sql"
	"time"

	"school-management-system/internal/models"
)

type ReportRepository struct {
	db *sql.DB
}

func NewReportRepository(db *sql.DB) *ReportRepository {
	return &ReportRepository{db: db}
}

func scanReportRows(rows *sql.Rows) ([]models.AttendanceReportRow, error) {
	defer rows.Close()
	out := []models.AttendanceReportRow{}
	for rows.Next() {
		var x models.AttendanceReportRow
		if err := rows.Scan(&x.Name, &x.Present, &x.Absent, &x.Total); err != nil {
			return nil, err
		}
		if x.Total > 0 {
			x.Pct = float64(x.Present) / float64(x.Total) * 100
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// CourseReport returns each enrolled student's attendance counts in the date range.
func (r *ReportRepository) CourseReport(courseID int, from, to time.Time) (string, int, []models.AttendanceReportRow, error) {
	var title string
	if err := r.db.QueryRow(`SELECT code || ' - ' || title FROM courses WHERE id = $1`, courseID).Scan(&title); err != nil {
		return "", 0, nil, err
	}
	var days int
	if err := r.db.QueryRow(`SELECT COUNT(DISTINCT date) FROM attendance WHERE course_id = $1 AND date BETWEEN $2::date AND $3::date`,
		courseID, from, to).Scan(&days); err != nil {
		return "", 0, nil, err
	}
	rows, err := r.db.Query(`
		SELECT u.name,
		       COUNT(a.id) FILTER (WHERE a.status = 'Present'),
		       COUNT(a.id) FILTER (WHERE a.status = 'Absent'),
		       COUNT(a.id)
		FROM enrollments e
		JOIN users u ON u.id = e.student_id
		LEFT JOIN attendance a ON a.student_id = u.id AND a.course_id = e.course_id AND a.date BETWEEN $2::date AND $3::date
		WHERE e.course_id = $1
		GROUP BY u.id, u.name
		ORDER BY u.name`, courseID, from, to)
	if err != nil {
		return "", 0, nil, err
	}
	out, err := scanReportRows(rows)
	return title, days, out, err
}

// StudentReport returns one student's attendance counts per course in the date range.
func (r *ReportRepository) StudentReport(studentID int, from, to time.Time) (string, []models.AttendanceReportRow, error) {
	var name string
	if err := r.db.QueryRow(`SELECT name FROM users WHERE id = $1 AND role = 'student'`, studentID).Scan(&name); err != nil {
		return "", nil, err
	}
	rows, err := r.db.Query(`
		SELECT c.code || ' - ' || c.title,
		       COUNT(a.id) FILTER (WHERE a.status = 'Present'),
		       COUNT(a.id) FILTER (WHERE a.status = 'Absent'),
		       COUNT(a.id)
		FROM enrollments e
		JOIN courses c ON c.id = e.course_id
		LEFT JOIN attendance a ON a.student_id = e.student_id AND a.course_id = c.id AND a.date BETWEEN $2::date AND $3::date
		WHERE e.student_id = $1
		GROUP BY c.id, c.code, c.title
		ORDER BY c.code`, studentID, from, to)
	if err != nil {
		return "", nil, err
	}
	out, err := scanReportRows(rows)
	return name, out, err
}

// LowAttendance lists students whose attendance in a course is below the limit.
// teacherID 0 means every course (admin); otherwise only that teacher's courses.
func (r *ReportRepository) LowAttendance(teacherID int) ([]models.AttendanceReportRow, error) {
	rows, err := r.db.Query(`
		SELECT u.name || ' (' || c.code || ')',
		       COUNT(*) FILTER (WHERE a.status = 'Present'),
		       COUNT(*) FILTER (WHERE a.status = 'Absent'),
		       COUNT(*)
		FROM attendance a
		JOIN enrollments e ON e.student_id = a.student_id AND e.course_id = a.course_id
		JOIN users u ON u.id = a.student_id
		JOIN courses c ON c.id = a.course_id
		WHERE $1::int = 0 OR c.teacher_id = $1::int
		   OR EXISTS (SELECT 1 FROM schedules s WHERE s.course_id = c.id AND s.teacher_id = $1::int)
		GROUP BY u.id, u.name, c.id, c.code
		HAVING COUNT(*) >= $2
		   AND COUNT(*) FILTER (WHERE a.status = 'Present') * 100.0 / COUNT(*) < $3
		ORDER BY COUNT(*) FILTER (WHERE a.status = 'Present') * 1.0 / COUNT(*), u.name
		LIMIT 100`, teacherID, models.MinRecordsForWarning, models.LowAttendancePercent)
	if err != nil {
		return nil, err
	}
	return scanReportRows(rows)
}
