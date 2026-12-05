package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"school-management-system/internal/models"
)

type ExamRepository struct {
	db *sql.DB
}

func NewExamRepository(db *sql.DB) *ExamRepository {
	return &ExamRepository{db: db}
}

func (r *ExamRepository) CreateExam(exam *models.OnlineExam, questions []models.ExamQuestion) (int, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var examID int
	err = tx.QueryRow(`
		INSERT INTO online_exams (course_id, teacher_id, title, total_marks, starts_at, ends_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		exam.CourseID, exam.TeacherID, exam.Title, exam.TotalMarks, exam.StartsAt, exam.EndsAt,
	).Scan(&examID)
	if err != nil {
		return 0, err
	}

	for idx, q := range questions {
		var qID int
		err = tx.QueryRow(`
			INSERT INTO exam_questions (exam_id, position, kind, prompt, marks)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id`,
			examID, idx+1, q.Kind, q.Prompt, q.Marks,
		).Scan(&qID)
		if err != nil {
			return 0, err
		}

		if q.Kind == "mcq" {
			for _, opt := range q.Options {
				if _, err := tx.Exec(`
					INSERT INTO exam_mcq_options (question_id, option_text, is_correct)
					VALUES ($1, $2, $3)`,
					qID, opt.Text, opt.IsCorrect,
				); err != nil {
					return 0, err
				}
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return examID, nil
}

func (r *ExamRepository) ListByTeacher(teacherID int) ([]models.OnlineExam, error) {
	rows, err := r.db.Query(`
		SELECT e.id, e.course_id, c.code, c.title, e.teacher_id, e.title, e.total_marks,
		       e.starts_at, e.ends_at,
		       (SELECT COUNT(*) FROM exam_questions q WHERE q.exam_id = e.id) AS q_cnt,
		       (SELECT COUNT(*) FROM exam_questions q WHERE q.exam_id = e.id AND q.kind = 'descriptive') AS d_cnt,
		       (SELECT COUNT(*) FROM exam_attempts a WHERE a.exam_id = e.id AND a.status IN ('submitted', 'graded')) AS s_cnt
		FROM online_exams e
		JOIN courses c ON c.id = e.course_id
		WHERE e.teacher_id = $1
		ORDER BY e.starts_at DESC`, teacherID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.OnlineExam
	now := time.Now()
	for rows.Next() {
		var e models.OnlineExam
		if err := rows.Scan(
			&e.ID, &e.CourseID, &e.CourseCode, &e.CourseTitle, &e.TeacherID,
			&e.Title, &e.TotalMarks, &e.StartsAt, &e.EndsAt,
			&e.QuestionCount, &e.DescriptiveCnt, &e.SubmissionCount,
		); err != nil {
			return nil, err
		}
		e.StartsAtDisplay = e.StartsAt.Local().Format("2006-01-02 15:04")
		e.EndsAtDisplay = e.EndsAt.Local().Format("2006-01-02 15:04")
		switch {
		case now.Before(e.StartsAt):
			e.State = "upcoming"
		case now.After(e.EndsAt):
			e.State = "ended"
		default:
			e.State = "live"
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *ExamRepository) GetExam(examID int) (*models.OnlineExam, error) {
	var e models.OnlineExam
	err := r.db.QueryRow(`
		SELECT e.id, e.course_id, c.code, c.title, e.teacher_id, u.name, e.title, e.total_marks,
		       e.starts_at, e.ends_at,
		       (SELECT COUNT(*) FROM exam_questions q WHERE q.exam_id = e.id) AS q_cnt,
		       (SELECT COUNT(*) FROM exam_questions q WHERE q.exam_id = e.id AND q.kind = 'descriptive') AS d_cnt
		FROM online_exams e
		JOIN courses c ON c.id = e.course_id
		JOIN users u ON u.id = e.teacher_id
		WHERE e.id = $1`, examID).Scan(
		&e.ID, &e.CourseID, &e.CourseCode, &e.CourseTitle, &e.TeacherID, &e.TeacherName,
		&e.Title, &e.TotalMarks, &e.StartsAt, &e.EndsAt, &e.QuestionCount, &e.DescriptiveCnt,
	)
	if err != nil {
		return nil, err
	}
	e.StartsAtDisplay = e.StartsAt.Local().Format("2006-01-02 15:04")
	e.EndsAtDisplay = e.EndsAt.Local().Format("2006-01-02 15:04")
	now := time.Now()
	switch {
	case now.Before(e.StartsAt):
		e.State = "upcoming"
	case now.After(e.EndsAt):
		e.State = "ended"
	default:
		e.State = "live"
	}
	return &e, nil
}

func (r *ExamRepository) GetQuestions(examID int) ([]models.ExamQuestion, error) {
	qRows, err := r.db.Query(`
		SELECT id, kind, prompt, marks
		FROM exam_questions
		WHERE exam_id = $1
		ORDER BY position ASC`, examID)
	if err != nil {
		return nil, err
	}
	defer qRows.Close()

	var questions []models.ExamQuestion
	qMap := map[int]int{}
	for qRows.Next() {
		var q models.ExamQuestion
		if err := qRows.Scan(&q.ID, &q.Kind, &q.Prompt, &q.Marks); err != nil {
			return nil, err
		}
		qMap[q.ID] = len(questions)
		questions = append(questions, q)
	}
	if err := qRows.Err(); err != nil {
		return nil, err
	}

	oRows, err := r.db.Query(`
		SELECT o.id, o.question_id, o.option_text, o.is_correct
		FROM exam_mcq_options o
		JOIN exam_questions q ON q.id = o.question_id
		WHERE q.exam_id = $1
		ORDER BY o.id ASC`, examID)
	if err != nil {
		return nil, err
	}
	defer oRows.Close()

	for oRows.Next() {
		var opt models.ExamMCQOption
		var qID int
		if err := oRows.Scan(&opt.ID, &qID, &opt.Text, &opt.IsCorrect); err != nil {
			return nil, err
		}
		if idx, ok := qMap[qID]; ok {
			questions[idx].Options = append(questions[idx].Options, opt)
		}
	}
	return questions, oRows.Err()
}

func (r *ExamRepository) ListForStudent(studentID, courseID int) ([]models.OnlineExam, error) {
	query := `
		SELECT e.id, e.course_id, c.code, c.title, e.teacher_id, u.name, e.title, e.total_marks,
		       e.starts_at, e.ends_at,
		       COALESCE(a.status, ''), a.score
		FROM online_exams e
		JOIN courses c ON c.id = e.course_id
		JOIN users u ON u.id = e.teacher_id
		JOIN enrollments en ON en.course_id = e.course_id AND en.student_id = $1
		LEFT JOIN exam_attempts a ON a.exam_id = e.id AND a.student_id = $1`
	args := []any{studentID}
	if courseID > 0 {
		query += ` WHERE e.course_id = $2`
		args = append(args, courseID)
	}
	query += ` ORDER BY e.starts_at DESC`

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now()
	var out []models.OnlineExam
	for rows.Next() {
		var e models.OnlineExam
		var score sql.NullFloat64
		if err := rows.Scan(
			&e.ID, &e.CourseID, &e.CourseCode, &e.CourseTitle, &e.TeacherID, &e.TeacherName,
			&e.Title, &e.TotalMarks, &e.StartsAt, &e.EndsAt, &e.AttemptStatus, &score,
		); err != nil {
			return nil, err
		}
		if score.Valid {
			v := score.Float64
			e.AttemptScore = &v
			e.AttemptScoreDisplay = fmt.Sprintf("%.1f", v)
		}
		e.StartsAtDisplay = e.StartsAt.Local().Format("2006-01-02 15:04")
		e.EndsAtDisplay = e.EndsAt.Local().Format("2006-01-02 15:04")
		switch {
		case now.Before(e.StartsAt):
			e.State = "upcoming"
		case now.After(e.EndsAt):
			e.State = "ended"
		default:
			e.State = "live"
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *ExamRepository) GetOrCreateAttempt(examID, studentID int, qOrder []int, optOrders map[int][]int) (*models.ExamAttempt, error) {
	qJSON, err := json.Marshal(qOrder)
	if err != nil {
		return nil, err
	}
	oJSON, err := json.Marshal(optOrders)
	if err != nil {
		return nil, err
	}

	_, err = r.db.Exec(`
		INSERT INTO exam_attempts (exam_id, student_id, question_order, option_orders)
		VALUES ($1, $2, $3::jsonb, $4::jsonb)
		ON CONFLICT (exam_id, student_id) DO NOTHING`,
		examID, studentID, string(qJSON), string(oJSON),
	)
	if err != nil {
		return nil, err
	}

	return r.GetAttempt(examID, studentID)
}

func (r *ExamRepository) GetAttempt(examID, studentID int) (*models.ExamAttempt, error) {
	var a models.ExamAttempt
	var qRaw, oRaw []byte
	var subAt sql.NullTime
	var score sql.NullFloat64
	err := r.db.QueryRow(`
		SELECT id, exam_id, student_id, question_order, option_orders, started_at,
		       submitted_at, auto_submitted, status, score, feedback
		FROM exam_attempts
		WHERE exam_id = $1 AND student_id = $2`, examID, studentID).Scan(
		&a.ID, &a.ExamID, &a.StudentID, &qRaw, &oRaw, &a.StartedAt,
		&subAt, &a.AutoSubmitted, &a.Status, &score, &a.Feedback,
	)
	if err != nil {
		return nil, err
	}
	if subAt.Valid {
		t := subAt.Time
		a.SubmittedAt = &t
	}
	if score.Valid {
		v := score.Float64
		a.Score = &v
	}
	_ = json.Unmarshal(qRaw, &a.QuestionOrder)
	_ = json.Unmarshal(oRaw, &a.OptionOrders)
	return &a, nil
}

type SubmittedAnswerInput struct {
	QuestionID       int
	SelectedOptionID int
	TextAnswer       string
	WorkStoredName   string
	WorkOriginalName string
	AwardedMarks     *float64
}

func (r *ExamRepository) SaveSubmission(attemptID int, autoSubmitted bool, status string, totalScore *float64, answers []SubmittedAnswerInput) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, ans := range answers {
		var optVal any
		if ans.SelectedOptionID > 0 {
			optVal = ans.SelectedOptionID
		}
		var marksVal any
		if ans.AwardedMarks != nil {
			marksVal = *ans.AwardedMarks
		}
		if _, err := tx.Exec(`
			INSERT INTO exam_answers (attempt_id, question_id, selected_option_id, text_answer, work_stored_name, work_original_name, awarded_marks)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (attempt_id, question_id) DO UPDATE SET
				selected_option_id = EXCLUDED.selected_option_id,
				text_answer = EXCLUDED.text_answer,
				work_stored_name = CASE WHEN EXCLUDED.work_stored_name <> '' THEN EXCLUDED.work_stored_name ELSE exam_answers.work_stored_name END,
				work_original_name = CASE WHEN EXCLUDED.work_original_name <> '' THEN EXCLUDED.work_original_name ELSE exam_answers.work_original_name END,
				awarded_marks = EXCLUDED.awarded_marks`,
			attemptID, ans.QuestionID, optVal, ans.TextAnswer, ans.WorkStoredName, ans.WorkOriginalName, marksVal,
		); err != nil {
			return err
		}
	}

	var scoreVal any
	if totalScore != nil {
		scoreVal = *totalScore
	}
	if _, err := tx.Exec(`
		UPDATE exam_attempts
		SET submitted_at = NOW(),
		    auto_submitted = $2,
		    status = $3,
		    score = $4
		WHERE id = $1 AND status = 'in_progress'`,
		attemptID, autoSubmitted, status, scoreVal,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *ExamRepository) SubmissionsForExam(examID int) ([]models.ExamSubmissionRow, error) {
	rows, err := r.db.Query(`
		SELECT a.id, u.id, u.name, u.email, a.status, a.auto_submitted, a.submitted_at, a.score, a.feedback
		FROM exam_attempts a
		JOIN users u ON u.id = a.student_id
		WHERE a.exam_id = $1 AND a.status IN ('submitted', 'graded')
		ORDER BY a.submitted_at ASC NULLS LAST`, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subs []models.ExamSubmissionRow
	subIdx := map[int]int{}
	for rows.Next() {
		var row models.ExamSubmissionRow
		var subAt sql.NullTime
		var score sql.NullFloat64
		if err := rows.Scan(
			&row.AttemptID, &row.StudentID, &row.StudentName, &row.StudentEmail,
			&row.Status, &row.AutoSubmitted, &subAt, &score, &row.Feedback,
		); err != nil {
			return nil, err
		}
		if subAt.Valid {
			row.SubmittedAt = subAt.Time.Local().Format("2006-01-02 15:04:05")
		}
		if score.Valid {
			v := score.Float64
			row.Score = &v
			row.ScoreDisplay = fmt.Sprintf("%.2f", v)
		}
		subIdx[row.AttemptID] = len(subs)
		subs = append(subs, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	ansRows, err := r.db.Query(`
		SELECT ans.attempt_id, q.id, q.position, q.kind, q.prompt, q.marks,
		       COALESCE(ans.selected_option_id, 0),
		       COALESCE(sel.option_text, ''),
		       COALESCE(sel.is_correct, FALSE),
		       COALESCE((SELECT option_text FROM exam_mcq_options WHERE question_id = q.id AND is_correct = TRUE LIMIT 1), ''),
		       ans.text_answer, ans.work_stored_name, ans.work_original_name, ans.awarded_marks
		FROM exam_answers ans
		JOIN exam_attempts a ON a.id = ans.attempt_id
		JOIN exam_questions q ON q.id = ans.question_id
		LEFT JOIN exam_mcq_options sel ON sel.id = ans.selected_option_id
		WHERE a.exam_id = $1
		ORDER BY q.position ASC`, examID)
	if err != nil {
		return nil, err
	}
	defer ansRows.Close()

	for ansRows.Next() {
		var attemptID int
		var ar models.ExamAnswerReview
		var awarded sql.NullFloat64
		if err := ansRows.Scan(
			&attemptID, &ar.QuestionID, &ar.Position, &ar.Kind, &ar.Prompt, &ar.MaxMarks,
			&ar.SelectedOptionID, &ar.SelectedText, &ar.IsCorrect, &ar.CorrectText,
			&ar.TextAnswer, &ar.WorkStoredName, &ar.WorkOriginalName, &awarded,
		); err != nil {
			return nil, err
		}
		if awarded.Valid {
			v := awarded.Float64
			ar.AwardedMarks = &v
		}
		if idx, ok := subIdx[attemptID]; ok {
			subs[idx].Answers = append(subs[idx].Answers, ar)
		}
	}
	return subs, ansRows.Err()
}

func (r *ExamRepository) GradeAttempt(attemptID int, perQuestionMarks map[int]float64, feedback string) (examID, studentID int, totalScore float64, err error) {
	tx, err := r.db.Begin()
	if err != nil {
		return 0, 0, 0, err
	}
	defer tx.Rollback()

	err = tx.QueryRow(`SELECT exam_id, student_id FROM exam_attempts WHERE id = $1`, attemptID).Scan(&examID, &studentID)
	if err != nil {
		return 0, 0, 0, err
	}

	for qID, pts := range perQuestionMarks {
		if _, err := tx.Exec(`
			UPDATE exam_answers SET awarded_marks = $1
			WHERE attempt_id = $2 AND question_id = $3`,
			pts, attemptID, qID,
		); err != nil {
			return 0, 0, 0, err
		}
	}

	err = tx.QueryRow(`
		SELECT COALESCE(SUM(awarded_marks), 0)
		FROM exam_answers
		WHERE attempt_id = $1`, attemptID).Scan(&totalScore)
	if err != nil {
		return 0, 0, 0, err
	}

	if _, err := tx.Exec(`
		UPDATE exam_attempts
		SET status = 'graded', score = $2, feedback = $3
		WHERE id = $1`, attemptID, totalScore, feedback); err != nil {
		return 0, 0, 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, 0, err
	}
	return examID, studentID, totalScore, nil
}

func (r *ExamRepository) GetWorkFile(answerID int) (examID, courseID, teacherID, studentID int, storedName, originalName string, err error) {
	err = r.db.QueryRow(`
		SELECT e.id, e.course_id, e.teacher_id, a.student_id, ans.work_stored_name, ans.work_original_name
		FROM exam_answers ans
		JOIN exam_attempts a ON a.id = ans.attempt_id
		JOIN online_exams e ON e.id = a.exam_id
		WHERE ans.id = $1`, answerID).Scan(&examID, &courseID, &teacherID, &studentID, &storedName, &originalName)
	return
}

func (r *ExamRepository) ClaimUpcomingReminders(ctx context.Context) ([]models.OnlineExam, error) {
	rows, err := r.db.QueryContext(ctx, `
		UPDATE online_exams e
		SET notified_30m = TRUE
		FROM courses c
		WHERE e.course_id = c.id
		  AND e.notified_30m = FALSE
		  AND e.starts_at > NOW()
		  AND e.starts_at <= NOW() + INTERVAL '30 minutes'
		RETURNING e.id, e.course_id, c.code, c.title, e.title, e.starts_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.OnlineExam
	for rows.Next() {
		var e models.OnlineExam
		if err := rows.Scan(&e.ID, &e.CourseID, &e.CourseCode, &e.CourseTitle, &e.Title, &e.StartsAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type ExpiredAttempt struct {
	AttemptID int
	ExamID    int
	StudentID int
}

func (r *ExamRepository) FindExpiredInProgress(ctx context.Context) ([]ExpiredAttempt, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT a.id, a.exam_id, a.student_id
		FROM exam_attempts a
		JOIN online_exams e ON e.id = a.exam_id
		WHERE a.status = 'in_progress' AND e.ends_at <= NOW()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ExpiredAttempt
	for rows.Next() {
		var ea ExpiredAttempt
		if err := rows.Scan(&ea.AttemptID, &ea.ExamID, &ea.StudentID); err != nil {
			return nil, err
		}
		out = append(out, ea)
	}
	return out, rows.Err()
}

func (r *ExamRepository) GetAttemptAnswers(attemptID int) (map[int]SubmittedAnswerInput, error) {
	rows, err := r.db.Query(`
		SELECT question_id, COALESCE(selected_option_id, 0), text_answer, work_stored_name, work_original_name
		FROM exam_answers
		WHERE attempt_id = $1`, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[int]SubmittedAnswerInput{}
	for rows.Next() {
		var a SubmittedAnswerInput
		if err := rows.Scan(&a.QuestionID, &a.SelectedOptionID, &a.TextAnswer, &a.WorkStoredName, &a.WorkOriginalName); err != nil {
			return nil, err
		}
		out[a.QuestionID] = a
	}
	return out, rows.Err()
}

func (r *ExamRepository) StudentIDsForCourse(courseID int) ([]int, error) {
	rows, err := r.db.Query(`SELECT student_id FROM enrollments WHERE course_id = $1`, courseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *ExamRepository) AttemptExamID(attemptID int) (int, error) {
	var examID int
	err := r.db.QueryRow(`SELECT exam_id FROM exam_attempts WHERE id = $1`, attemptID).Scan(&examID)
	return examID, err
}

func (r *ExamRepository) GetWorkFileByAttemptAndQuestion(attemptID, questionID int) (examID, courseID, teacherID, studentID int, storedName, originalName string, err error) {
	err = r.db.QueryRow(`
		SELECT e.id, e.course_id, e.teacher_id, a.student_id, ans.work_stored_name, ans.work_original_name
		FROM exam_answers ans
		JOIN exam_attempts a ON a.id = ans.attempt_id
		JOIN online_exams e ON e.id = a.exam_id
		WHERE ans.attempt_id = $1 AND ans.question_id = $2`, attemptID, questionID).
		Scan(&examID, &courseID, &teacherID, &studentID, &storedName, &originalName)
	return
}
