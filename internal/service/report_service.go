package service

import (
	"database/sql"
	"errors"
	"time"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

type ReportService struct {
	repo        *repository.ReportRepository
	teacherRepo *repository.TeacherRepository
}

func NewReportService(repo *repository.ReportRepository, teacherRepo *repository.TeacherRepository) *ReportService {
	return &ReportService{repo: repo, teacherRepo: teacherRepo}
}

// DefaultRange is the last 30 days, ending today.
func DefaultRange() (string, string) {
	t := today()
	return t.AddDate(0, 0, -30).Format(dateLayout), t.Format(dateLayout)
}

func parseRange(from, to string) (time.Time, time.Time, error) {
	defFrom, defTo := DefaultRange()
	if from == "" {
		from = defFrom
	}
	if to == "" {
		to = defTo
	}
	f, err := parseDate(from)
	if err != nil {
		return f, f, userErr("Enter a valid start date.")
	}
	t, err := parseDate(to)
	if err != nil {
		return f, t, userErr("Enter a valid end date.")
	}
	if t.Before(f) {
		return f, t, userErr("The end date can't be before the start date.")
	}
	if t.Sub(f) > 366*24*time.Hour {
		return f, t, userErr("Choose a range of at most one year.")
	}
	return f, t, nil
}

// Course builds the attendance report of one course. Teachers may only see their own courses.
func (s *ReportService) Course(userID int, role string, courseID int, from, to string) (*models.AttendanceReport, error) {
	if courseID <= 0 {
		return nil, userErr("Choose a course.")
	}
	f, t, err := parseRange(from, to)
	if err != nil {
		return nil, err
	}
	if role == "teacher" {
		ok, err := s.teacherRepo.CanTeach(userID, courseID, today())
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, userErr("You are not assigned to that course.")
		}
	} else if role != "admin" {
		return nil, ErrNotFound
	}

	title, days, rows, err := s.repo.CourseReport(courseID, f, t)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, userErr("Course not found.")
	}
	if err != nil {
		return nil, err
	}
	return &models.AttendanceReport{Title: title, From: f.Format(dateLayout), To: t.Format(dateLayout), ClassDays: days, Rows: rows}, nil
}

// Student builds one student's attendance per course (admin only; the route enforces it).
func (s *ReportService) Student(studentID int, from, to string) (*models.AttendanceReport, error) {
	if studentID <= 0 {
		return nil, userErr("Choose a student.")
	}
	f, t, err := parseRange(from, to)
	if err != nil {
		return nil, err
	}
	name, rows, err := s.repo.StudentReport(studentID, f, t)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, userErr("Student not found.")
	}
	if err != nil {
		return nil, err
	}
	return &models.AttendanceReport{Title: name, From: f.Format(dateLayout), To: t.Format(dateLayout), Rows: rows}, nil
}

// LowAttendance lists the students below the attendance limit: everyone for an admin, only own courses for a teacher.
func (s *ReportService) LowAttendance(userID int, role string) ([]models.AttendanceReportRow, error) {
	switch role {
	case "admin":
		return s.repo.LowAttendance(0)
	case "teacher":
		return s.repo.LowAttendance(userID)
	}
	return nil, ErrNotFound
}
