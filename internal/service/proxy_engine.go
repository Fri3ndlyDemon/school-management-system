package service

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"
)

type ProxyEngine struct {
	db       *sql.DB
	notifier *NotificationService
}

func NewProxyEngine(db *sql.DB, notifier *NotificationService) *ProxyEngine {
	return &ProxyEngine{db: db, notifier: notifier}
}

// ProcessTeacherLeave records the leave and assigns a proxy for every affected class from today onwards.
// It returns how many classes got a proxy and how many could not be covered.
func (p *ProxyEngine) ProcessTeacherLeave(teacherID int, startDate, endDate, reason string) (assigned, uncovered int, err error) {
	if teacherID <= 0 {
		return 0, 0, userErr("Choose a teacher.")
	}
	start, perr := parseDate(startDate)
	if perr != nil {
		return 0, 0, userErr("Enter a valid start date.")
	}
	end, perr := parseDate(endDate)
	if perr != nil {
		return 0, 0, userErr("Enter a valid end date.")
	}
	if end.Before(start) {
		return 0, 0, userErr("End date can't be before the start date.")
	}
	if end.Sub(start) > 366*24*time.Hour {
		return 0, 0, userErr("A leave can't be longer than a year.")
	}

	var role string
	qerr := p.db.QueryRow(`SELECT role FROM users WHERE id = $1`, teacherID).Scan(&role)
	if errors.Is(qerr, sql.ErrNoRows) || (qerr == nil && role != "teacher") {
		return 0, 0, userErr("The selected user is not a teacher.")
	}
	if qerr != nil {
		return 0, 0, qerr
	}

	if _, err := p.db.Exec(
		`INSERT INTO leaves (teacher_id, start_date, end_date, reason) VALUES ($1, $2, $3, NULLIF($4, ''))`,
		teacherID, start, end, reason); err != nil {
		return 0, 0, err
	}

	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if d.Before(today()) {
			continue // nothing to arrange for days that are already over
		}
		a, u, err := p.AssignProxiesForDay(d)
		if err != nil {
			return assigned, uncovered, err
		}
		assigned += a
		uncovered += u
	}
	return assigned, uncovered, nil
}

// AssignProxiesForDay finds every class whose teacher is on leave that day and has no proxy yet,
// then gives it to the first free teacher in the class's proxy pool.
// It is safe to run repeatedly: classes that already have a proxy are skipped.
func (p *ProxyEngine) AssignProxiesForDay(date time.Time) (assigned, uncovered int, err error) {
	rows, err := p.db.Query(`
		SELECT s.id, c.code, left(s.start_time::text, 5)
		FROM schedules s
		JOIN courses c ON c.id = s.course_id
		WHERE s.day_of_week = $2
		  AND EXISTS (SELECT 1 FROM leaves l WHERE l.teacher_id = s.teacher_id AND $1::date BETWEEN l.start_date AND l.end_date)
		  AND NOT EXISTS (SELECT 1 FROM proxy_assignments pa WHERE pa.schedule_id = s.id AND pa.date = $1::date)`,
		date, date.Weekday().String())
	if err != nil {
		return 0, 0, err
	}

	type slot struct {
		id          int
		code, start string
	}
	var slots []slot
	for rows.Next() {
		var s slot
		if err := rows.Scan(&s.id, &s.code, &s.start); err != nil {
			rows.Close()
			return 0, 0, err
		}
		slots = append(slots, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	dateText := date.Format(dateLayout)
	for _, s := range slots {
		var proxyID int
		var room string
		err := p.db.QueryRow(`
			SELECT pool.id, s.room
			FROM schedules s, unnest(s.proxy_pool) WITH ORDINALITY AS pool(id, ord)
			WHERE s.id = $1
			  AND pool.id <> COALESCE(s.teacher_id, 0)
			  AND NOT EXISTS (SELECT 1 FROM leaves l WHERE l.teacher_id = pool.id
			                  AND $2::date BETWEEN l.start_date AND l.end_date)
			  AND NOT EXISTS (SELECT 1 FROM schedules o WHERE o.teacher_id = pool.id
			                  AND o.day_of_week = s.day_of_week
			                  AND o.start_time < s.end_time AND o.end_time > s.start_time)
			  AND NOT EXISTS (SELECT 1 FROM proxy_assignments pa JOIN schedules ps ON ps.id = pa.schedule_id
			                  WHERE pa.proxy_teacher_id = pool.id AND pa.date = $2::date
			                  AND ps.start_time < s.end_time AND ps.end_time > s.start_time)
			ORDER BY pool.ord LIMIT 1`, s.id, date).Scan(&proxyID, &room)

		if errors.Is(err, sql.ErrNoRows) {
			uncovered++
			msg := fmt.Sprintf("No proxy teacher is available for %s at %s on %s.", s.code, s.start, dateText)
			if nerr := p.notifier.NotifyAdminsOnce(msg); nerr != nil {
				log.Printf("proxy: notify admins failed: %v", nerr)
			}
			continue
		}
		if err != nil {
			return assigned, uncovered, err
		}

		res, err := p.db.Exec(`
			INSERT INTO proxy_assignments (schedule_id, date, proxy_teacher_id) VALUES ($1, $2, $3)
			ON CONFLICT (schedule_id, date) DO NOTHING`, s.id, date, proxyID)
		if err != nil {
			return assigned, uncovered, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		assigned++

		msg := fmt.Sprintf("You are covering %s at %s on %s in %s.", s.code, s.start, dateText, room)
		if nerr := p.notifier.Notify(proxyID, msg); nerr != nil {
			log.Printf("proxy: notify teacher failed: %v", nerr)
		}
	}
	return assigned, uncovered, nil
}
