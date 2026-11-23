package repository

import (
	"database/sql"

	"school-management-system/internal/models"
)

type ChatRepository struct {
	db *sql.DB
}

func NewChatRepository(db *sql.DB) *ChatRepository {
	return &ChatRepository{db: db}
}

// Messages returns the latest 100 messages of a channel, oldest first.
func (r *ChatRepository) Messages(channel string) ([]models.ChatMessage, error) {
	rows, err := r.db.Query(`
		SELECT id, channel, author_id, name, role, content, attachments_url, sent_at FROM (
			SELECT cm.id, cm.channel, cm.author_id, u.name, u.role, cm.content, cm.attachments_url, cm.sent_at
			FROM chat_messages cm JOIN users u ON u.id = cm.author_id
			WHERE cm.channel = $1
			ORDER BY cm.sent_at DESC, cm.id DESC LIMIT 100
		) latest ORDER BY sent_at ASC, id ASC`, channel)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ChatMessage
	for rows.Next() {
		var m models.ChatMessage
		var attachment sql.NullString
		if err := rows.Scan(&m.ID, &m.Channel, &m.AuthorID, &m.AuthorName, &m.AuthorRole, &m.Content, &attachment, &m.SentAt); err != nil {
			return nil, err
		}
		if attachment.Valid {
			m.AttachmentsURL = &attachment.String
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *ChatRepository) Save(channel string, authorID int, content string) error {
	_, err := r.db.Exec(`INSERT INTO chat_messages (channel, author_id, content) VALUES ($1, $2, $3)`, channel, authorID, content)
	return err
}
