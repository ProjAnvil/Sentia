// toolpolicy.go: per-user chat-agent tool policies (agent-tools spec §12). One row
// per (user, manifest tool) override of the risk-tier default (readonly → allow,
// write → ask); ask/allow/deny semantics follow the industry approval-policy shape
// (VS Code / Claude Code): ask = ConfirmCard, allow = execute inline (audited),
// deny = the tool vanishes from the model's surface.
package model

import "time"

// AgentToolPolicy is one user override. No row = the manifest default applies.
type AgentToolPolicy struct {
	ID int64 `json:"id" gorm:"primaryKey;autoIncrement"`
	// Tool is the manifest entry name (sentia_create_feature, …).
	Tool     string    `json:"tool" gorm:"size:64;uniqueIndex:idx_chat_toolpolicy,priority:2"`
	UserID   int64     `json:"user_id" gorm:"uniqueIndex:idx_chat_toolpolicy,priority:1"`
	Policy   string    `json:"policy" gorm:"size:8"` // ask | allow | deny
	UpdatedAt time.Time `json:"updated_at"`
}

func (AgentToolPolicy) TableName() string { return TableAppChatToolPolicies }
