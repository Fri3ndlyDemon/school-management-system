package repository

import (
	"database/sql"
	"strconv"

	"school-management-system/internal/models"
)

type SubmissionRepository struct {
	db *sql.DB
}

func NewSubmissionRepository(db *sql.DB) *SubmissionRepository {
	return &SubmissionRepository{db: db}
}

type AssignmentMeta struct {
	ID         int
	CourseID   int
	TeacherID  int
	Title      string
	CourseCode string
	DueDate    string
	MaxMarks   float64
}

func (r *SubmissionRepository) Assignment(id int) (*AssignmentMeta, error) {
	a := &AssignmentMeta{}
	err := r.db.QueryRow(`
		SELECT a.id, a.course_id, a.teacher_id, a.title, c.code, to_char(a.due_date, 'YYYY-MM-DD'), a.max_marks
		FROM assignments a JOIN courses c ON c.id = a.course_id WHERE a.id = $1`, id).
		Scan(&a.ID, &a.CourseID, &a.TeacherID, &a.Title, &a.CourseCode, &a.DueDate, &a.MaxMarks)
	return a, err
}

func (r *SubmissionRepository) IsEnrolled(studentID, courseID int) (bool, error) {
	var ok bool
	err := r.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM enrollments WHERE student_id = $1 AND course_id = $2)`, studentID, courseID).Scan(&ok)
	return ok, err
}

type ExistingSubmission struct {
	ID           int
	StoredName   string
	OriginalName string
	SizeBytes    int64
	Graded       bool
}

// Existing returns sql.ErrNoRows when the student has not submitted yet.
func (r *SubmissionRepository) Existing(assignmentID, studentID int) (*ExistingSubmission, error) {
	e := &ExistingSubmission{}
	err := r.db.QueryRow(`
		SELECT id, COALESCE(stored_name, ''), COALESCE(original_name, ''), COALESCE(size_bytes, 0), marks IS NOT NULL
		FROM submissions WHERE assignment_id = $1 AND student_id = $2`, assignmentID, studentID).
		Scan(&e.ID, &e.StoredName, &e.OriginalName, &e.SizeBytes, &e.Graded)
	return e, err
}

// Save inserts or replaces a submission; a graded submission is never replaced.
func (r *SubmissionRepository) Save(assignmentID, studentID int, answer, stored, original string, size int64) error {
	_, err := r.db.Exec(`
		INSERT INTO submissions (assignment_id, student_id, answer_text, stored_name, original_name, size_bytes)
		VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6::bigint, 0))
		ON CONFLICT (assignment_id, student_id) DO UPDATE SET
			answer_text = EXCLUDED.answer_text, stored_name = EXCLUDED.stored_name,
			original_name = EXCLUDED.original_name, size_bytes = EXCLUDED.size_bytes, submitted_at = NOW()
		WHERE submissions.marks IS NULL`,
		assignmentID, studentID, answer, stored, original, size)
	return err
}

// ForAssignment lists every enrolled student with their submission, if any.
func (r *SubmissionRepository) ForAssignment(assignmentID int) ([]models.SubmissionRow, error) {
	rows, err := r.db.Query(`
		SELECT COALESCE(s.id, 0), u.id, u.name,
		       CASE WHEN s.id IS NULL THEN '' WHEN s.marks IS NOT NULL THEN 'graded' ELSE 'submitted' END,
		       COALESCE(s.answer_text, ''), COALESCE(s.original_name, ''),
		       COALESCE(to_char(s.submitted_at, 'YYYY-MM-DD HH24:MI'), ''),
		       COALESCE(s.submitted_at::date > a.due_date::date, FALSE),
		       s.marks, COALESCE(s.feedback, '')
		FROM assignments a
		JOIN enrollments e ON e.course_id = a.course_id
		JOIN users u ON u.id = e.student_id
		LEFT JOIN submissions s ON s.assignment_id = a.id AND s.student_id = u.id
		WHERE a.id = $1
		ORDER BY u.name`, assignmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.SubmissionRow
	for rows.Next() {
		var x models.SubmissionRow
		var marks sql.NullFloat64
		if err := rows.Scan(&x.SubID, &x.StudentID, &x.StudentName, &x.Status, &x.Answer, &x.FileName,
			&x.SubmittedAt, &x.Late, &marks, &x.Feedback); err != nil {
			return nil, err
		}
		if marks.Valid {
			x.Marks = strconv.FormatFloat(marks.Float64, 'f', -1, 64)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type SubmissionMeta struct {
	ID           int
	AssignmentID int
	StudentID    int
	CourseID     int
	TeacherID    int
	StoredName   string
	OriginalName string
	MaxMarks     float64
}

func (r *SubmissionRepository) Get(id int) (*SubmissionMeta, error) {
	m := &SubmissionMeta{}
	err := r.db.QueryRow(`
		SELECT s.id, s.assignment_id, s.student_id, a.course_id, a.teacher_id,
		       COALESCE(s.stored_name, ''), COALESCE(s.original_name, ''), a.max_marks
		FROM submissions s JOIN assignments a ON a.id = s.assignment_id WHERE s.id = $1`, id).
		Scan(&m.ID, &m.AssignmentID, &m.StudentID, &m.CourseID, &m.TeacherID, &m.StoredName, &m.OriginalName, &m.MaxMarks)
	return m, err
}

func (r *SubmissionRepository) Grade(id int, marks float64, feedback string) error {
	_, err := r.db.Exec(`UPDATE submissions SET marks = $1, feedback = NULLIF($2, ''), graded_at = NOW() WHERE id = $3`, marks, feedback, id)
	return err
}

// DeleteAssignment removes an assignment the teacher owns; its submissions go with it.
// It returns sql.ErrNoRows when the assignment does not exist or belongs to someone else.
func (r *SubmissionRepository) DeleteAssignment(id, teacherID int) error {
	var deleted int
	return r.db.QueryRow(`DELETE FROM assignments WHERE id = $1 AND teacher_id = $2 RETURNING id`, id, teacherID).Scan(&deleted)
}

// StoredFiles lists the uploaded files attached to an assignment's submissions.
func (r *SubmissionRepository) StoredFiles(assignmentID int) ([]string, error) {
	rows, err := r.db.Query(`SELECT stored_name FROM submissions WHERE assignment_id = $1 AND stored_name IS NOT NULL`, assignmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
