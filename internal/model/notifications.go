// notifications.go: chat-agent approval-assistance notifications (agent-tools spec
// §11 leftover #3). A user whom the agent guided to ("who can approve") can ping a
// holder directly from the PermissionCard; the holder sees the request on the
// Dashboard. Deliberately minimal — one row per request, mark-read semantics, no
// delivery infrastructure (the Dashboard polls, same as the gate-approvals card).
package model

import "time"

// AgentNotification is one assistance request to a holder.
type AgentNotification struct {
	ID          int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	RecipientID int64     `json:"recipient_id" gorm:"index"`
	FromUser    string    `json:"from_user" gorm:"size:255"`
	Kind        string    `json:"kind" gorm:"size:32;default:approval_request"`
	// PayloadJSON: {action, project_key?, entity_key?, message} — the card the
	// recipient sees; kept JSON so the shape can grow without migrations.
	PayloadJSON string    `json:"payload_json" gorm:"type:text"`
	ReadAt      time.Time `json:"read_at"` // zero = unread
	CreatedAt   time.Time `json:"created_at"`
}

func (AgentNotification) TableName() string { return TableAppChatNotifications }
