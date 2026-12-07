package models

// lightweight rows used for lists and dropdowns; dates and times are already formatted as text

type UserLite struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	Active bool   `json:"active"`
}

type CourseRow struct {
	ID          int
	Title       string
	Code        string
	TeacherID   int
	TeacherName string
	Students    int
}

type EnrollmentRow struct {
	ID           int
	StudentName  string
	StudentEmail string
	CourseCode   string
	CourseTitle  string
}

type ScheduleRow struct {
	ID          int
	CourseCode  string
	CourseTitle string
	TeacherName string
	DayOfWeek   string
	StartTime   string
	EndTime     string
	Room        string
}

type ProxyDuty struct {
	Date            string
	CourseCode      string
	CourseTitle     string
	StartTime       string
	EndTime         string
	Room            string
	OriginalTeacher string
	ProxyName       string
}

type LeaveRow struct {
	ID          int
	TeacherName string
	StartDate   string
	EndDate     string
	Reason      string
}

type AssignmentRow struct {
	ID          int
	CourseCode  string
	CourseTitle string
	TeacherName string
	Title       string
	Description string
	DueDate     string
	Overdue     bool
	MaxMarks    float64

	// teacher view
	Submitted int
	Enrolled  int

	// student view
	MySubID       int
	MyStatus      string // "", "submitted" or "graded"
	MyAnswer      string
	MyFile        string
	MySubmittedAt string
	MyLate        bool
	MyMarks       string
	MyFeedback    string
}

// SubmissionsPage is the teacher's review page for one assignment.
type SubmissionsPage struct {
	Name       string
	Role       string
	OK         string
	Err        string
	Assignment SubAssignment
	Rows       []SubmissionRow
}

type SubAssignment struct {
	ID         int
	CourseCode string
	Title      string
	DueDate    string
	MaxMarks   float64
}

type SubmissionRow struct {
	SubID       int
	StudentID   int
	StudentName string
	Status      string // "" (not submitted), "submitted" or "graded"
	Answer      string
	FileName    string
	SubmittedAt string
	Late        bool
	Marks       string
	Feedback    string
}

// AttendanceReport is used for both the per-course and the per-student report.
type AttendanceReport struct {
	Title     string
	From      string
	To        string
	ClassDays int
	Rows      []AttendanceReportRow
}

type AttendanceReportRow struct {
	Name    string
	Present int
	Absent  int
	Total   int
	Pct     float64
}

type AttendanceRow struct {
	Date       string
	CourseCode string
	Status     string
}

type RosterEntry struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Attendance below LowAttendancePercent, once at least MinRecordsForWarning classes are recorded,
// counts as "low". Change the two numbers here to change the rule everywhere.
const (
	LowAttendancePercent = 75.0
	MinRecordsForWarning = 4
)

func IsLowAttendance(pct float64, total int) bool {
	return total >= MinRecordsForWarning && pct < LowAttendancePercent
}

func (r AttendanceReportRow) Low() bool { return IsLowAttendance(r.Pct, r.Total) }

// AttendanceDay summarises one day of saved attendance for a course.
type AttendanceDay struct {
	Date    string `json:"date"`
	Present int    `json:"present"`
	Absent  int    `json:"absent"`
}
