package model

type Run struct {
	ID string `json:"id"`
}

type RunStatusView struct {
	ID         string     `json:"id"`
	Status     RunStatus  `json:"status"`
	TaskStatus TaskStatus `json:"task_status"`
	Result     string     `json:"result,omitempty"`
}

// authoritative for every field used to execute
type Dispatch struct {
	TaskID    string `json:"task_id"`
	RunID     string `json:"run_id"`
	ModelTier string `json:"model_tier"`
}
