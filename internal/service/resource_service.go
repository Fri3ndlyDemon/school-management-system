package service

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

const MaxUploadBytes = 10 << 20 // 10 MB

var ErrResourceNotFound = errors.New("resource not found")

var allowedExt = map[string]bool{
	".pdf": true, ".doc": true, ".docx": true, ".ppt": true, ".pptx": true,
	".xls": true, ".xlsx": true, ".txt": true, ".png": true, ".jpg": true,
	".jpeg": true, ".zip": true,
}

type ResourceService struct {
	repo        *repository.ResourceRepository
	teacherRepo *repository.TeacherRepository
	notifier    *NotificationService
	uploadDir   string
}

func NewResourceService(repo *repository.ResourceRepository, teacherRepo *repository.TeacherRepository,
	notifier *NotificationService, uploadDir string) *ResourceService {
	return &ResourceService{repo: repo, teacherRepo: teacherRepo, notifier: notifier, uploadDir: uploadDir}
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
		ext := strings.ToLower(filepath.Ext(header.Filename))
		if !allowedExt[ext] {
			return userErr("That file type is not allowed. Use pdf, doc, docx, ppt, pptx, xls, xlsx, txt, png, jpg or zip.")
		}
		if header.Size > MaxUploadBytes {
			return userErr("The file is too large (max 10 MB).")
		}
		stored, size, err = s.saveFile(file, ext)
		if err != nil {
			return err
		}
		original = filepath.Base(header.Filename)
		if utf8.RuneCountInString(original) > 150 {
			original = string([]rune(original)[:150])
		}

	default:
		return userErr("Choose whether you are sharing a file or a link.")
	}

	if _, err := s.repo.Create(courseID, teacherID, title, description, kind, linkURL, stored, original, size); err != nil {
		if stored != "" {
			os.Remove(filepath.Join(s.uploadDir, stored))
		}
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

func (s *ResourceService) saveFile(file multipart.File, ext string) (string, int64, error) {
	if err := os.MkdirAll(s.uploadDir, 0o755); err != nil {
		return "", 0, err
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", 0, err
	}
	stored := hex.EncodeToString(b) + ext

	dst, err := os.OpenFile(filepath.Join(s.uploadDir, stored), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", 0, err
	}
	n, err := io.Copy(dst, io.LimitReader(file, MaxUploadBytes+1))
	dst.Close()
	if err != nil || n > MaxUploadBytes {
		os.Remove(filepath.Join(s.uploadDir, stored))
		if err == nil {
			err = userErr("The file is too large (max 10 MB).")
		}
		return "", 0, err
	}
	return stored, n, nil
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
	return &OpenedFile{Path: filepath.Join(s.uploadDir, filepath.Base(meta.StoredName)), Name: name}, nil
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
	if stored != "" {
		if rerr := os.Remove(filepath.Join(s.uploadDir, filepath.Base(stored))); rerr != nil && !os.IsNotExist(rerr) {
			log.Printf("could not remove file %s: %v", stored, rerr)
		}
	}
	return nil
}
