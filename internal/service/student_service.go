package service

import (
	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

type StudentService struct {
	repo *repository.StudentRepository
}

func NewStudentService(repo *repository.StudentRepository) *StudentService {
	return &StudentService{repo: repo}
}

type StudentDashboard struct {
	Courses       []models.CourseRow
	Schedules     []models.ScheduleRow
	Substitutions []models.ProxyDuty
	Attendance    []models.AttendanceRow
	ByCourse      []models.AttendanceReportRow
	Present       int
	Total         int
	AttendancePct float64
	Results       []models.ExamResult
	ResultGPAs    []float64
	AverageGPA    float64
	Assignments   []models.AssignmentRow
}

// Dashboard gathers everything the student tabs show. The first failing query aborts and is returned.
func (s *StudentService) Dashboard(studentID int) (*StudentDashboard, error) {
	d := &StudentDashboard{}
	var err error

	if d.Courses, err = s.repo.Courses(studentID); err != nil {
		return nil, err
	}
	if d.Schedules, err = s.repo.Schedules(studentID); err != nil {
		return nil, err
	}
	if d.Substitutions, err = s.repo.Substitutions(studentID); err != nil {
		return nil, err
	}
	if d.Attendance, err = s.repo.AttendanceRecords(studentID); err != nil {
		return nil, err
	}
	if d.ByCourse, err = s.repo.AttendanceByCourse(studentID); err != nil {
		return nil, err
	}
	if d.Present, d.Total, err = s.repo.AttendanceSummary(studentID); err != nil {
		return nil, err
	}
	if d.Total > 0 {
		d.AttendancePct = float64(d.Present) / float64(d.Total) * 100
	}
	if d.Results, err = s.repo.ExamResults(studentID); err != nil {
		return nil, err
	}
	if len(d.Results) > 0 {
		grades := make([]string, len(d.Results))
		for i := range d.Results {
			d.Results[i].GPA = gradePoint(d.Results[i].Grade)
			grades[i] = d.Results[i].Grade
		}
		d.AverageGPA = averageGPA(grades)
	}
	if d.Assignments, err = s.repo.Assignments(studentID); err != nil {
		return nil, err
	}
	return d, nil
}
