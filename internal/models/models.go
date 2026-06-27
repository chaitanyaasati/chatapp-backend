package models

import "time"

// MessageType enumerates the kinds of message bodies a group supports.
const (
	MessageTypeText  = "text"
	MessageTypeImage = "image"
)

// Member roles within a group.
const (
	RoleOwner  = "owner"
	RoleMember = "member"
)

type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"created_at"`
	// PasswordHash is never serialized to clients.
	PasswordHash string `json:"-"`
}

type Group struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	OwnerID            string     `json:"owner_id"`
	IsFrozen           bool       `json:"is_frozen"`
	LastMessageAt      *time.Time `json:"last_message_at,omitempty"`
	LastMessagePreview *string    `json:"last_message_preview,omitempty"`
	MemberCount        int        `json:"member_count"`
	CreatedAt          time.Time  `json:"created_at"`
}

type Member struct {
	GroupID  string    `json:"group_id"`
	UserID   string    `json:"user_id"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

type Message struct {
	ID        string    `json:"id"`
	GroupID   string    `json:"group_id"`
	SenderID  string    `json:"sender_id"`
	Type      string    `json:"type"`
	Content   *string   `json:"content,omitempty"`
	ImageURL  *string   `json:"image_url,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}
