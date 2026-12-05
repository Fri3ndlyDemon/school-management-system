package repository

import (
	"database/sql"
	"fmt"

	"school-management-system/internal/models"
)

type ResourceRepository struct {
	db *sql.DB
}

func NewResourceRepository(db *sql.DB) *ResourceRepository {
	return &ResourceRepository{db: db}
}

// ResourceMeta is what the service needs to decide who may open a resource.
type ResourceMeta struct {
	ID           int
	CourseID     int
	UploaderID   int
	Kind         string
	LinkURL      string
	StoredName   string
	OriginalName string
}

const resourceSelect = `
	SELECT r.id, c.code, c.title, u.name, r.title, COALESCE(r.description, ''), r.kind,
	       COALESCE(r.link_url, ''), COALESCE(r.original_name, ''), COALESCE(r.size_bytes, 0),
	       to_char(r.created_at, 'YYYY-MM-DD')
	FROM resources r
	JOIN courses c ON c.id = r.course_id
	JOIN users u ON u.id = r.uploader_id `

func humanSize(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

func scanResources(rows *sql.Rows) ([]models.ResourceRow, error) {
	defer rows.Close()
	var out []models.ResourceRow
	for rows.Next() {
		var x models.ResourceRow
		var size int64
		if err := rows.Scan(&x.ID, &x.CourseCode, &x.CourseTitle, &x.UploaderName, &x.Title, &x.Description,
			&x.Kind, &x.LinkURL, &x.FileName, &size, &x.CreatedAt); err != nil {
			return nil, err
		}
		x.Size = humanSize(size)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (r *ResourceRepository) Create(courseID, uploaderID int, title, description, kind, link, stored, original string, size int64) (int, error) {
	var id int
	err := r.db.QueryRow(`
		INSERT INTO resources (course_id, uploader_id, title, description, kind, link_url, stored_name, original_name, size_bytes)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9::bigint, 0))
		RETURNING id`,
		courseID, uploaderID, title, description, kind, link, stored, original, size).Scan(&id)
	return id, err
}

func (r *ResourceRepository) ByUploader(uploaderID int) ([]models.ResourceRow, error) {
	rows, err := r.db.Query(resourceSelect+`WHERE r.uploader_id = $1 ORDER BY r.created_at DESC, r.id DESC LIMIT 100`, uploaderID)
	if err != nil {
		return nil, err
	}
	return scanResources(rows)
}

func (r *ResourceRepository) ForStudent(studentID int) ([]models.ResourceRow, error) {
	rows, err := r.db.Query(resourceSelect+`
		WHERE r.course_id IN (SELECT course_id FROM enrollments WHERE student_id = $1)
		ORDER BY r.created_at DESC, r.id DESC LIMIT 100`, studentID)
	if err != nil {
		return nil, err
	}
	return scanResources(rows)
}

func (r *ResourceRepository) All() ([]models.ResourceRow, error) {
	rows, err := r.db.Query(resourceSelect + `ORDER BY r.created_at DESC, r.id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	return scanResources(rows)
}

func (r *ResourceRepository) Get(id int) (*ResourceMeta, error) {
	m := &ResourceMeta{}
	err := r.db.QueryRow(`
		SELECT id, course_id, uploader_id, kind, COALESCE(link_url, ''), COALESCE(stored_name, ''), COALESCE(original_name, '')
		FROM resources WHERE id = $1`, id).
		Scan(&m.ID, &m.CourseID, &m.UploaderID, &m.Kind, &m.LinkURL, &m.StoredName, &m.OriginalName)
	return m, err
}

func (r *ResourceRepository) IsEnrolled(studentID, courseID int) (bool, error) {
	var ok bool
	err := r.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM enrollments WHERE student_id = $1 AND course_id = $2)`, studentID, courseID).Scan(&ok)
	return ok, err
}

// DeleteAny removes a resource regardless of who shared it (admin use) and returns its stored file name.
func (r *ResourceRepository) DeleteAny(id int) (string, error) {
	var stored string
	err := r.db.QueryRow(`DELETE FROM resources WHERE id = $1 RETURNING COALESCE(stored_name, '')`, id).Scan(&stored)
	return stored, err
}

// Delete removes the row only if it belongs to the uploader and returns the stored file name (empty for links).
func (r *ResourceRepository) Delete(id, uploaderID int) (string, error) {
	var stored string
	err := r.db.QueryRow(`DELETE FROM resources WHERE id = $1 AND uploader_id = $2 RETURNING COALESCE(stored_name, '')`, id, uploaderID).Scan(&stored)
	return stored, err
}
