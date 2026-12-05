package service

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"strings"
	"unicode/utf8"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

const maxAnswerLen = 10000

type SubmissionService struct {
	repo        *repository.SubmissionRepository
	teacherRepo *repository.TeacherRepository
	userRepo    *repository.UserRepository
	files       *FileStore
	notifier    *NotificationService
}

func NewSubmissionService(repo *repository.SubmissionRepository, teacherRepo *repository.TeacherRepository,
	userRepo *repository.UserRepository, files *FileStore, notifier *NotificationService) *SubmissionService {
	return &SubmissionService{repo: repo, teacherRepo: teacherRepo, userRepo: userRepo, files: files, notifier: notifier}
}

// Submit saves a student's answer (text, a file, or both). Students can resubmit until a teacher grades it.
func (s *SubmissionService) Submit(studentID, assignmentID int, answer string, file multipart.File, header *multipart.FileHeader) error {
	answer = strings.TrimSpace(answer)
	if utf8.RuneCountInString(answer) > maxAnswerLen {
		return userErr("Your answer is too long (max %d characters). Attach it as a file instead.", maxAnswerLen)
	}

	a, err := s.repo.Assignment(assignmentID)
	if errors.Is(err, sql.ErrNoRows) {
		return userErr("Assignment not found.")
	}
	if err != nil {
		return err
	}
	enrolled, err := s.repo.IsEnrolled(studentID, a.CourseID)
	if err != nil {
		return err
	}
	if !enrolled {
		return userErr("Assignment not found.")
	}

	existing, err := s.repo.Existing(assignmentID, studentID)
	hasExisting := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if hasExisting && existing.Graded {
		return userErr("This submission has already been graded and can't be changed.")
	}

	stored, original := "", ""
	var size int64
	newFile := false
	if file != nil && header != nil {
		ext, err := checkUpload(header)
		if err != nil {
			return err
		}
		stored, size, err = s.files.Save(file, ext)
		if err != nil {
			return err
		}
		original = cleanOriginalName(header.Filename)
		newFile = true
	} else if hasExisting {
		stored, original, size = existing.StoredName, existing.OriginalName, existing.SizeBytes
	}

	if answer == "" && stored == "" {
		return userErr("Write an answer or attach a file.")
	}

	if err := s.repo.Save(assignmentID, studentID, answer, stored, original, size); err != nil {
		if newFile {
			s.files.Remove(stored)
		}
		return err
	}
	if newFile && hasExisting && existing.StoredName != "" {
		s.files.Remove(existing.StoredName)
	}

	if student, err := s.userRepo.GetByID(studentID); err == nil {
		msg := fmt.Sprintf("%s submitted \"%s\" (%s)", student.Name, a.Title, a.CourseCode)
		if nerr := s.notifier.Notify(a.TeacherID, msg); nerr != nil {
			log.Printf("submission notification failed: %v", nerr)
		}
	}
	return nil
}

func (s *SubmissionService) canReview(teacherID int, a *repository.AssignmentMeta) (bool, error) {
	if a.TeacherID == teacherID {
		return true, nil
	}
	return s.teacherRepo.CanTeach(teacherID, a.CourseID, today())
}

// Review loads the review page data for an assignment the teacher is responsible for.
func (s *SubmissionService) Review(teacherID, assignmentID int) (*models.SubmissionsPage, error) {
	a, err := s.repo.Assignment(assignmentID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ok, err := s.canReview(teacherID, a)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	rows, err := s.repo.ForAssignment(assignmentID)
	if err != nil {
		return nil, err
	}
	return &models.SubmissionsPage{
		Assignment: models.SubAssignment{ID: a.ID, CourseCode: a.CourseCode, Title: a.Title, DueDate: a.DueDate, MaxMarks: a.MaxMarks},
		Rows:       rows,
	}, nil
}

// Grade records marks and feedback and tells the student. It returns the assignment id for the redirect.
func (s *SubmissionService) Grade(teacherID, submissionID int, marks float64, feedback string) (int, error) {
	sub, err := s.repo.Get(submissionID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, userErr("Submission not found.")
	}
	if err != nil {
		return 0, err
	}
	a, err := s.repo.Assignment(sub.AssignmentID)
	if err != nil {
		return 0, err
	}
	ok, err := s.canReview(teacherID, a)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, userErr("Submission not found.")
	}
	if marks < 0 || marks > sub.MaxMarks {
		return sub.AssignmentID, userErr("Marks must be between 0 and %g.", sub.MaxMarks)
	}
	feedback = strings.TrimSpace(feedback)
	if utf8.RuneCountInString(feedback) > 2000 {
		return sub.AssignmentID, userErr("Feedback is too long (max 2000 characters).")
	}
	if err := s.repo.Grade(submissionID, marks, feedback); err != nil {
		return sub.AssignmentID, err
	}
	msg := fmt.Sprintf("Your submission for \"%s\" (%s) was graded: %g / %g", a.Title, a.CourseCode, marks, sub.MaxMarks)
	if nerr := s.notifier.Notify(sub.StudentID, msg); nerr != nil {
		log.Printf("grade notification failed: %v", nerr)
	}
	return sub.AssignmentID, nil
}

// Open returns the stored file of a submission for its owner, the responsible teacher, or an admin.
func (s *SubmissionService) Open(userID int, role string, submissionID int) (*OpenedFile, error) {
	sub, err := s.repo.Get(submissionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if sub.StoredName == "" {
		return nil, ErrNotFound
	}

	allowed := false
	switch role {
	case "admin":
		allowed = true
	case "student":
		allowed = sub.StudentID == userID
	case "teacher":
		allowed = sub.TeacherID == userID
		if !allowed {
			allowed, err = s.teacherRepo.CanTeach(userID, sub.CourseID, today())
			if err != nil {
				return nil, err
			}
		}
	}
	if !allowed {
		return nil, ErrNotFound
	}
	name := sub.OriginalName
	if name == "" {
		name = sub.StoredName
	}
	return &OpenedFile{Path: s.files.Path(sub.StoredName), Name: name}, nil
}

// DeleteAssignment removes an assignment the teacher posted, with its submissions and uploaded files.
func (s *SubmissionService) DeleteAssignment(teacherID, assignmentID int) error {
	if assignmentID <= 0 {
		return userErr("Choose an assignment.")
	}
	files, err := s.repo.StoredFiles(assignmentID)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteAssignment(assignmentID, teacherID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("Assignment not found, or it was posted by someone else.")
		}
		return err
	}
	for _, f := range files {
		s.files.Remove(f)
	}
	return nil
}
