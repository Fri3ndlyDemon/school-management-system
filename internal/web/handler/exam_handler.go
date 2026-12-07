package handler

import (
	"errors"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"school-management-system/internal/middleware"
	"school-management-system/internal/models"
	"school-management-system/internal/service"
)

type ExamHandler struct {
	exams    *service.ExamService
	teachers *service.TeacherService
	students *service.StudentService
	render   *Renderer
}

func NewExamHandler(exams *service.ExamService, teachers *service.TeacherService,
	students *service.StudentService, render *Renderer) *ExamHandler {
	return &ExamHandler{exams: exams, teachers: teachers, students: students, render: render}
}

// render /teacher/exams
func (h *ExamHandler) TeacherExamsPage(w http.ResponseWriter, r *http.Request) {
	uid := middleware.UserID(r.Context())
	courses, err := h.teachers.Courses(uid)
	if err != nil {
		log.Printf("teacher exams courses failed: %v", err)
	}
	exams, err := h.exams.TeacherExams(uid)
	if err != nil {
		log.Printf("teacher exams list failed: %v", err)
	}
	h.render.Render(w, "teacher/exams.html", models.TeacherExamsPage{
		Name:    middleware.Name(r.Context()),
		Role:    middleware.Role(r.Context()),
		OK:      clip(r.URL.Query().Get("ok"), 400),
		Err:     clip(r.URL.Query().Get("err"), 400),
		Courses: courses,
		Exams:   exams,
	})
}

// handle POST /api/teacher/exams
func (h *ExamHandler) CreateExam(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	totalMarks, ok := formFloat(r, "total_marks")
	if !ok {
		http.Redirect(w, r, "/teacher/exams?err="+url.QueryEscape("Total marks must be a number."), http.StatusSeeOther)
		return
	}

	qCount := formInt(r, "question_count")
	var questions []models.ExamQuestion
	for i := 0; i < qCount; i++ {
		prefix := "q_" + strconv.Itoa(i) + "_"
		kind := r.FormValue(prefix + "kind")
		prompt := r.FormValue(prefix + "prompt")
		if strings.TrimSpace(prompt) == "" && kind == "" {
			continue
		}
		qMarks, _ := formFloat(r, prefix+"marks")
		q := models.ExamQuestion{
			Kind:   kind,
			Prompt: prompt,
			Marks:  qMarks,
		}
		if kind == "mcq" {
			correctIdx, err := strconv.Atoi(r.FormValue(prefix + "correct"))
			if err != nil {
				correctIdx = -1
			}
			optVals := r.Form[prefix+"option"]
			for idx, raw := range optVals {
				q.Options = append(q.Options, models.ExamMCQOption{
					Text:      raw,
					IsCorrect: idx == correctIdx,
				})
			}
		}
		questions = append(questions, q)
	}

	err := h.exams.CreateExam(
		middleware.UserID(r.Context()),
		formInt(r, "course_id"),
		r.FormValue("title"),
		totalMarks,
		r.FormValue("starts_at"),
		r.FormValue("ends_at"),
		questions,
	)
	q := url.Values{}
	if err != nil {
		q.Set("err", flashMessage(r, err))
	} else {
		q.Set("ok", "Online exam created and students notified.")
	}
	http.Redirect(w, r, "/teacher/exams?"+q.Encode(), http.StatusSeeOther)
}

// render /teacher/exams/{id}/submissions
func (h *ExamHandler) ReviewExamSubmissions(w http.ResponseWriter, r *http.Request) {
	examID, _ := strconv.Atoi(r.PathValue("id"))
	page, err := h.exams.ReviewSubmissions(middleware.UserID(r.Context()), examID)
	if err != nil {
		if !errors.Is(err, service.ErrNotFound) {
			log.Printf("exam review failed: %v", err)
		}
		http.NotFound(w, r)
		return
	}
	page.Name = middleware.Name(r.Context())
	page.Role = middleware.Role(r.Context())
	page.OK = clip(r.URL.Query().Get("ok"), 400)
	page.Err = clip(r.URL.Query().Get("err"), 400)
	h.render.Render(w, "teacher/exam_submissions.html", page)
}

// handle POST /api/teacher/exams/grade
func (h *ExamHandler) GradeExamSubmission(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	attemptID := formInt(r, "attempt_id")
	marksByQ := map[int]float64{}
	for key, vals := range r.PostForm {
		if !strings.HasPrefix(key, "marks_") || len(vals) == 0 {
			continue
		}
		qID, err := strconv.Atoi(strings.TrimPrefix(key, "marks_"))
		if err != nil {
			continue
		}
		pts, err := strconv.ParseFloat(strings.TrimSpace(vals[0]), 64)
		if err != nil {
			http.Redirect(w, r, "/teacher/exams?err="+url.QueryEscape("Marks must be a valid number."), http.StatusSeeOther)
			return
		}
		marksByQ[qID] = pts
	}

	examID, err := h.exams.GradeSubmission(middleware.UserID(r.Context()), attemptID, marksByQ, r.FormValue("feedback"))
	if examID == 0 {
		http.Redirect(w, r, "/teacher/exams?err="+url.QueryEscape(flashMessage(r, err)), http.StatusSeeOther)
		return
	}
	q := url.Values{}
	if err != nil {
		q.Set("err", flashMessage(r, err))
	} else {
		q.Set("ok", "Exam marks saved and result notification sent to the student.")
	}
	http.Redirect(w, r, "/teacher/exams/"+strconv.Itoa(examID)+"/submissions?"+q.Encode(), http.StatusSeeOther)
}

