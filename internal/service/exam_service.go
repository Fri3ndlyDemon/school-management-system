package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
	"mime/multipart"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

type ExamService struct {
	repo        *repository.ExamRepository
	teacherRepo *repository.TeacherRepository
	files       *FileStore
	notifier    *NotificationService
	shuffleSeed string
}

func NewExamService(repo *repository.ExamRepository, teacherRepo *repository.TeacherRepository,
	files *FileStore, notifier *NotificationService, shuffleSeed string) *ExamService {
	return &ExamService{
		repo:        repo,
		teacherRepo: teacherRepo,
		files:       files,
		notifier:    notifier,
		shuffleSeed: shuffleSeed,
	}
}

func deterministicShuffle(ids []int, key string) []int {
	out := append([]int(nil), ids...)
	sum := sha256.Sum256([]byte(key))
	seed := int64(binary.BigEndian.Uint64(sum[:8]))
	rng := rand.New(rand.NewSource(seed))
	rng.Shuffle(len(out), func(i, j int) {
		out[i], out[j] = out[j], out[i]
	})
	return out
}

func parseDateTimeLocal(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	layouts := []string{"2006-01-02T15:04", "2006-01-02 15:04"}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("invalid datetime")
}

// validate the exam configuration, store questions/options, and notify enrolled students
func (s *ExamService) CreateExam(teacherID, courseID int, title string, totalMarks float64,
	startsRaw, endsRaw string, questions []models.ExamQuestion) error {

	title = strings.TrimSpace(title)
	if title == "" {
		return userErr("Exam title is required.")
	}
	if courseID <= 0 {
		return userErr("Choose a course.")
	}
	ok, err := s.teacherRepo.CanTeach(teacherID, courseID, today())
	if err != nil {
		return err
	}
	if !ok {
		return userErr("You are not assigned to that course.")
	}
	if totalMarks <= 0 || totalMarks > 1000 {
		return userErr("Total marks must be between 1 and 1000.")
	}

	startsAt, err := parseDateTimeLocal(startsRaw)
	if err != nil {
		return userErr("Enter a valid start date and time.")
	}
	endsAt, err := parseDateTimeLocal(endsRaw)
	if err != nil {
		return userErr("Enter a valid end date and time.")
	}
	if !endsAt.After(startsAt) {
		return userErr("End time must be after start time.")
	}
	if !endsAt.After(time.Now()) {
		return userErr("End time must be in the future.")
	}
	if len(questions) == 0 {
		return userErr("Add at least one question.")
	}

	var questionSum float64
	for i := range questions {
		q := &questions[i]
		q.Prompt = strings.TrimSpace(q.Prompt)
		if q.Prompt == "" {
			return userErr("Question %d prompt is required.", i+1)
		}
		if q.Marks <= 0 {
			return userErr("Question %d marks must be greater than 0.", i+1)
		}
		questionSum += q.Marks

		switch q.Kind {
		case "mcq":
			var cleaned []models.ExamMCQOption
			correctCount := 0
			for _, opt := range q.Options {
				txt := strings.TrimSpace(opt.Text)
				if txt == "" {
					continue
				}
				if opt.IsCorrect {
					correctCount++
				}
				cleaned = append(cleaned, models.ExamMCQOption{Text: txt, IsCorrect: opt.IsCorrect})
			}
			if len(cleaned) < 2 {
				return userErr("Question %d (MCQ) needs at least 2 options.", i+1)
			}
			if correctCount != 1 {
				return userErr("Question %d (MCQ) must have exactly one correct answer selected.", i+1)
			}
			q.Options = cleaned
		case "descriptive":
			q.Options = nil
		default:
			return userErr("Question %d has an invalid type.", i+1)
		}
	}

	if math.Abs(questionSum-totalMarks) > 0.01 {
		return userErr("Sum of question marks (%.2f) must equal total exam marks (%.2f).", questionSum, totalMarks)
	}

	exam := &models.OnlineExam{
		CourseID:   courseID,
		TeacherID:  teacherID,
		Title:      title,
		TotalMarks: totalMarks,
		StartsAt:   startsAt,
		EndsAt:     endsAt,
	}
	if _, err := s.repo.CreateExam(exam, questions); err != nil {
		return err
	}

	code, _ := s.teacherRepo.CourseCode(courseID)
	if studentIDs, err := s.repo.StudentIDsForCourse(courseID); err == nil && len(studentIDs) > 0 {
		msg := fmt.Sprintf("New online exam scheduled in %s: \"%s\" (Starts %s, Ends %s)",
			code, title, startsAt.Format("Jan 2 15:04"), endsAt.Format("15:04"))
		if nerr := s.notifier.NotifyMany(studentIDs, msg); nerr != nil {
			log.Printf("exam assignment notification failed: %v", nerr)
		}
	}
	return nil
}

