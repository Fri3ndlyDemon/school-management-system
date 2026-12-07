package handler

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Renderer parses all HTML templates and renders pages into a buffer first,
// so a template error never produces a half-written page.
type Renderer struct {
	dir string
	mu  sync.RWMutex
	t   *template.Template
}

func parseTemplates(dir string) (*template.Template, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".html") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Each file is registered under its path relative to dir (for example "student/channels.html"),
	// so two files with the same base name can never overwrite each other.
	t := template.New("")
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(dir, f)
		if err != nil {
			return nil, err
		}
		if _, err := t.New(filepath.ToSlash(rel)).Parse(string(body)); err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
	}
	return t, nil
}

func NewRenderer(dir string) (*Renderer, error) {
	t, err := parseTemplates(dir)
	if err != nil {
		return nil, err
	}
	return &Renderer{
		dir: dir,
		t:   t,
	}, nil
}

func (r *Renderer) Render(w http.ResponseWriter, name string, data any) {
	r.mu.Lock()
	tmpl, err := parseTemplates(r.dir)
	if err == nil {
		r.t = tmpl
	}
	t := r.t
	r.mu.Unlock()

	if err != nil {
		log.Printf("template reload failed: %v", err)
		http.Error(w, "Something went wrong while rendering this page.", http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		log.Printf("template %s failed: %v", name, err)
		http.Error(w, "Something went wrong while rendering this page.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	buf.WriteTo(w)
}
