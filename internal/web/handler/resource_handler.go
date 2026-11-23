package handler

import (
	"errors"
	"log"
	"mime"
	"net/http"
	"strconv"

	"school-management-system/internal/middleware"
	"school-management-system/internal/service"
)

type ResourceHandler struct {
	resources *service.ResourceService
}

func NewResourceHandler(resources *service.ResourceService) *ResourceHandler {
	return &ResourceHandler{resources: resources}
}

// Add accepts the multipart form from the teacher's Resources tab.
func (h *ResourceHandler) Add(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, service.MaxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			redirectTab(w, r, "resources", "", &service.UserError{Msg: "The upload is too large (max 10 MB)."})
			return
		}
		redirectTab(w, r, "resources", "", &service.UserError{Msg: "Could not read the upload. Please try again."})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil && !errors.Is(err, http.ErrMissingFile) {
		redirectTab(w, r, "resources", "", &service.UserError{Msg: "Could not read the uploaded file."})
		return
	}
	if file != nil {
		defer file.Close()
	}

	err = h.resources.Add(
		middleware.UserID(r.Context()), formInt(r, "course_id"),
		r.FormValue("title"), r.FormValue("description"), r.FormValue("kind"), r.FormValue("link_url"),
		file, header)
	redirectTab(w, r, "resources", "Resource shared and students notified.", err)
}

func (h *ResourceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	err := h.resources.Delete(middleware.UserID(r.Context()), formInt(r, "resource_id"))
	redirectTab(w, r, "resources", "Resource deleted.", err)
}

// Download serves a stored file to the people allowed to see it.
func (h *ResourceHandler) Download(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.PathValue("id"))

	f, err := h.resources.Open(middleware.UserID(r.Context()), middleware.Role(r.Context()), id)
	if err != nil {
		if !errors.Is(err, service.ErrResourceNotFound) {
			log.Printf("resource download failed: %v", err)
		}
		http.NotFound(w, r)
		return
	}

	// always download, never render in the browser, and never guess the type
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	http.ServeFile(w, r, f.Path)
}
