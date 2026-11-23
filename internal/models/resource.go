package models

// ResourceRow is a shared file or link as shown in lists.
type ResourceRow struct {
	ID           int
	CourseCode   string
	CourseTitle  string
	UploaderName string
	Title        string
	Description  string
	Kind         string // "file" or "link"
	LinkURL      string
	FileName     string
	Size         string
	CreatedAt    string
}
