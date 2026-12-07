package service

import (
	"fmt"
	"log"
	"strings"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

type TeacherService struct {
	repo     *repository.TeacherRepository
	chat     *ChatService
	notifier *NotificationService
}

func NewTeacherService(repo *repository.TeacherRepository, chat *ChatService, notifier *NotificationService) *TeacherService {
	return &TeacherService{repo: repo, chat: chat, notifier: notifier}
}

func (s *TeacherService) Courses(teacherID int) ([]models.CourseRow, error) {
	return s.repo.Courses(teacherID)
}
func (s *TeacherService) Schedule(teacherID int) ([]models.ScheduleRow, error) {
	return s.repo.MySchedule(teacherID)
}
func (s *TeacherService) ProxyDuties(teacherID int) ([]models.ProxyDuty, error) {
	return s.repo.MyProxyDuties(teacherID)
}
func (s *TeacherService) Assignments(teacherID int) ([]models.AssignmentRow, error) {
	return s.repo.ListAssignments(teacherID)
}

func (s *TeacherService) requireCourseAccess(teacherID, courseID int, dateStr string) error {
	if courseID <= 0 {
		return userErr("Choose a course.")
	}
	date := today()
	if dateStr != "" {
		d, err := parseDate(dateStr)
		if err != nil {
			return userErr("Enter a valid date.")
		}
		date = d
	}
	ok, err := s.repo.CanTeach(teacherID, courseID, date)
	if err != nil {
		return err
	}
	if !ok {
		return userErr("You are not assigned to that course.")
	}
	return nil
}

// Roster returns the enrolled students of a course with any attendance already saved for the date.
func (s *TeacherService) Roster(teacherID, courseID int, dateStr string) ([]models.RosterEntry, error) {
	if err := s.requireCourseAccess(teacherID, courseID, dateStr); err != nil {
		return nil, err
	}
	date := today()
	if dateStr != "" {
		date, _ = parseDate(dateStr)
	}
	return s.repo.Roster(courseID, date)
}

func (s *TeacherService) CreateAssignment(teacherID, courseID int, title, description, dueDate string, maxMarks float64) error {
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	if title == "" {
		return userErr("Assignment title is required.")
	}
	due, err := parseDate(dueDate)
	if err != nil {
		return userErr("Enter a valid due date.")
	}
	if due.Before(today()) {
		return userErr("The due date can't be in the past.")
	}
	if maxMarks <= 0 || maxMarks > 1000 {
		return userErr("Maximum marks must be between 1 and 1000.")
	}
	if err := s.requireCourseAccess(teacherID, courseID, ""); err != nil {
		return err
	}

	a := &models.Assignment{CourseID: courseID, TeacherID: teacherID, Title: title, Description: description}
	if err := s.repo.CreateAssignment(a, due, maxMarks); err != nil {
		return err
	}

	code, _ := s.repo.CourseCode(courseID)
	msg := fmt.Sprintf("New assignment in %s: %s (due %s)", code, title, dueDate)
	if description != "" {
		msg += "\n" + description
	}
	// the broadcast is a bonus; the assignment itself is already saved, so only log failures here
	if err := s.chat.Post("updates", teacherID, "teacher", msg); err != nil {
		log.Printf("assignment broadcast failed: %v", err)
	}
	roster, err := s.repo.Roster(courseID, today())
	if err == nil {
		ids := make([]int, 0, len(roster))
		for _, st := range roster {
			ids = append(ids, st.ID)
		}
		if err := s.notifier.NotifyMany(ids, fmt.Sprintf("New assignment in %s: %s (due %s)", code, title, dueDate)); err != nil {
			log.Printf("assignment notifications failed: %v", err)
		}
	}
	return nil
}

// MarkAttendance saves Present/Absent for several students of a course on one date.
func (s *TeacherService) MarkAttendance(teacherID, courseID int, dateStr string, statuses map[int]string) (int, error) {
	if dateStr == "" {
		return 0, userErr("Choose a date.")
	}
	date, err := parseDate(dateStr)
	if err != nil {
		return 0, userErr("Enter a valid date.")
	}
	if date.After(today()) {
		return 0, userErr("You can't mark attendance for a future date.")
	}
	if err := s.requireCourseAccess(teacherID, courseID, dateStr); err != nil {
		return 0, err
	}
	if len(statuses) == 0 {
		return 0, userErr("Load the class list and mark at least one student.")
	}
	for _, st := range statuses {
		if st != "Present" && st != "Absent" {
			return 0, userErr("Attendance must be Present or Absent.")
		}
	}
	saved, newlyAbsent, err := s.repo.SaveAttendance(courseID, date, statuses)
	if err != nil {
		return 0, err
	}
	if len(newlyAbsent) > 0 {
		s.notifyAbsences(courseID, dateStr, newlyAbsent)
	}
	return saved, nil
}

// notifyAbsences tells students they were marked absent, and warns them when their attendance
// in the course has dropped below the limit. The warning is sent at most once a week per course.
// A failure here is only logged: the attendance itself is already saved.
func (s *TeacherService) notifyAbsences(courseID int, dateStr string, studentIDs []int) {
	code, _ := s.repo.CourseCode(courseID)
	for _, id := range studentIDs {
		if err := s.notifier.Notify(id, fmt.Sprintf("You were marked absent in %s on %s.", code, dateStr)); err != nil {
			log.Printf("absence notification failed: %v", err)
		}

		present, total, err := s.repo.CourseAttendance(courseID, id)
		if err != nil || total == 0 {
			continue
		}
		pct := float64(present) / float64(total) * 100
		if !models.IsLowAttendance(pct, total) {
			continue
		}
		prefix := fmt.Sprintf("Low attendance in %s:", code)
		msg := fmt.Sprintf("%s you have attended %.0f%% of classes (%d of %d), below the %.0f%% limit. Please speak to your teacher.",
			prefix, pct, present, total, models.LowAttendancePercent)
		if err := s.notifier.NotifyOnceWithin(id, prefix, msg, 7); err != nil {
			log.Printf("low attendance warning failed: %v", err)
		}
	}
}

// AttendanceDates lists the days with saved attendance so a teacher can reopen and correct any of them.
func (s *TeacherService) AttendanceDates(teacherID, courseID int) ([]models.AttendanceDay, error) {
	if err := s.requireCourseAccess(teacherID, courseID, ""); err != nil {
		return nil, err
	}
	return s.repo.AttendanceDates(courseID, 60)
}

// letterGrade returns the letter grade for a percentage score.
func letterGrade(percent float64) string {
	switch {
	case percent >= 80:
		return "A+"
	case percent >= 75:
		return "A"
	case percent >= 70:
		return "A-"
	case percent >= 65:
		return "B+"
	case percent >= 60:
		return "B"
	case percent >= 55:
		return "B-"
	case percent >= 50:
		return "C+"
	case percent >= 45:
		return "C"
	case percent >= 40:
		return "D"
	}
	return "F"
}

// gradePoint converts a letter grade to a GPA point value.
func gradePoint(grade string) float64 {
	switch strings.TrimSpace(grade) {
	case "A+":
		return 4.00
	case "A":
		return 3.75
	case "A-":
		return 3.50
	case "B+":
		return 3.25
	case "B":
		return 3.00
	case "B-":
		return 2.75
	case "C+":
		return 2.50
	case "C":
		return 2.25
	case "D":
		return 2.00
	default:
		return 0.00
	}
}

// averageGPA returns the average GPA for a list of letter grades, or 4.00 if the list is empty.
func averageGPA(grades []string) float64 {
	if len(grades) == 0 {
		return 4.00
	}
	var total float64
	for _, g := range grades {
		total += gradePoint(g)
	}
	return total / float64(len(grades))
}

func (s *TeacherService) AddExamResult(teacherID, courseID, studentID int, title string, score, max float64) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return userErr("Exam title is required.")
	}
	if studentID <= 0 {
		return userErr("Choose a student.")
	}
	if max <= 0 || score < 0 || score > max {
		return userErr("Score must be between 0 and the maximum score.")
	}
	if err := s.requireCourseAccess(teacherID, courseID, ""); err != nil {
		return err
	}
	grade := letterGrade(score / max * 100)
	ok, err := s.repo.SaveExamResult(courseID, studentID, title, score, max, grade)
	if err != nil {
		return err
	}
	if !ok {
		return userErr("That student is not enrolled in this course.")
	}
	code, _ := s.repo.CourseCode(courseID)
	if err := s.notifier.Notify(studentID, fmt.Sprintf("New result in %s: %s - %.1f/%.1f (%s)", code, title, score, max, grade)); err != nil {
		log.Printf("result notification failed: %v", err)
	}
	return nil
}
