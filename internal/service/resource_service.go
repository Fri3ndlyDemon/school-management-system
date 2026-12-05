package service

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"net/url"
	"strings"
	"unicode/utf8"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

// ErrResourceNotFound is kept as an alias so existing checks keep working.
var ErrResourceNotFound = ErrNotFound

type ResourceService struct {
	repo        *repository.ResourceRepository
	teacherRepo *repository.TeacherRepository
	notifier    *NotificationService
	files       *FileStore
}

func NewResourceService(repo *repository.ResourceRepository, teacherRepo *repository.TeacherRepository,
	notifier *NotificationService, files *FileStore) *ResourceService {
	return &ResourceService{repo: repo, teacherRepo: teacherRepo, notifier: notifier, files: files}
}

func (s *ResourceService) ByUploader(id int) ([]models.ResourceRow, error) {
	return s.repo.ByUploader(id)
}
func (s *ResourceService) ForStudent(id int) ([]models.ResourceRow, error) {
	return s.repo.ForStudent(id)
}
func (s *ResourceService) All() ([]models.ResourceRow, error) { return s.repo.All() }

// Add shares a file or a link with the students of a course the teacher teaches.
func (s *ResourceService) Add(teacherID, courseID int, title, description, kind, link string,
	file multipart.File, header *multipart.FileHeader) error {

	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	if title == "" {
		return userErr("Give the resource a title.")
	}
	if utf8.RuneCountInString(title) > 200 {
		return userErr("The title is too long (max 200 characters).")
	}
	if courseID <= 0 {
		return userErr("Choose a course.")
	}
	ok, err := s.teacherRepo.CanTeach(teacherID, courseID, today())
	if err != nil {
		return err
	}
	if !ok {
		return userErr("You are not assigned to that course.")
	}

	var stored, original, linkURL string
	var size int64

	switch kind {
	case "link":
		u, perr := url.Parse(strings.TrimSpace(link))
		if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return userErr("Enter a full web address starting with http:// or https://")
		}
		linkURL = u.String()

	case "file":
		if file == nil || header == nil {
			return userErr("Choose a file to upload.")
		}
		ext, cerr := checkUpload(header)
		if cerr != nil {
			return cerr
		}
		stored, size, err = s.files.Save(file, ext)
		if err != nil {
			return err
		}
		original = cleanOriginalName(header.Filename)

	default:
		return userErr("Choose whether you are sharing a file or a link.")
	}

	if _, err := s.repo.Create(courseID, teacherID, title, description, kind, linkURL, stored, original, size); err != nil {
		s.files.Remove(stored)
		return err
	}

	code, _ := s.teacherRepo.CourseCode(courseID)
	if roster, err := s.teacherRepo.Roster(courseID, today()); err == nil {
		ids := make([]int, 0, len(roster))
		for _, st := range roster {
			ids = append(ids, st.ID)
		}
		if err := s.notifier.NotifyMany(ids, fmt.Sprintf("New resource in %s: %s", code, title)); err != nil {
			log.Printf("resource notification failed: %v", err)
		}
	}
	return nil
}

type OpenedFile struct {
	Path string
	Name string
}

// Open checks that the user may see the resource and returns where the file is stored.
// Missing resources and resources the user may not see both return ErrResourceNotFound.
func (s *ResourceService) Open(userID int, role string, id int) (*OpenedFile, error) {
	meta, err := s.repo.Get(id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrResourceNotFound
	}
	if err != nil {
		return nil, err
	}
	if meta.Kind != "file" || meta.StoredName == "" {
		return nil, ErrResourceNotFound
	}

	allowed := false
	switch role {
	case "admin":
		allowed = true
	case "teacher":
		allowed = meta.UploaderID == userID
		if !allowed {
			allowed, err = s.teacherRepo.CanTeach(userID, meta.CourseID, today())
		}
	case "student":
		allowed, err = s.repo.IsEnrolled(userID, meta.CourseID)
	}
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrResourceNotFound
	}

	name := meta.OriginalName
	if name == "" {
		name = meta.StoredName
	}
	return &OpenedFile{Path: s.files.Path(meta.StoredName), Name: name}, nil
}

// Delete removes a resource the teacher uploaded, together with its file.
func (s *ResourceService) Delete(teacherID, id int) error {
	if id <= 0 {
		return userErr("Choose a resource to delete.")
	}
	stored, err := s.repo.Delete(id, teacherID)
	if errors.Is(err, sql.ErrNoRows) {
		return userErr("Resource not found, or it was shared by someone else.")
	}
	if err != nil {
		return err
	}
	s.files.Remove(stored)
	return nil
}

// AdminDelete lets an admin remove any resource.
func (s *ResourceService) AdminDelete(id int) error {
	if id <= 0 {
		return userErr("Choose a resource to delete.")
	}
	stored, err := s.repo.DeleteAny(id)
	if errors.Is(err, sql.ErrNoRows) {
		return userErr("Resource not found.")
	}
	if err != nil {
		return err
	}
	s.files.Remove(stored)
	return nil
}
