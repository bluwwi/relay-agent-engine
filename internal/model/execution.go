package model

import "time"

type Run struct {
	ID string `json:"id"`
}

type RunStatusView struct {
	ID         string     `json:"id"`
	Status     RunStatus  `json:"status"`
	TaskStatus TaskStatus `json:"task_status"`
	Result     string     `json:"result,omitempty"`
}

type Task struct {
	ID           string
	RunID        string
	Prompt       string
	ModelTier    string
	Attempt      int
	Status       TaskStatus
	AssignedTo   string
	LeaseExpiry  time.Time
	Depth        int
	ChildResults string
	SpawnRounds  int
}

type Dispatch struct {
	TaskID    string `json:"task_id"`
	RunID     string `json:"run_id"`
	ModelTier string `json:"model_tier"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	CachedTokens     int `json:"cached_tokens"`
}

func (u Usage) Total() int {
	return u.PromptTokens + u.CompletionTokens + u.CachedTokens
}

type OutcomeKind string

const OutcomeCompleted OutcomeKind = "completed"

type ChildSpec struct {
	Prompt    string `json:"prompt"`
	ModelTier string `json:"model_tier"`
}

const OutcomeSpawned OutcomeKind = "spawned"
const OutcomeFailed OutcomeKind = "failed"

type Outcome struct {
	Children  []ChildSpec `json:"children,omitempty"`
	Error     string      `json:"error,omitempty"`
	Permanent bool        `json:"permanent,omitempty"`

	TaskID   string      `json:"task_id"`
	RunID    string      `json:"run_id"`
	Attempt  int         `json:"attempt"`
	WorkerID string      `json:"worker_id"`
	Kind     OutcomeKind `json:"kind"`
	Result   string      `json:"result"`
	Usage    Usage       `json:"usage"`
}

type OutboxRow struct {
	ID         int64
	RoutingKey string
	Payload    []byte
}
