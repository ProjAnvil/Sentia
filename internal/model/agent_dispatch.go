package model

import "time"

// AgentDispatch is one stage's agent dispatch record (conformance spec D3):
// a queryable ledger answering "which agent did this work".
type AgentDispatch struct {
	ID         int64     `json:"id" gorm:"primaryKey;autoIncrement"`
	Stage      string    `json:"stage" gorm:"size:16;index"`
	AgentID    string    `json:"agent_id" gorm:"size:64;index"`
	ProjectID  int64     `json:"project_id" gorm:"index"`
	FeatureID  int64     `json:"feature_id" gorm:"index"`
	RunID      int64     `json:"run_id" gorm:"index"`
	NodeID     string    `json:"node_id" gorm:"size:16"`
	PipelineID int64     `json:"pipeline_id" gorm:"index"`
	ActorID    int64     `json:"actor_id"`
	Status     string    `json:"status" gorm:"size:24;index"`
	Detail     string    `json:"detail" gorm:"type:text"`
	CreatedAt  time.Time `json:"created_at"`
	FinishedAt time.Time `json:"finished_at"`
}

func (AgentDispatch) TableName() string { return TableAppAgentDispatches }
