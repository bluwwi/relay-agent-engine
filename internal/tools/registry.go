package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"relay-agent-engine/internal/llm"
	"relay-agent-engine/internal/model"
)

type Tool struct {
	Spec       llm.ToolSpec
	Repeatable bool
	Execute    func(context.Context, string, json.RawMessage) (any, error)
}
type Ledger interface {
	Effect(context.Context, *model.Task, int, llm.ToolCall, bool, func() (json.RawMessage, error)) (json.RawMessage, error)
}
type Registry struct {
	Tools  []Tool
	Ledger Ledger
}

func (r Registry) Specs() []llm.ToolSpec {
	specs := make([]llm.ToolSpec, 0, len(r.Tools))
	for _, tool := range r.Tools {
		specs = append(specs, tool.Spec)
	}
	return specs
}

var ErrBeforeSend = errors.New("notification was not sent")

func (r Registry) Run(ctx context.Context, t *model.Task, seq int, call llm.ToolCall) (json.RawMessage, error) {
	for _, tool := range r.Tools {
		if tool.Spec.Name != call.Name {
			continue
		}
		if r.Ledger == nil {
			return nil, errors.New("missing effect ledger")
		}
		return r.Ledger.Effect(ctx, t, seq, call, tool.Repeatable, func() (json.RawMessage, error) {
			value, err := tool.Execute(ctx, t.RunID, call.Args)
			if err != nil {
				if !tool.Repeatable || ctx.Err() != nil {
					return nil, err
				}
				value = map[string]string{"error": err.Error()}
			}
			return json.Marshal(value)
		})
	}
	return json.Marshal(map[string]string{"error": fmt.Sprintf("unknown tool %q", call.Name)})
}
