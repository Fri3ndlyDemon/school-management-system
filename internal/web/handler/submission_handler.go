package handler

import (
	"errors"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strconv"

	"school-management-system/internal/middleware"
	"school-management-system/internal/service"
)

type SubmissionHandler struct {
	subs   *service.SubmissionService
	render *Renderer
}

func NewSubmissionHandler(subs *service.SubmissionService, render *Renderer) *SubmissionHandler {
	return &SubmissionHandler{subs: subs, render: render}
}

// Submit is the student's "turn in" form (text answer and/or one file).
func (h *SubmissionHandler) Submit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, service.MaxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooBig *http.MaxBytesError
		msg := "Could not read your submission. Please try again."
		if errors.As(err, &tooBig) {
			msg = "The upload is too large (max 10 MB)."
		}
		redirectTab(w, r, "assignments", "", &service.UserError{Msg: msg})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil && !errors.Is(err, http.ErrMissingFile) {
		redirectTab(w, r, "assignments", "", &service.UserError{Msg: "Could not read the uploaded file."})
		return
	}
	if file != nil {
		defer file.Close()
	}

	err = h.subs.Submit(middleware.UserID(r.Context()), formInt(r, "assignment_id"), r.FormValue("answer"), file, header)
	redirectTab(w, r, "assignments", "Your work was submitted.", err)
}

// Review shows every student's submission for one assignment, with grading forms.
func (h *SubmissionHandler) Review(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	page, err := h.subs.Review(middleware.UserID(r.Context()), id)
	if err != nil {
		if !errors.Is(err, service.ErrNotFound) {
			log.Printf("review page failed: %v", err)
		}
		http.NotFound(w, r)
		return
	}
	page.Name = middleware.Name(r.Context())
	page.Role = middleware.Role(r.Context())
	page.OK = clip(r.URL.Query().Get("ok"), 300)
	page.Err = clip(r.URL.Query().Get("err"), 300)
	h.render.Render(w, "teacher/submissions.html", page)
}

func (h *SubmissionHandler) Grade(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	marks, ok := formFloat(r, "marks")
	if !ok {
		redirectTab(w, r, "assignments", "", &service.UserError{Msg: "Marks must be a number."})
		return
	}
	assignmentID, err := h.subs.Grade(middleware.UserID(r.Context()), formInt(r, "submission_id"), marks, r.FormValue("feedback"))
	if assignmentID == 0 {
		redirectTab(w, r, "assignments", "", err)
		return
	}
	q := url.Values{}
	if err != nil {
		q.Set("err", flashMessage(r, err))
	} else {
		q.Set("ok", "Grade saved and the student was notified.")
	}
	http.Redirect(w, r, "/teacher/assignments/"+strconv.Itoa(assignmentID)+"/submissions?"+q.Encode(), http.StatusSeeOther)
}

func (h *SubmissionHandler) DeleteAssignment(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.subs.DeleteAssignment(middleware.UserID(r.Context()), formInt(r, "assignment_id"))
	redirectTab(w, r, "assignments", "Assignment deleted.", err)
}

// Download serves a submitted file to its owner, the responsible teacher, or an admin.
func (h *SubmissionHandler) Download(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	f, err := h.subs.Open(middleware.UserID(r.Context()), middleware.Role(r.Context()), id)
	if err != nil {
		if !errors.Is(err, service.ErrNotFound) {
			log.Printf("submission download failed: %v", err)
		}
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	http.ServeFile(w, r, f.Path)
}
