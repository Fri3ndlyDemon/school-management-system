package repository

import (
	"database/sql"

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
		       to_char(a.due_date, 'YYYY-MM-DD'), a.due_date::date < CURRENT_DATE
		FROM assignments a
		JOIN courses c ON c.id = a.course_id
		JOIN users u ON u.id = a.teacher_id
		WHERE a.course_id IN (SELECT course_id FROM enrollments WHERE student_id = $1)
		ORDER BY a.due_date DESC, a.id DESC LIMIT 50`, studentID)
	if err != nil {
		return nil, err
	}
	return scanAssignmentRows(rows)
}
