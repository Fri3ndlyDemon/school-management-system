package repository

import (
	"database/sql"
	"errors"

	"school-management-system/internal/models"
)

// weekday ordering used everywhere schedules are listed (Saturday-first week)
const dayOrder = `array_position(ARRAY['Saturday','Sunday','Monday','Tuesday','Wednesday','Thursday','Friday'], s.day_of_week::text)`

const scheduleSelect = `
	SELECT s.id, c.code, c.title, COALESCE(u.name, ''), s.day_of_week,
	       left(s.start_time::text, 5), left(s.end_time::text, 5), s.room
	FROM schedules s
	JOIN courses c ON c.id = s.course_id
	LEFT JOIN users u ON u.id = s.teacher_id `

const proxyDutySelect = `
	SELECT to_char(pa.date, 'YYYY-MM-DD'), c.code, c.title,
	       left(s.start_time::text, 5), left(s.end_time::text, 5), s.room,
	       COALESCE(ot.name, ''), pt.name
	FROM proxy_assignments pa
	JOIN schedules s ON s.id = pa.schedule_id
	JOIN courses c ON c.id = s.course_id
	LEFT JOIN users ot ON ot.id = s.teacher_id
	JOIN users pt ON pt.id = pa.proxy_teacher_id
	WHERE pa.date >= CURRENT_DATE `

const proxyDutyOrder = ` ORDER BY pa.date, s.start_time LIMIT 100`

