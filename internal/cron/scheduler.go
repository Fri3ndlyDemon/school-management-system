package cron

import (
	"context"
	"log"
	"time"

	"school-management-system/internal/service"
)

// Scheduler runs the proxy allocation once at startup and then every day at 06:00 (server time).
type Scheduler struct {
	proxy *service.ProxyEngine
}

func NewScheduler(p *service.ProxyEngine) *Scheduler {
	return &Scheduler{proxy: p}
}

func (s *Scheduler) Start(ctx context.Context) {
	go func() {
		s.run()
		for {
			select {
			case <-time.After(time.Until(nextRun(time.Now(), 6, 0))):
				s.run()
			case <-ctx.Done():
				return
			}
		}
	}()
}

// run covers today and the following week, so newly created schedules and changed proxy pools get picked up.
func (s *Scheduler) run() {
	n := time.Now()
	day := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
	for i := 0; i < 8; i++ {
		d := day.AddDate(0, 0, i)
		assigned, uncovered, err := s.proxy.AssignProxiesForDay(d)
		if err != nil {
			log.Printf("cron: proxy allocation for %s failed: %v", d.Format("2006-01-02"), err)
			continue
		}
		if assigned > 0 || uncovered > 0 {
			log.Printf("cron: %s - %d proxy assignment(s) made, %d class(es) uncovered", d.Format("2006-01-02"), assigned, uncovered)
		}
	}
}

func nextRun(now time.Time, hour, minute int) time.Time {
	t := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if !t.After(now) {
		t = t.AddDate(0, 0, 1)
	}
	return t
}
