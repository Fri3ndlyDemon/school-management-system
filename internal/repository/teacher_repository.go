package repository

import (
	"database/sql"
	"errors"
	"time"

	"school-management-system/internal/models"
)

type TeacherRepository struct {
	db *sql.DB
}

func NewTeacherRepository(db *sql.DB) *TeacherRepository {
	return &TeacherRepository{db: db}
}

// Courses lists courses the teacher owns, has slots in, or is covering as a proxy today.
func (r *TeacherRepository) Courses(teacherID int) ([]models.CourseRow, error) {
	rows, err := r.db.Query(`
		SELECT DISTINCT c.id, c.title, c.code, COALESCE(c.teacher_id, 0), '', 0
		FROM courses c
		WHERE c.teacher_id = $1
		   OR EXISTS (SELECT 1 FROM schedules s WHERE s.course_id = c.id AND s.teacher_id = $1)
		   OR EXISTS (SELECT 1 FROM proxy_assignments pa JOIN schedules s ON s.id = pa.schedule_id
		              WHERE s.course_id = c.id AND pa.proxy_teacher_id = $1 AND pa.date = CURRENT_DATE)
		ORDER BY c.code`, teacherID)
	if err != nil {
		return nil, err
	}
	return scanCourseRows(rows)
}

// CanTeach is true for the course's teacher, a teacher with a slot in it,
// or a proxy covering one of its slots on the given date.
func (r *TeacherRepository) CanTeach(teacherID, courseID int, date time.Time) (bool, error) {
	var ok bool
	err := r.db.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM courses WHERE id = $1 AND teacher_id = $2)
		    OR EXISTS (SELECT 1 FROM schedules WHERE course_id = $1 AND teacher_id = $2)
		    OR EXISTS (SELECT 1 FROM proxy_assignments pa JOIN schedules s ON s.id = pa.schedule_id
		               WHERE s.course_id = $1 AND pa.proxy_teacher_id = $2 AND pa.date = $3::date)`,
		courseID, teacherID, date).Scan(&ok)
	return ok, err
}

func (r *TeacherRepository) Roster(courseID int, date time.Time) ([]models.RosterEntry, error) {
	rows, err := r.db.Query(`
		SELECT u.id, u.name, COALESCE(a.status, '')
		FROM enrollments e
		JOIN users u ON u.id = e.student_id
		LEFT JOIN attendance a ON a.course_id = e.course_id AND a.student_id = u.id AND a.date = $2::date
		WHERE e.course_id = $1
		ORDER BY u.name`, courseID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.RosterEntry{}
	for rows.Next() {
		var e models.RosterEntry
		if err := rows.Scan(&e.ID, &e.Name, &e.Status); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *TeacherRepository) CourseCode(courseID int) (string, error) {
	var code string
	err := r.db.QueryRow(`SELECT code FROM courses WHERE id = $1`, courseID).Scan(&code)
	return code, err
}

func (r *TeacherRepository) CreateAssignment(a *models.Assignment, due time.Time, maxMarks float64) error {
	return r.db.QueryRow(`
		INSERT INTO assignments (course_id, teacher_id, title, description, due_date, max_marks)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6)
		RETURNING id`,
		a.CourseID, a.TeacherID, a.Title, a.Description, due, maxMarks).Scan(&a.ID)
}

func (r *TeacherRepository) ListAssignments(teacherID int) ([]models.AssignmentRow, error) {
	rows, err := r.db.Query(`
		SELECT a.id, c.code, c.title, u.name, a.title, COALESCE(a.description, ''),
		       to_char(a.due_date, 'YYYY-MM-DD'), a.due_date::date < CURRENT_DATE, a.max_marks,
		       (SELECT COUNT(*) FROM submissions s WHERE s.assignment_id = a.id),
		       (SELECT COUNT(*) FROM enrollments e WHERE e.course_id = a.course_id)
		FROM assignments a
		JOIN courses c ON c.id = a.course_id
		JOIN users u ON u.id = a.teacher_id
		WHERE a.teacher_id = $1
		ORDER BY a.due_date DESC, a.id DESC LIMIT 50`, teacherID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.AssignmentRow
	for rows.Next() {
		var a models.AssignmentRow
		if err := rows.Scan(&a.ID, &a.CourseCode, &a.CourseTitle, &a.TeacherName, &a.Title, &a.Description,
			&a.DueDate, &a.Overdue, &a.MaxMarks, &a.Submitted, &a.Enrolled); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SaveAttendance upserts one row per student, skipping students who are not enrolled in the course.
// It also returns the students whose status just became Absent (new record, or changed from Present).
func (r *TeacherRepository) SaveAttendance(courseID int, date time.Time, statuses map[int]string) (int, []int, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()

	saved := 0
	var newlyAbsent []int
	for studentID, status := range statuses {
		var prev sql.NullString
		err := tx.QueryRow(`SELECT status FROM attendance WHERE course_id = $1 AND student_id = $2 AND date = $3::date`,
			courseID, studentID, date).Scan(&prev)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, nil, err
		}

		res, err := tx.Exec(`
			INSERT INTO attendance (course_id, student_id, date, status)
			SELECT $1::int, $2::int, $3::date, $4::text
			WHERE EXISTS (SELECT 1 FROM enrollments WHERE course_id = $1::int AND student_id = $2::int)
			ON CONFLICT (course_id, student_id, date) DO UPDATE SET status = EXCLUDED.status`,
			courseID, studentID, date, status)
		if err != nil {
			return 0, nil, err
		}
		n, _ := res.RowsAffected()
		saved += int(n)
		if n > 0 && status == "Absent" && (!prev.Valid || prev.String != "Absent") {
			newlyAbsent = append(newlyAbsent, studentID)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, nil, err
	}
	return saved, newlyAbsent, nil
}

// AttendanceDates lists the days that have saved attendance for a course, newest first.
func (r *TeacherRepository) AttendanceDates(courseID, limit int) ([]models.AttendanceDay, error) {
	rows, err := r.db.Query(`
		SELECT to_char(date, 'YYYY-MM-DD'),
		       COUNT(*) FILTER (WHERE status = 'Present'),
		       COUNT(*) FILTER (WHERE status = 'Absent')
		FROM attendance WHERE course_id = $1
		GROUP BY date ORDER BY date DESC LIMIT $2`, courseID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.AttendanceDay{}
	for rows.Next() {
		var d models.AttendanceDay
		if err := rows.Scan(&d.Date, &d.Present, &d.Absent); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// CourseAttendance returns how many classes a student attended out of those recorded for the course.
func (r *TeacherRepository) CourseAttendance(courseID, studentID int) (present, total int, err error) {
	err = r.db.QueryRow(`
		SELECT COUNT(*) FILTER (WHERE status = 'Present'), COUNT(*)
		FROM attendance WHERE course_id = $1 AND student_id = $2`, courseID, studentID).Scan(&present, &total)
	return
}

func (r *TeacherRepository) SaveExamResult(courseID, studentID int, title string, score, max float64, grade string) (bool, error) {
	res, err := r.db.Exec(`
		INSERT INTO exam_results (student_id, course_id, exam_title, score, max_score, grade)
		SELECT $1::int, $2::int, $3::text, $4::numeric, $5::numeric, $6::text
		WHERE EXISTS (SELECT 1 FROM enrollments WHERE course_id = $2::int AND student_id = $1::int)`,
		studentID, courseID, title, score, max, grade)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *TeacherRepository) MySchedule(teacherID int) ([]models.ScheduleRow, error) {
	rows, err := r.db.Query(scheduleSelect+` WHERE s.teacher_id = $1 ORDER BY `+dayOrder+`, s.start_time`, teacherID)
	if err != nil {
		return nil, err
	}
	return scanScheduleRows(rows)
}

func (r *TeacherRepository) MyProxyDuties(teacherID int) ([]models.ProxyDuty, error) {
	rows, err := r.db.Query(proxyDutySelect+` AND pa.proxy_teacher_id = $1`+proxyDutyOrder, teacherID)
	if err != nil {
		return nil, err
	}
	return scanProxyDuties(rows)
}
