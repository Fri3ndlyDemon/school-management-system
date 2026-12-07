package models

import "testing"

func TestIsLowAttendance(t *testing.T) {
	cases := []struct {
		pct   float64
		total int
		want  bool
	}{
		{0, 3, false},    // too few classes recorded to judge
		{0, 4, true},     // enough classes, nothing attended
		{74.9, 10, true}, // just under the limit
		{75, 10, false},  // exactly at the limit is fine
		{100, 20, false},
	}
	for _, c := range cases {
		if got := IsLowAttendance(c.pct, c.total); got != c.want {
			t.Errorf("IsLowAttendance(%v, %d) = %v, want %v", c.pct, c.total, got, c.want)
		}
	}
	if !(AttendanceReportRow{Pct: 50, Total: 8}).Low() {
		t.Error("the row helper must use the same rule")
	}
}
