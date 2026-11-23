package handler

import (
	"net/http"
	"net/url"

	"school-management-system/internal/middleware"
	"school-management-system/internal/models"
	"school-management-system/internal/service"
)

type ChatHandler struct {
	chat   *service.ChatService
	render *Renderer
}

func NewChatHandler(chat *service.ChatService, render *Renderer) *ChatHandler {
	return &ChatHandler{chat: chat, render: render}
}

type chatPage struct {
	Name     string
	Role     string
	Current  string
	Channels []service.ChannelInfo
	Messages []models.ChatMessage
	CanPost  bool
	OK       string
	Err      string
}

func (h *ChatHandler) View(w http.ResponseWriter, r *http.Request) {
	channel := r.URL.Query().Get("channel")
	if !service.ValidChannel(channel) {
		channel = "general"
	}
	role := middleware.Role(r.Context())

	page := chatPage{
		Name:     middleware.Name(r.Context()),
		Role:     role,
		Current:  channel,
		Channels: service.Channels,
		CanPost:  service.CanPost(channel, role),
		OK:       r.URL.Query().Get("ok"),
		Err:      r.URL.Query().Get("err"),
	}

	msgs, err := h.chat.Messages(channel)
	if err != nil {
		page.Err = flashMessage(r, err)
	}
	page.Messages = msgs
	h.render.Render(w, "channels.html", page)
}

func (h *ChatHandler) Post(w http.ResponseWriter, r *http.Request) {
	if !parseForm(w, r) {
		return
	}
	channel := r.FormValue("channel")
	if !service.ValidChannel(channel) {
		channel = "general"
	}

	err := h.chat.Post(channel, middleware.UserID(r.Context()), middleware.Role(r.Context()), r.FormValue("content"))

	q := url.Values{"channel": {channel}}
	if err != nil {
		q.Set("err", flashMessage(r, err))
	}
	http.Redirect(w, r, "/channels?"+q.Encode(), http.StatusSeeOther)
}