func scanCourseRows(rows *sql.Rows) ([]models.CourseRow, error) {
	defer rows.Close()
	var out []models.CourseRow
	for rows.Next() {
		var c models.CourseRow
		if err := rows.Scan(&c.ID, &c.Title, &c.Code, &c.TeacherID, &c.TeacherName, &c.Students); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanScheduleRows(rows *sql.Rows) ([]models.ScheduleRow, error) {
	defer rows.Close()
	var out []models.ScheduleRow
	for rows.Next() {
		var s models.ScheduleRow
		if err := rows.Scan(&s.ID, &s.CourseCode, &s.CourseTitle, &s.TeacherName, &s.DayOfWeek, &s.StartTime, &s.EndTime, &s.Room); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func scanProxyDuties(rows *sql.Rows) ([]models.ProxyDuty, error) {
	defer rows.Close()
	var out []models.ProxyDuty
	for rows.Next() {
		var d models.ProxyDuty
		if err := rows.Scan(&d.Date, &d.CourseCode, &d.CourseTitle, &d.StartTime, &d.EndTime, &d.Room, &d.OriginalTeacher, &d.ProxyName); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

type AdminRepository struct {
	db *sql.DB
}

func NewAdminRepository(db *sql.DB) *AdminRepository {
	return &AdminRepository{db: db}
}

func (r *AdminRepository) CreateCourse(title, code, description string, teacherID int) error {
	var tid any
	if teacherID > 0 {
		tid = teacherID
	}
	_, err := r.db.Exec(
		`INSERT INTO courses (title, code, description, teacher_id) VALUES ($1, $2, NULLIF($3, ''), $4)`,
		title, code, description, tid)
	return err
}

func (r *AdminRepository) ListCourses() ([]models.CourseRow, error) {
	rows, err := r.db.Query(`
		SELECT c.id, c.title, c.code, COALESCE(c.teacher_id, 0), COALESCE(u.name, ''),
		       (SELECT COUNT(*) FROM enrollments e WHERE e.course_id = c.id)
		FROM courses c LEFT JOIN users u ON u.id = c.teacher_id
		ORDER BY c.code`)
	if err != nil {
		return nil, err
	}
	return scanCourseRows(rows)
}

// Enroll returns false when nothing was inserted (unknown student/course or already enrolled).
func (r *AdminRepository) Enroll(studentID, courseID int) (bool, error) {
	res, err := r.db.Exec(`
		INSERT INTO enrollments (student_id, course_id)
		SELECT u.id, c.id FROM users u, courses c
		WHERE u.id = $1 AND u.role = 'student' AND c.id = $2
		ON CONFLICT (student_id, course_id) DO NOTHING`, studentID, courseID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *AdminRepository) Unenroll(enrollmentID int) error {
	res, err := r.db.Exec(`DELETE FROM enrollments WHERE id = $1`, enrollmentID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("enrollment not found")
	}
	return nil
}

func (r *AdminRepository) ListEnrollments() ([]models.EnrollmentRow, error) {
	rows, err := r.db.Query(`
		SELECT e.id, u.name, u.email, c.code, c.title
		FROM enrollments e
		JOIN users u ON u.id = e.student_id
		JOIN courses c ON c.id = e.course_id
		ORDER BY c.code, u.name LIMIT 300`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.EnrollmentRow
	for rows.Next() {
		var e models.EnrollmentRow
		if err := rows.Scan(&e.ID, &e.StudentName, &e.StudentEmail, &e.CourseCode, &e.CourseTitle); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *AdminRepository) ListSchedules() ([]models.ScheduleRow, error) {
	rows, err := r.db.Query(scheduleSelect + ` ORDER BY ` + dayOrder + `, s.start_time, c.code`)
	if err != nil {
		return nil, err
	}
	return scanScheduleRows(rows)
}

func (r *AdminRepository) ListLeaves() ([]models.LeaveRow, error) {
	rows, err := r.db.Query(`
		SELECT l.id, u.name, to_char(l.start_date, 'YYYY-MM-DD'), to_char(l.end_date, 'YYYY-MM-DD'), COALESCE(l.reason, '')
		FROM leaves l JOIN users u ON u.id = l.teacher_id
		ORDER BY l.start_date DESC, l.id DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.LeaveRow
	for rows.Next() {
		var l models.LeaveRow
		if err := rows.Scan(&l.ID, &l.TeacherName, &l.StartDate, &l.EndDate, &l.Reason); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *AdminRepository) UpcomingProxyDuties() ([]models.ProxyDuty, error) {
	rows, err := r.db.Query(proxyDutySelect + proxyDutyOrder)
	if err != nil {
		return nil, err
	}
	return scanProxyDuties(rows)
}

func (r *AdminRepository) UpdateCourse(id int, title, code, description string, teacherID int) error {
	var tid any
	if teacherID > 0 {
		tid = teacherID
	}
	res, err := r.db.Exec(`UPDATE courses SET title = $1, code = $2, description = NULLIF($3, ''), teacher_id = $4 WHERE id = $5`,
		title, code, description, tid, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// CourseHasRecords is true when deleting the course would destroy real history.
func (r *AdminRepository) CourseHasRecords(id int) (bool, error) {
	var has bool
	err := r.db.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM attendance WHERE course_id = $1)
		    OR EXISTS (SELECT 1 FROM exam_results WHERE course_id = $1)
		    OR EXISTS (SELECT 1 FROM assignments WHERE course_id = $1)
		    OR EXISTS (SELECT 1 FROM resources WHERE course_id = $1)`, id).Scan(&has)
	return has, err
}

func (r *AdminRepository) DeleteCourse(id int) error {
	res, err := r.db.Exec(`DELETE FROM courses WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *AdminRepository) DeleteSchedule(id int) error {
	res, err := r.db.Exec(`DELETE FROM schedules WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// DeleteLeave removes a leave and the upcoming proxy assignments that only existed because of it.
func (r *AdminRepository) DeleteLeave(id int) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var teacherID int
	if err := tx.QueryRow(`DELETE FROM leaves WHERE id = $1 RETURNING teacher_id`, id).Scan(&teacherID); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		DELETE FROM proxy_assignments pa USING schedules s
		WHERE pa.schedule_id = s.id AND s.teacher_id = $1 AND pa.date >= CURRENT_DATE
		  AND NOT EXISTS (SELECT 1 FROM leaves l WHERE l.teacher_id = $1 AND pa.date BETWEEN l.start_date AND l.end_date)`,
		teacherID); err != nil {
		return err
	}
	return tx.Commit()
}

// EnrollByEmail enrolls an active student, found by email, in a course found by code.
func (r *AdminRepository) EnrollByEmail(email, courseCode string) (bool, error) {
	res, err := r.db.Exec(`
		INSERT INTO enrollments (student_id, course_id)
		SELECT u.id, c.id FROM users u, courses c
		WHERE u.email = $1 AND u.role = 'student' AND u.is_active AND c.code = $2
		ON CONFLICT (student_id, course_id) DO NOTHING`, email, courseCode)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}