func (s *ExamService) TeacherExams(teacherID int) ([]models.OnlineExam, error) {
	return s.repo.ListByTeacher(teacherID)
}

func (s *ExamService) StudentExams(studentID, courseID int) ([]models.OnlineExam, error) {
	return s.repo.ListForStudent(studentID, courseID)
}

// open the exam room for an enrolled student and shuffle questions & mcq options
func (s *ExamService) StartOrLoadAttempt(studentID, examID int) (*models.StudentTakeExamPage, error) {
	exam, err := s.repo.GetExam(examID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	studentIDs, err := s.repo.StudentIDsForCourse(exam.CourseID)
	if err != nil {
		return nil, err
	}
	enrolled := false
	for _, id := range studentIDs {
		if id == studentID {
			enrolled = true
			break
		}
	}
	if !enrolled {
		return nil, ErrNotFound
	}

	now := time.Now()
	if now.Before(exam.StartsAt) {
		return nil, userErr("This exam has not started yet. It opens at %s.", exam.StartsAtDisplay)
	}

	questions, err := s.repo.GetQuestions(examID)
	if err != nil {
		return nil, err
	}

	qIDs := make([]int, len(questions))
	qByID := make(map[int]models.ExamQuestion, len(questions))
	optOrders := make(map[int][]int, len(questions))
	for i, q := range questions {
		qIDs[i] = q.ID
		qByID[q.ID] = q
		if q.Kind == "mcq" {
			oIDs := make([]int, len(q.Options))
			for j, opt := range q.Options {
				oIDs[j] = opt.ID
			}
			optOrders[q.ID] = deterministicShuffle(oIDs, fmt.Sprintf("%s:exam:%d:student:%d:q:%d", s.shuffleSeed, examID, studentID, q.ID))
		}
	}
	shuffledQIDs := deterministicShuffle(qIDs, fmt.Sprintf("%s:exam:%d:student:%d:questions", s.shuffleSeed, examID, studentID))

	attempt, err := s.repo.GetOrCreateAttempt(examID, studentID, shuffledQIDs, optOrders)
	if err != nil {
		return nil, err
	}

	// if time has ended while the attempt was still open, auto submit it immediately and close the exam panel
	if attempt.Status == "in_progress" && !now.Before(exam.EndsAt) {
		_ = s.finalizeSubmission(exam, attempt, questions, nil, nil, true)
		attempt, _ = s.repo.GetAttempt(examID, studentID)
	}

	orderedQuestions := make([]models.ExamQuestion, 0, len(attempt.QuestionOrder))
	for _, qid := range attempt.QuestionOrder {
		q, ok := qByID[qid]
		if !ok {
			continue
		}
		if q.Kind == "mcq" {
			optByID := make(map[int]models.ExamMCQOption, len(q.Options))
			for _, o := range q.Options {
				optByID[o.ID] = o
			}
			var orderedOpts []models.ExamMCQOption
			for _, oid := range attempt.OptionOrders[qid] {
				if o, ok := optByID[oid]; ok {
					orderedOpts = append(orderedOpts, o)
				}
			}
			q.Options = orderedOpts
		}
		orderedQuestions = append(orderedQuestions, q)
	}

	return &models.StudentTakeExamPage{
		Exam:      *exam,
		Attempt:   *attempt,
		Questions: orderedQuestions,
		EndsAtMs:  exam.EndsAt.UnixMilli(),
	}, nil
}

type UploadedWork struct {
	File   multipart.File
	Header *multipart.FileHeader
}

// record the students responses, grade mcq only exams immediately, and send results
func (s *ExamService) SubmitAttempt(studentID, examID int, selectedOptions map[int]int, textAnswers map[int]string,
	uploads map[int]UploadedWork, autoSubmitted bool) error {

	exam, err := s.repo.GetExam(examID)
	if errors.Is(err, sql.ErrNoRows) {
		return userErr("Exam not found.")
	}
	if err != nil {
		return err
	}

	attempt, err := s.repo.GetAttempt(examID, studentID)
	if errors.Is(err, sql.ErrNoRows) {
		return userErr("You have not joined this exam.")
	}
	if err != nil {
		return err
	}
	if attempt.Status != "in_progress" {
		return userErr("Your exam response has already been submitted.")
	}

	// allow a 10-second network grace period for client auto submit fired right at ends_at
	if time.Now().After(exam.EndsAt.Add(10 * time.Second)) {
		autoSubmitted = true
	}

	questions, err := s.repo.GetQuestions(examID)
	if err != nil {
		return err
	}
	return s.finalizeSubmission(exam, attempt, questions, selectedOptions, textAnswers, autoSubmitted, uploads)
}

func (s *ExamService) finalizeSubmission(exam *models.OnlineExam, attempt *models.ExamAttempt,
	questions []models.ExamQuestion, selectedOptions map[int]int, textAnswers map[int]string,
	autoSubmitted bool, uploadSets ...map[int]UploadedWork) error {

	var uploads map[int]UploadedWork
	if len(uploadSets) > 0 {
		uploads = uploadSets[0]
	}

	existingAnswers, _ := s.repo.GetAttemptAnswers(attempt.ID)
	var inputs []repository.SubmittedAnswerInput
	var storedFiles []string

	mcqOnly := true
	var autoScore float64

	for _, q := range questions {
		in := repository.SubmittedAnswerInput{
			QuestionID: q.ID,
		}
		if prev, ok := existingAnswers[q.ID]; ok {
			in = prev
		}

		if q.Kind == "mcq" {
			if optID, ok := selectedOptions[q.ID]; ok && optID > 0 {
				in.SelectedOptionID = optID
			}
			pts := 0.0
			for _, o := range q.Options {
				if o.ID == in.SelectedOptionID && o.IsCorrect {
					pts = q.Marks
					break
				}
			}
			in.AwardedMarks = &pts
			autoScore += pts
		} else {
			mcqOnly = false
			if txt, ok := textAnswers[q.ID]; ok {
				txt = strings.TrimSpace(txt)
				if utf8.RuneCountInString(txt) > maxAnswerLen {
					txt = string([]rune(txt)[:maxAnswerLen])
				}
				in.TextAnswer = txt
			}
			if up, ok := uploads[q.ID]; ok && up.File != nil && up.Header != nil {
				ext := strings.ToLower(filepath.Ext(up.Header.Filename))
				if ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".webp" {
					for _, f := range storedFiles {
						s.files.Remove(f)
					}
					return userErr("Work images must be PNG, JPG, or WEBP.")
				}
				stored, _, err := s.files.Save(up.File, ext)
				if err != nil {
					for _, f := range storedFiles {
						s.files.Remove(f)
					}
					return err
				}
				storedFiles = append(storedFiles, stored)
				in.WorkStoredName = stored
				in.WorkOriginalName = cleanOriginalName(up.Header.Filename)
			}
		}
		inputs = append(inputs, in)
	}

	status := "submitted"
	var scorePtr *float64
	if mcqOnly {
		status = "graded"
		scorePtr = &autoScore
	}

	if err := s.repo.SaveSubmission(attempt.ID, autoSubmitted, status, scorePtr, inputs); err != nil {
		for _, f := range storedFiles {
			s.files.Remove(f)
		}
		return err
	}

	if mcqOnly {
		grade := letterGrade(autoScore / exam.TotalMarks * 100)
		_, _ = s.teacherRepo.SaveExamResult(exam.CourseID, attempt.StudentID, exam.Title, autoScore, exam.TotalMarks, grade)
		msg := fmt.Sprintf("Online exam graded (%s - %s): %.1f / %.1f (%s)",
			exam.CourseCode, exam.Title, autoScore, exam.TotalMarks, grade)
		if nerr := s.notifier.Notify(attempt.StudentID, msg); nerr != nil {
			log.Printf("mcq exam result notification failed: %v", nerr)
		}
	}
	return nil
}

func (s *ExamService) ReviewSubmissions(teacherID, examID int) (*models.TeacherExamSubmissionsPage, error) {
	exam, err := s.repo.GetExam(examID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if exam.TeacherID != teacherID {
		ok, err := s.teacherRepo.CanTeach(teacherID, exam.CourseID, today())
		if err != nil || !ok {
			return nil, ErrNotFound
		}
	}
	rows, err := s.repo.SubmissionsForExam(examID)
	if err != nil {
		return nil, err
	}
	return &models.TeacherExamSubmissionsPage{
		Exam: *exam,
		Rows: rows,
	}, nil
}

// save marks for all descriptive questions on an attempt, publish the exam result, and notify the student
func (s *ExamService) GradeSubmission(teacherID, attemptID int, marksByQuestion map[int]float64, feedback string) (int, error) {
	examID, err := s.repo.AttemptExamID(attemptID)
	if err != nil {
		return 0, userErr("Submission not found.")
	}
	exam, err := s.repo.GetExam(examID)
	if err != nil {
		return 0, err
	}
	if exam.TeacherID != teacherID {
		ok, err := s.teacherRepo.CanTeach(teacherID, exam.CourseID, today())
		if err != nil || !ok {
			return 0, userErr("You do not have permission to grade this exam.")
		}
	}

	questions, err := s.repo.GetQuestions(examID)
	if err != nil {
		return examID, err
	}
	for _, q := range questions {
		if q.Kind != "descriptive" {
			continue
		}
		pts, ok := marksByQuestion[q.ID]
		if !ok {
			return examID, userErr("Enter marks for every descriptive question.")
		}
		if pts < 0 || pts > q.Marks {
			return examID, userErr("Marks for question %d must be between 0 and %g.", q.ID, q.Marks)
		}
	}

	feedback = strings.TrimSpace(feedback)
	if utf8.RuneCountInString(feedback) > 2000 {
		return examID, userErr("Feedback must be 2000 characters or fewer.")
	}

	_, studentID, totalScore, err := s.repo.GradeAttempt(attemptID, marksByQuestion, feedback)
	if err != nil {
		return examID, err
	}

	grade := letterGrade(totalScore / exam.TotalMarks * 100)
	if _, err := s.teacherRepo.SaveExamResult(exam.CourseID, studentID, exam.Title, totalScore, exam.TotalMarks, grade); err != nil {
		return examID, err
	}

	msg := fmt.Sprintf("Your online exam \"%s\" (%s) has been graded: %.1f / %.1f (%s)",
		exam.Title, exam.CourseCode, totalScore, exam.TotalMarks, grade)
	if nerr := s.notifier.Notify(studentID, msg); nerr != nil {
		log.Printf("exam grade notification failed: %v", nerr)
	}
	return examID, nil
}

func (s *ExamService) OpenWorkImage(userID int, role string, attemptID, questionID int) (*OpenedFile, error) {
	_, courseID, teacherID, studentID, storedName, originalName, err := s.repo.GetWorkFileByAttemptAndQuestion(attemptID, questionID)
	if errors.Is(err, sql.ErrNoRows) || storedName == "" {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	allowed := false
	switch role {
	case "admin":
		allowed = true
	case "student":
		allowed = studentID == userID
	case "teacher":
		allowed = teacherID == userID
		if !allowed {
			allowed, _ = s.teacherRepo.CanTeach(userID, courseID, today())
		}
	}
	if !allowed {
		return nil, ErrNotFound
	}
	if originalName == "" {
		originalName = storedName
	}
	return &OpenedFile{Path: s.files.Path(storedName), Name: originalName}, nil
}

// send 30 minute pre exam reminders and auto submits any in progress attempts whose exam end time has passed
func (s *ExamService) RunMaintenance(ctx context.Context) {
	upcoming, err := s.repo.ClaimUpcomingReminders(ctx)
	if err != nil {
		log.Printf("exam 30m reminder check failed: %v", err)
	} else {
		for _, e := range upcoming {
			ids, err := s.repo.StudentIDsForCourse(e.CourseID)
			if err != nil {
				continue
			}
			msg := fmt.Sprintf("Reminder: Online exam \"%s\" (%s) starts in less than 30 minutes at %s.",
				e.Title, e.CourseCode, e.StartsAt.Local().Format("15:04"))
			if nerr := s.notifier.NotifyMany(ids, msg); nerr != nil {
				log.Printf("exam 30m notification failed: %v", nerr)
			}
		}
	}

	expired, err := s.repo.FindExpiredInProgress(ctx)
	if err != nil {
		log.Printf("exam expiration check failed: %v", err)
		return
	}
	for _, ea := range expired {
		exam, err := s.repo.GetExam(ea.ExamID)
		if err != nil {
			continue
		}
		attempt, err := s.repo.GetAttempt(ea.ExamID, ea.StudentID)
		if err != nil || attempt.Status != "in_progress" {
			continue
		}
		questions, err := s.repo.GetQuestions(ea.ExamID)
		if err != nil {
			continue
		}
		if err := s.finalizeSubmission(exam, attempt, questions, nil, nil, true); err != nil {
			log.Printf("auto-submit failed for attempt %d: %v", ea.AttemptID, err)
		}
	}
}
