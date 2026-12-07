package repository

import (
	"database/sql"
	"strconv"

	"school-management-system/internal/models"
)

type StudentRepository struct {
	db *sql.DB
}

func NewStudentRepository(db *sql.DB) *StudentRepository {
	return &StudentRepository{db: db}
}

func (r *StudentRepository) Courses(studentID int) ([]models.CourseRow, error) {
	rows, err := r.db.Query(`
		SELECT c.id, c.title, c.code, COALESCE(c.teacher_id, 0), COALESCE(u.name, ''), 0
		FROM enrollments e
		JOIN courses c ON c.id = e.course_id
		LEFT JOIN users u ON u.id = c.teacher_id
		WHERE e.student_id = $1
		ORDER BY c.code`, studentID)
	if err != nil {
		return nil, err
	}
	return scanCourseRows(rows)
}

func (r *StudentRepository) Schedules(studentID int) ([]models.ScheduleRow, error) {
	rows, err := r.db.Query(scheduleSelect+`
		JOIN enrollments e ON e.course_id = s.course_id
		WHERE e.student_id = $1
		ORDER BY `+dayOrder+`, s.start_time`, studentID)
	if err != nil {
		return nil, err
	}
	return scanScheduleRows(rows)
}

// Substitutions lists upcoming classes of the student's courses that a proxy teacher will take.
func (r *StudentRepository) Substitutions(studentID int) ([]models.ProxyDuty, error) {
	rows, err := r.db.Query(proxyDutySelect+`
		AND s.course_id IN (SELECT course_id FROM enrollments WHERE student_id = $1)`+proxyDutyOrder, studentID)
	if err != nil {
		return nil, err
	}
	return scanProxyDuties(rows)
}

func (r *StudentRepository) AttendanceRecords(studentID int) ([]models.AttendanceRow, error) {
	rows, err := r.db.Query(`
		SELECT to_char(a.date, 'YYYY-MM-DD'), c.code, a.status
		FROM attendance a JOIN courses c ON c.id = a.course_id
		WHERE a.student_id = $1
		ORDER BY a.date DESC, c.code LIMIT 30`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.AttendanceRow
	for rows.Next() {
		var a models.AttendanceRow
		if err := rows.Scan(&a.Date, &a.CourseCode, &a.Status); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *StudentRepository) AttendanceSummary(studentID int) (present, total int, err error) {
	err = r.db.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE status = 'Present'), COUNT(*)
		FROM attendance WHERE student_id = $1`, studentID).Scan(&present, &total)
	return
}

// AttendanceByCourse gives the student's attendance per enrolled course over all recorded classes.
func (r *StudentRepository) AttendanceByCourse(studentID int) ([]models.AttendanceReportRow, error) {
	rows, err := r.db.Query(`
		SELECT c.code || ' - ' || c.title,
		       COUNT(a.id) FILTER (WHERE a.status = 'Present'),
		       COUNT(a.id) FILTER (WHERE a.status = 'Absent'),
		       COUNT(a.id)
		FROM enrollments e
		JOIN courses c ON c.id = e.course_id
		LEFT JOIN attendance a ON a.student_id = e.student_id AND a.course_id = c.id
		WHERE e.student_id = $1
		GROUP BY c.id, c.code, c.title
		ORDER BY c.code`, studentID)
	if err != nil {
		return nil, err
	}
	return scanReportRows(rows)
}

func (r *StudentRepository) ExamResults(studentID int) ([]models.ExamResult, error) {
	rows, err := r.db.Query(`
		SELECT er.id, er.student_id, c.title, er.exam_title, er.score, er.max_score, er.grade, er.created_at
		FROM exam_results er JOIN courses c ON c.id = er.course_id
		WHERE er.student_id = $1
		ORDER BY er.created_at DESC`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ExamResult
	for rows.Next() {
		var e models.ExamResult
		if err := rows.Scan(&e.ID, &e.StudentID, &e.CourseName, &e.ExamTitle, &e.Score, &e.MaxScore, &e.Grade, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *StudentRepository) Assignments(studentID int) ([]models.AssignmentRow, error) {
	rows, err := r.db.Query(`
		SELECT a.id, c.code, c.title, u.name, a.title, COALESCE(a.description, ''),
		       to_char(a.due_date, 'YYYY-MM-DD'), a.due_date::date < CURRENT_DATE, a.max_marks,
		       COALESCE(s.id, 0),
		       CASE WHEN s.id IS NULL THEN '' WHEN s.marks IS NOT NULL THEN 'graded' ELSE 'submitted' END,
		       COALESCE(s.answer_text, ''), COALESCE(s.original_name, ''),
		       COALESCE(to_char(s.submitted_at, 'YYYY-MM-DD HH24:MI'), ''),
		       COALESCE(s.submitted_at::date > a.due_date::date, FALSE),
		       s.marks, COALESCE(s.feedback, '')
		FROM assignments a
		JOIN courses c ON c.id = a.course_id
		JOIN users u ON u.id = a.teacher_id
		LEFT JOIN submissions s ON s.assignment_id = a.id AND s.student_id = $1
		WHERE a.course_id IN (SELECT course_id FROM enrollments WHERE student_id = $1)
		ORDER BY a.due_date DESC, a.id DESC LIMIT 50`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.AssignmentRow
	for rows.Next() {
		var a models.AssignmentRow
		var marks sql.NullFloat64
		if err := rows.Scan(&a.ID, &a.CourseCode, &a.CourseTitle, &a.TeacherName, &a.Title, &a.Description,
			&a.DueDate, &a.Overdue, &a.MaxMarks, &a.MySubID, &a.MyStatus, &a.MyAnswer, &a.MyFile,
			&a.MySubmittedAt, &a.MyLate, &marks, &a.MyFeedback); err != nil {
			return nil, err
		}
		if marks.Valid {
			a.MyMarks = strconv.FormatFloat(marks.Float64, 'f', -1, 64)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