// render /exams with course filter and join buttons
func (h *ExamHandler) StudentExamsPage(w http.ResponseWriter, r *http.Request) {
	uid := middleware.UserID(r.Context())
	selectedCourse := formInt(r, "course_id")

	dash, err := h.students.Dashboard(uid)
	var courses []models.CourseRow
	if err == nil && dash != nil {
		courses = dash.Courses
	}
	exams, err := h.exams.StudentExams(uid, selectedCourse)
	if err != nil {
		log.Printf("student exams list failed: %v", err)
	}
	h.render.Render(w, "student/exams.html", models.StudentExamsPage{
		Name:           middleware.Name(r.Context()),
		Role:           middleware.Role(r.Context()),
		OK:             clip(r.URL.Query().Get("ok"), 400),
		Err:            clip(r.URL.Query().Get("err"), 400),
		Courses:        courses,
		SelectedCourse: selectedCourse,
		Exams:          exams,
	})
}

// render /exams/{id}/take with shuffled questions/options and a countdown timer
func (h *ExamHandler) TakeExamPage(w http.ResponseWriter, r *http.Request) {
	examID, _ := strconv.Atoi(r.PathValue("id"))
	page, err := h.exams.StartOrLoadAttempt(middleware.UserID(r.Context()), examID)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "/exams?err="+url.QueryEscape(flashMessage(r, err)), http.StatusSeeOther)
		return
	}
	page.Name = middleware.Name(r.Context())
	page.Role = middleware.Role(r.Context())
	page.OK = clip(r.URL.Query().Get("ok"), 400)
	page.Err = clip(r.URL.Query().Get("err"), 400)
	h.render.Render(w, "student/exam_take.html", page)
}

// handle POST /api/student/exams/{id}/submit
func (h *ExamHandler) SubmitExam(w http.ResponseWriter, r *http.Request) {
	examID, _ := strconv.Atoi(r.PathValue("id"))
	r.Body = http.MaxBytesReader(w, r.Body, service.MaxUploadBytes*4)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		http.Redirect(w, r, "/exams?err="+url.QueryEscape("Could not read your exam submission."), http.StatusSeeOther)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	selectedOptions := map[int]int{}
	textAnswers := map[int]string{}
	for key, vals := range r.MultipartForm.Value {
		if len(vals) == 0 {
			continue
		}
		if strings.HasPrefix(key, "mcq_") {
			if qID, err := strconv.Atoi(strings.TrimPrefix(key, "mcq_")); err == nil {
				if optID, err := strconv.Atoi(vals[0]); err == nil {
					selectedOptions[qID] = optID
				}
			}
		} else if strings.HasPrefix(key, "desc_") {
			if qID, err := strconv.Atoi(strings.TrimPrefix(key, "desc_")); err == nil {
				textAnswers[qID] = vals[0]
			}
		}
	}

	uploads := map[int]service.UploadedWork{}
	defer func() {
		for _, u := range uploads {
			if u.File != nil {
				u.File.Close()
			}
		}
	}()
	for key := range r.MultipartForm.File {
		if !strings.HasPrefix(key, "work_") {
			continue
		}
		qID, err := strconv.Atoi(strings.TrimPrefix(key, "work_"))
		if err != nil {
			continue
		}
		f, hdr, err := r.FormFile(key)
		if err == nil && f != nil {
			uploads[qID] = service.UploadedWork{File: f, Header: hdr}
		}
	}

	autoSub := r.FormValue("auto_submit") == "1"
	err := h.exams.SubmitAttempt(middleware.UserID(r.Context()), examID, selectedOptions, textAnswers, uploads, autoSub)
	q := url.Values{}
	if err != nil {
		q.Set("err", flashMessage(r, err))
	} else if autoSub {
		q.Set("ok", "Time ended and your exam was automatically submitted.")
	} else {
		q.Set("ok", "Your exam has been submitted.")
	}
	http.Redirect(w, r, "/exams?"+q.Encode(), http.StatusSeeOther)
}

// serve uploaded descriptive work images to authorized users
func (h *ExamHandler) DownloadWorkImage(w http.ResponseWriter, r *http.Request) {
	attemptID, _ := strconv.Atoi(r.PathValue("attemptID"))
	questionID, _ := strconv.Atoi(r.PathValue("questionID"))
	f, err := h.exams.OpenWorkImage(middleware.UserID(r.Context()), middleware.Role(r.Context()), attemptID, questionID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": f.Name}))
	http.ServeFile(w, r, f.Path)
}
