package service

import (
	"strings"
	"unicode/utf8"

	"school-management-system/internal/models"
	"school-management-system/internal/repository"
)

type ChannelInfo struct {
	Key   string
	Label string
}

var Channels = []ChannelInfo{
	{"general", "General"},
	{"official", "Official Announcements"},
	{"updates", "Updates"},
}

const maxMessageLen = 2000

type ChatService struct {
	repo *repository.ChatRepository
}

func NewChatService(repo *repository.ChatRepository) *ChatService {
	return &ChatService{repo: repo}
}

func ValidChannel(channel string) bool {
	for _, c := range Channels {
		if c.Key == channel {
			return true
		}
	}
	return false
}

// CanPost: everyone can write in general; only faculty and admins in official and updates.
func CanPost(channel, role string) bool {
	switch channel {
	case "general":
		return true
	case "official", "updates":
		return role == "admin" || role == "teacher"
	}
	return false
}

func (s *ChatService) Messages(channel string) ([]models.ChatMessage, error) {
	if !ValidChannel(channel) {
		return nil, userErr("Unknown channel.")
	}
	return s.repo.Messages(channel)
}

func (s *ChatService) Post(channel string, authorID int, role, content string) error {
	if !ValidChannel(channel) {
		return userErr("Unknown channel.")
	}
	if !CanPost(channel, role) {
		return userErr("You are not allowed to post in this channel.")
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return userErr("Message can't be empty.")
	}
	if utf8.RuneCountInString(content) > maxMessageLen {
		return userErr("Message is too long (max %d characters).", maxMessageLen)
	}
	return s.repo.Save(channel, authorID, content)
}
