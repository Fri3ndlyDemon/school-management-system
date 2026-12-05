package service

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const MaxUploadBytes = 10 << 20 // 10 MB

var allowedExt = map[string]bool{
	".pdf": true, ".doc": true, ".docx": true, ".ppt": true, ".pptx": true,
	".xls": true, ".xlsx": true, ".txt": true, ".png": true, ".jpg": true,
	".jpeg": true, ".zip": true,
}

// FileStore keeps uploaded files in one folder under random names.
type FileStore struct {
	dir string
}

func NewFileStore(dir string) *FileStore { return &FileStore{dir: dir} }

// checkUpload validates the extension and size of an uploaded file and returns the extension.
func checkUpload(header *multipart.FileHeader) (string, error) {
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !allowedExt[ext] {
		return "", userErr("That file type is not allowed. Use pdf, doc, docx, ppt, pptx, xls, xlsx, txt, png, jpg or zip.")
	}
	if header.Size > MaxUploadBytes {
		return "", userErr("The file is too large (max 10 MB).")
	}
	return ext, nil
}

func cleanOriginalName(name string) string {
	name = filepath.Base(name)
	if utf8.RuneCountInString(name) > 150 {
		name = string([]rune(name)[:150])
	}
	return name
}

func (f *FileStore) Save(file multipart.File, ext string) (string, int64, error) {
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return "", 0, err
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", 0, err
	}
	stored := hex.EncodeToString(b) + ext

	dst, err := os.OpenFile(filepath.Join(f.dir, stored), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", 0, err
	}
	n, err := io.Copy(dst, io.LimitReader(file, MaxUploadBytes+1))
	dst.Close()
	if err != nil || n > MaxUploadBytes {
		os.Remove(filepath.Join(f.dir, stored))
		if err == nil {
			err = userErr("The file is too large (max 10 MB).")
		}
		return "", 0, err
	}
	return stored, n, nil
}

func (f *FileStore) Path(stored string) string { return filepath.Join(f.dir, filepath.Base(stored)) }

func (f *FileStore) Remove(stored string) {
	if stored != "" {
		os.Remove(f.Path(stored))
	}
}
