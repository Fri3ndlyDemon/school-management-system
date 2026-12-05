package service

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"

	"school-management-system/internal/repository"
)

const maxImportRows = 1000

type ImportService struct {
	users     *UserService
	adminRepo *repository.AdminRepository
}

func NewImportService(users *UserService, adminRepo *repository.AdminRepository) *ImportService {
	return &ImportService{users: users, adminRepo: adminRepo}
}

type ImportResult struct {
	Done     int
	Skipped  int
	Problems []string
}

func (r *ImportResult) problem(row int, msg string) {
	r.Skipped++
	r.Problems = append(r.Problems, fmt.Sprintf("row %d: %s", row, msg))
}

// Summary is a short sentence for the flash message, listing the first few problems.
func (r *ImportResult) Summary(noun string) string {
	out := fmt.Sprintf("Imported %d %s", r.Done, noun)
	if r.Skipped > 0 {
		out += fmt.Sprintf(", skipped %d", r.Skipped)
		shown := r.Problems
		if len(shown) > 3 {
			shown = shown[:3]
		}
		out += " (" + strings.Join(shown, "; ")
		if len(r.Problems) > 3 {
			out += fmt.Sprintf("; and %d more", len(r.Problems)-3)
		}
		out += ")"
	}
	return out + "."
}

func readCSV(r io.Reader, header string) ([][]string, error) {
	cr := csv.NewReader(io.LimitReader(r, 2<<20))
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	records, err := cr.ReadAll()
	if err != nil {
		return nil, userErr("That file is not a valid CSV.")
	}
	if len(records) > 0 && len(records[0]) > 0 {
		records[0][0] = strings.TrimPrefix(records[0][0], "\ufeff")
		if strings.EqualFold(strings.TrimSpace(records[0][0]), header) {
			records = records[1:]
		}
	}
	if len(records) == 0 {
		return nil, userErr("The CSV file has no rows.")
	}
	if len(records) > maxImportRows {
		return nil, userErr("Too many rows (max %d per file).", maxImportRows)
	}
	return records, nil
}

// ImportUsers reads rows of: name, email, temporary password, role.
func (s *ImportService) ImportUsers(r io.Reader) (*ImportResult, error) {
	records, err := readCSV(r, "name")
	if err != nil {
		return nil, err
	}
	res := &ImportResult{}
	for i, rec := range records {
		line := i + 1
		if len(rec) < 4 {
			res.problem(line, "expected name, email, password, role")
			continue
		}
		role := strings.ToLower(strings.TrimSpace(rec[3]))
		if err := s.users.OnboardUser(rec[0], rec[1], rec[2], role); err != nil {
			if msg, ok := UserMessage(err); ok {
				res.problem(line, msg)
				continue
			}
			return res, err
		}
		res.Done++
	}
	return res, nil
}

// ImportEnrollments reads rows of: student email, course code.
func (s *ImportService) ImportEnrollments(r io.Reader) (*ImportResult, error) {
	records, err := readCSV(r, "student_email")
	if err != nil {
		return nil, err
	}
	res := &ImportResult{}
	for i, rec := range records {
		line := i + 1
		if len(rec) < 2 {
			res.problem(line, "expected student email, course code")
			continue
		}
		email := strings.ToLower(strings.TrimSpace(rec[0]))
		code := strings.ToUpper(strings.TrimSpace(rec[1]))
		ok, err := s.adminRepo.EnrollByEmail(email, code)
		if err != nil {
			return res, err
		}
		if !ok {
			res.problem(line, "no active student or course found, or already enrolled")
			continue
		}
		res.Done++
	}
	return res, nil
}

var _ = errors.New
