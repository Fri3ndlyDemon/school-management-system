package service

import (
	"strings"
	"testing"
)

func TestLetterGrade(t *testing.T) {
	cases := map[float64]string{100: "A", 90: "A", 89.9: "B", 80: "B", 70: "C", 60: "D", 59.9: "F", 0: "F"}
	for pct, want := range cases {
		if got := letterGrade(pct); got != want {
			t.Errorf("letterGrade(%v) = %s, want %s", pct, got, want)
		}
	}
}

func TestImportSummaryListsFirstThreeProblems(t *testing.T) {
	r := &ImportResult{Done: 5}
	for i := 1; i <= 5; i++ {
		r.problem(i, "bad")
	}
	s := r.Summary("users")
	if !strings.Contains(s, "Imported 5 users") || !strings.Contains(s, "skipped 5") || !strings.Contains(s, "and 2 more") {
		t.Fatalf("unexpected summary: %s", s)
	}
}

func TestReadCSVSkipsHeaderAndBOM(t *testing.T) {
	rows, err := readCSV(strings.NewReader("\ufeffname,email,password,role\nA,a@x.com,password1,student\n"), "name")
	if err != nil || len(rows) != 1 || rows[0][0] != "A" {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	if _, err := readCSV(strings.NewReader("name,email,password,role\n"), "name"); err == nil {
		t.Fatal("a file with only a header should be rejected")
	}
}

func TestParseRange(t *testing.T) {
	if _, _, err := parseRange("2026-02-01", "2026-01-01"); err == nil {
		t.Fatal("end before start must fail")
	}
	if _, _, err := parseRange("2024-01-01", "2026-01-01"); err == nil {
		t.Fatal("ranges over a year must fail")
	}
	if _, _, err := parseRange("", ""); err != nil {
		t.Fatalf("empty range should default to the last 30 days: %v", err)
	}
}

func TestCheckUploadRejectsBadTypes(t *testing.T) {
	if _, err := checkUpload(fileHeader("virus.exe", 10)); err == nil {
		t.Fatal(".exe must be rejected")
	}
	if _, err := checkUpload(fileHeader("notes.PDF", 10)); err != nil {
		t.Fatalf("extension check must ignore case: %v", err)
	}
	if _, err := checkUpload(fileHeader("big.zip", MaxUploadBytes+1)); err == nil {
		t.Fatal("files over 10 MB must be rejected")
	}
}
