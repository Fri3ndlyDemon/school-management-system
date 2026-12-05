package cron

import (
	"testing"
	"time"
)

func TestNextRun(t *testing.T) {
	loc := time.UTC
	before := time.Date(2026, 3, 10, 5, 0, 0, 0, loc)
	after := time.Date(2026, 3, 10, 7, 0, 0, 0, loc)
	if got := nextRun(before, 6, 0); !got.Equal(time.Date(2026, 3, 10, 6, 0, 0, 0, loc)) {
		t.Errorf("before 06:00 should run today at 06:00, got %v", got)
	}
	if got := nextRun(after, 6, 0); !got.Equal(time.Date(2026, 3, 11, 6, 0, 0, 0, loc)) {
		t.Errorf("after 06:00 should run tomorrow at 06:00, got %v", got)
	}
	exact := time.Date(2026, 3, 10, 6, 0, 0, 0, loc)
	if got := nextRun(exact, 6, 0); !got.Equal(time.Date(2026, 3, 11, 6, 0, 0, 0, loc)) {
		t.Errorf("at exactly 06:00 the next run is tomorrow, got %v", got)
	}
}
