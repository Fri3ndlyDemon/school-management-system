package models

import "time"

type ExamMCQOption struct {
	ID        int
	Text      string
	IsCorrect bool
}

type ExamQuestion struct {
	ID      int
	Kind    string // mcq or descriptive
	Prompt  string
	Marks   float64
	Options []ExamMCQOption
}

type OnlineExam struct {
	ID                  int
	CourseID            int
	CourseCode          string
	CourseTitle         string
	TeacherID           int
	TeacherName         string
	Title               string
	TotalMarks          float64
	StartsAt            time.Time
	EndsAt              time.Time
	StartsAtDisplay     string
	EndsAtDisplay       string
	QuestionCount       int
	DescriptiveCnt      int
	SubmissionCount     int
	State               string // upcoming, live, ended
	AttemptStatus       string // in_progress, submitted, graded
	AttemptScore        *float64
	AttemptScoreDisplay string
}

type ExamAttempt struct {
	ID            int
	ExamID        int
	StudentID     int
	QuestionOrder []int
	OptionOrders  map[int][]int
	StartedAt     time.Time
	SubmittedAt   *time.Time
	AutoSubmitted bool
	Status        string
	Score         *float64
	Feedback      string
}

type ExamAnswerReview struct {
	QuestionID       int
	Position         int
	Kind             string
	Prompt           string
	MaxMarks         float64
	SelectedOptionID int
	SelectedText     string
	CorrectText      string
	IsCorrect        bool
	TextAnswer       string
	WorkStoredName   string
	WorkOriginalName string
	AwardedMarks     *float64
}

type ExamSubmissionRow struct {
	AttemptID     int
	StudentID     int
	StudentName   string
	StudentEmail  string
	Status        string
	AutoSubmitted bool
	SubmittedAt   string
	Score         *float64
	ScoreDisplay  string
	Feedback      string
	Answers       []ExamAnswerReview
}

type TeacherExamsPage struct {
	Name    string
	Role    string
	OK      string
	Err     string
	Courses []CourseRow
	Exams   []OnlineExam
}

type TeacherExamSubmissionsPage struct {
	Name string
	Role string
	OK   string
	Err  string
	Exam OnlineExam
	Rows []ExamSubmissionRow
}

type StudentExamsPage struct {
	Name           string
	Role           string
	OK             string
	Err            string
	Courses        []CourseRow
	SelectedCourse int
	Exams          []OnlineExam
}

type StudentTakeExamPage struct {
	Name      string
	Role      string
	OK        string
	Err       string
	Exam      OnlineExam
	Attempt   ExamAttempt
	Questions []ExamQuestion
	EndsAtMs  int64
}
