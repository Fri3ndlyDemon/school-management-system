package repository

import (
	"database/sql"

	"school-management-system/internal/models"
)

type ScheduleRepository struct {
	db *sql.DB
}

func NewScheduleRepository(db *sql.DB) *ScheduleRepository {
	return &ScheduleRepository{db: db}
}

func (r *ScheduleRepository) CreateSchedule(s *models.Schedule) error {
	pool := s.ProxyPool
	if pool == nil {
		pool = []int32{} // the column is NOT NULL, so never send a nil slice
	}
	return r.db.QueryRow(`
		INSERT INTO schedules (course_id, teacher_id, proxy_pool, day_of_week, start_time, end_time, room)
		VALUES ($1, $2, $3, $4, $5::time, $6::time, $7)
		RETURNING id`,
		s.CourseID, s.TeacherID, pool, s.DayOfWeek, s.StartTime, s.EndTime, s.Room,
	).Scan(&s.ID)
}

func (r *ScheduleRepository) TeacherBusy(teacherID int, day, start, end string) (bool, error) {
	var busy bool
	err := r.db.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM schedules
		               WHERE teacher_id = $1 AND day_of_week = $2
		                 AND start_time < $4::time AND end_time > $3::time)`,
		teacherID, day, start, end).Scan(&busy)
	return busy, err
}

func (r *ScheduleRepository) RoomBusy(room, day, start, end string) (bool, error) {
	var busy bool
	err := r.db.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM schedules
		               WHERE lower(room) = lower($1) AND day_of_week = $2
		                 AND start_time < $4::time AND end_time > $3::time)`,
		room, day, start, end).Scan(&busy)
	return busy, err
}
