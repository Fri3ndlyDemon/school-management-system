package service

import (
	"database/sql"
	"errors"
	"strings"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

type AdminService struct {
	repo     *repository.AdminRepository
	userRepo *repository.UserRepository
}

func NewAdminService(repo *repository.AdminRepository, userRepo *repository.UserRepository) *AdminService {
	return &AdminService{repo: repo, userRepo: userRepo}
}

func (s *AdminService) CreateCourse(title, code, description string, teacherID int) error {
	title = strings.TrimSpace(title)
	code = strings.ToUpper(strings.TrimSpace(code))
	description = strings.TrimSpace(description)

	if title == "" || code == "" {
		return userErr("Course title and code are required.")
	}
	if teacherID > 0 {
		n, err := s.userRepo.CountTeachers([]int32{int32(teacherID)})
		if err != nil {
			return err
		}
		if n != 1 {
			return userErr("The selected teacher does not exist.")
		}
	}
	if err := s.repo.CreateCourse(title, code, description, teacherID); err != nil {
		if isUniqueViolation(err) {
			return userErr("A course with code %s already exists.", code)
		}
		return err
	}
	return nil
}

func (s *AdminService) Enroll(studentID, courseID int) error {
	if studentID <= 0 || courseID <= 0 {
		return userErr("Choose a student and a course.")
	}
	ok, err := s.repo.Enroll(studentID, courseID)
	if err != nil {
		return err
	}
	if !ok {
		return userErr("That student is already enrolled in this course (or the student or course was not found).")
	}
	return nil
}

func (s *AdminService) Unenroll(enrollmentID int) error {
	if enrollmentID <= 0 {
		return userErr("Choose an enrollment to remove.")
	}
	return s.repo.Unenroll(enrollmentID)
}

func (s *AdminService) Courses() ([]models.CourseRow, error)         { return s.repo.ListCourses() }
func (s *AdminService) Enrollments() ([]models.EnrollmentRow, error) { return s.repo.ListEnrollments() }
func (s *AdminService) Schedules() ([]models.ScheduleRow, error)     { return s.repo.ListSchedules() }
func (s *AdminService) Leaves() ([]models.LeaveRow, error)           { return s.repo.ListLeaves() }
func (s *AdminService) ProxyDuties() ([]models.ProxyDuty, error)     { return s.repo.UpcomingProxyDuties() }

func (s *AdminService) UpdateCourse(id int, title, code, description string, teacherID int) error {
	title = strings.TrimSpace(title)
	code = strings.ToUpper(strings.TrimSpace(code))
	description = strings.TrimSpace(description)
	if id <= 0 || title == "" || code == "" {
		return userErr("Course title and code are required.")
	}
	if teacherID > 0 {
		n, err := s.userRepo.CountTeachers([]int32{int32(teacherID)})
		if err != nil {
			return err
		}
		if n != 1 {
			return userErr("The selected teacher does not exist or is deactivated.")
		}
	}
	if err := s.repo.UpdateCourse(id, title, code, description, teacherID); err != nil {
		if isUniqueViolation(err) {
			return userErr("A course with code %s already exists.", code)
		}
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("Course not found.")
		}
		return err
	}
	return nil
}

// DeleteCourse only removes courses with no history; otherwise it explains why not.
func (s *AdminService) DeleteCourse(id int) error {
	if id <= 0 {
		return userErr("Choose a course.")
	}
	has, err := s.repo.CourseHasRecords(id)
	if err != nil {
		return err
	}
	if has {
		return userErr("This course already has attendance, results, assignments or resources, so it can't be deleted. Remove its enrollments and schedule slots instead.")
	}
	if err := s.repo.DeleteCourse(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("Course not found.")
		}
		return err
	}
	return nil
}

func (s *AdminService) DeleteSchedule(id int) error {
	if id <= 0 {
		return userErr("Choose a schedule slot.")
	}
	if err := s.repo.DeleteSchedule(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("That schedule slot no longer exists.")
		}
		return err
	}
	return nil
}

func (s *AdminService) DeleteLeave(id int) error {
	if id <= 0 {
		return userErr("Choose a leave.")
	}
	if err := s.repo.DeleteLeave(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return userErr("That leave no longer exists.")
		}
		return err
	}
	return nil
}
