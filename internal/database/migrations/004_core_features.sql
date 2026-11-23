CREATE INDEX IF NOT EXISTS idx_notifications_user ON notifications (user_id, is_read, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_attendance_student ON attendance (student_id, date DESC);
CREATE INDEX IF NOT EXISTS idx_schedules_teacher_day ON schedules (teacher_id, day_of_week);
CREATE INDEX IF NOT EXISTS idx_chat_channel_time ON chat_messages (channel, sent_at DESC);
CREATE INDEX IF NOT EXISTS idx_proxy_assignments_date ON proxy_assignments (date);

ALTER TABLE leaves DROP CONSTRAINT IF EXISTS leaves_date_order;
ALTER TABLE leaves ADD CONSTRAINT leaves_date_order CHECK (end_date >= start_date);

ALTER TABLE schedules DROP CONSTRAINT IF EXISTS schedules_time_order;
ALTER TABLE schedules ADD CONSTRAINT schedules_time_order CHECK (end_time > start_time);

ALTER TABLE exam_results DROP CONSTRAINT IF EXISTS exam_results_score_range;
ALTER TABLE exam_results ADD CONSTRAINT exam_results_score_range CHECK (score >= 0 AND max_score > 0 AND score <= max_score);
