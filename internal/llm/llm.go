package llm

import (
	"context"
	"encoding/json"

	"relay-agent-engine/internal/model"
)

type Role string

const (
	RoleUser      Role = "user"
	RoleSystem    Role = "system"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

type ToolCall struct {
	ID   string
	Name string
	Args json.RawMessage
}
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"parameters"`
}

func SpawnTool() ToolSpec {
	return ToolSpec{Name: "spawn", Description: "Delegate ordered subtasks to workers", Schema: json.RawMessage(`{"type":"object","required":["children"],"properties":{"children":{"type":"array","items":{"type":"object","required":["prompt","model_tier"],"properties":{"prompt":{"type":"string"},"model_tier":{"type":"string","enum":["flash","pro"]}}}}}}`)}
}

type Message struct {
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Role       Role       `json:"role"`
	Content    string     `json:"content"`
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
	CachedTokens     int
}

type Step struct {
	Children  []model.ChildSpec
	ToolCalls []ToolCall
	ToolCall  *ToolCall
	Result    string
	Usage     Usage
}

type Model interface {
	Step(ctx context.Context, tier, runID string, messages []Message, tools []ToolSpec, onToken func(string)) (Step, error)
}
