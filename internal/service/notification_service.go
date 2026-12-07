package service

import (
	"database/sql"

	"school-management-system/internal/models"
)

type NotificationService struct {
	db *sql.DB
}

func NewNotificationService(db *sql.DB) *NotificationService {
	return &NotificationService{db: db}
}

func (n *NotificationService) Notify(userID int, msg string) error {
	_, err := n.db.Exec(`INSERT INTO notifications (user_id, message) VALUES ($1, $2)`, userID, msg)
	return err
}

func (n *NotificationService) NotifyMany(userIDs []int, msg string) error {
	if len(userIDs) == 0 {
		return nil
	}
	ids := make([]int32, len(userIDs))
	for i, id := range userIDs {
		ids[i] = int32(id)
	}
	_, err := n.db.Exec(`INSERT INTO notifications (user_id, message) SELECT unnest($1::int[]), $2::text`, ids, msg)
	return err
}

// NotifyAll sends a notification to every user except the sender.
func (n *NotificationService) NotifyAll(msg string, exceptUserID int) error {
	_, err := n.db.Exec(`INSERT INTO notifications (user_id, message) SELECT id, $1::text FROM users WHERE id <> $2`, msg, exceptUserID)
	return err
}

// NotifyAdminsOnce tells every admin, but skips admins who already got the same message today.
func (n *NotificationService) NotifyAdminsOnce(msg string) error {
	_, err := n.db.Exec(`
		INSERT INTO notifications (user_id, message)
		SELECT u.id, $1::text FROM users u
		WHERE u.role = 'admin'
		  AND NOT EXISTS (SELECT 1 FROM notifications x
		                  WHERE x.user_id = u.id AND x.message = $1::text AND x.created_at::date = CURRENT_DATE)`, msg)
	return err
}

func (n *NotificationService) ListForUser(userID, limit int) ([]models.Notification, error) {
	rows, err := n.db.Query(`
		SELECT id, user_id, message, is_read, created_at FROM notifications
		WHERE user_id = $1 ORDER BY created_at DESC, id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Notification
	for rows.Next() {
		var x models.Notification
		if err := rows.Scan(&x.ID, &x.UserID, &x.Message, &x.IsRead, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (n *NotificationService) UnreadCount(userID int) (int, error) {
	var c int
	err := n.db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND is_read = FALSE`, userID).Scan(&c)
	return c, err
}

func (n *NotificationService) MarkAllRead(userID int) error {
	_, err := n.db.Exec(`UPDATE notifications SET is_read = TRUE WHERE user_id = $1 AND is_read = FALSE`, userID)
	return err
}

// NotifyOnceWithin sends msg unless this user already got a notification starting with prefix in the last few days.
func (n *NotificationService) NotifyOnceWithin(userID int, prefix, msg string, days int) error {
	_, err := n.db.Exec(`
		INSERT INTO notifications (user_id, message)
		SELECT $1::int, $3::text
		WHERE NOT EXISTS (
			SELECT 1 FROM notifications
			WHERE user_id = $1::int AND left(message, length($2::text)) = $2::text
			  AND created_at > NOW() - make_interval(days => $4::int))`, userID, prefix, msg, days)
	return err
}
