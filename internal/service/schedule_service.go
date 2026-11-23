package service

import (
	"strings"
	"time"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

var validDays = map[string]bool{
	"Saturday": true, "Sunday": true, "Monday": true, "Tuesday": true,
	"Wednesday": true, "Thursday": true, "Friday": true,
}

type ScheduleService struct {
	scheduleRepo *repository.ScheduleRepository
	userRepo     *repository.UserRepository
}

func NewScheduleService(scheduleRepo *repository.ScheduleRepository, userRepo *repository.UserRepository) *ScheduleService {
	return &ScheduleService{scheduleRepo: scheduleRepo, userRepo: userRepo}
}

// SetMasterSchedule maps a course, primary teacher, proxy pool, room and time slot together.
// The proxy pool is tried in the order given when the primary teacher is on leave.
func (s *ScheduleService) SetMasterSchedule(courseID, teacherID int, proxyPool []int, dayOfWeek, startTime, endTime, room string) error {
	if courseID <= 0 {
		return userErr("Choose a course.")
	}
	if teacherID <= 0 {
		return userErr("Choose the primary teacher.")
	}
	if !validDays[dayOfWeek] {
		return userErr("Choose a valid day of the week.")
	}
	start, err := time.Parse("15:04", startTime)
	if err != nil {
		return userErr("Enter a valid start time.")
	}
	end, err := time.Parse("15:04", endTime)
	if err != nil {
		return userErr("Enter a valid end time.")
	}
	if !end.After(start) {
		return userErr("End time must be after start time.")
	}
	room = strings.TrimSpace(room)
	if room == "" {
		return userErr("Room is required.")
	}

	teachers, err := s.userRepo.CountTeachers([]int32{int32(teacherID)})
	if err != nil {
		return err
	}
	if teachers != 1 {
		return userErr("The primary teacher must be a teacher account.")
	}

	// de-duplicate the pool and drop the primary teacher from it
	seen := map[int]bool{teacherID: true}
	pool := []int32{}
	for _, id := range proxyPool {
		if id > 0 && !seen[id] {
			seen[id] = true
			pool = append(pool, int32(id))
		}
	}
	if len(pool) > 0 {
		n, err := s.userRepo.CountTeachers(pool)
		if err != nil {
			return err
		}
		if n != len(pool) {
			return userErr("Every proxy must be a teacher account.")
		}
	}

	busy, err := s.scheduleRepo.TeacherBusy(teacherID, dayOfWeek, startTime, endTime)
	if err != nil {
		return err
	}
	if busy {
		return userErr("That teacher already has a class at this time.")
	}
	busy, err = s.scheduleRepo.RoomBusy(room, dayOfWeek, startTime, endTime)
	if err != nil {
		return err
	}
	if busy {
		return userErr("That room is already booked at this time.")
	}

	sched := &models.Schedule{
		CourseID:  courseID,
		TeacherID: &teacherID,
		ProxyPool: pool,
		DayOfWeek: dayOfWeek,
		StartTime: startTime,
		EndTime:   endTime,
		Room:      room,
	}
	if err := s.scheduleRepo.CreateSchedule(sched); err != nil {
		if isForeignKeyViolation(err) {
			return userErr("That course does not exist.")
		}
		return err
	}
	return nil
}
