package llm

import (
	"context"
	"relay-agent-engine/internal/model"
)

type Role string

const RoleUser Role = "user"

type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
	CachedTokens     int
}

type Step struct {
	Children []model.ChildSpec
	ToolCall string
	Result   string
	Usage    Usage
}

type Model interface {
	Step(ctx context.Context, tier string, messages []Message, onToken func(string)) (Step, error)
}
