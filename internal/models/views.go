package models

// lightweight rows used for lists and dropdowns; dates and times are already formatted as text

type UserLite struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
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
