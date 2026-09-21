package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"relay-agent-engine/internal/llm"
	"relay-agent-engine/internal/model"
)

type ToolRunner interface {
	Specs() []llm.ToolSpec
	Run(context.Context, *model.Task, int, llm.ToolCall) (json.RawMessage, error)
}

func (p Processor) turns(ctx context.Context, t *model.Task, messages []llm.Message) (llm.Step, error) {
	specs := []llm.ToolSpec{llm.SpawnTool()}
	if p.Tools != nil {
		specs = append(specs, p.Tools.Specs()...)
	}
	seq := 0
	for turn := 0; turn < max(1, p.MaxTurns)-t.SpawnRounds; turn++ {
		step, err := p.modelStep(ctx, t, seq, messages, specs)
		seq++
		if err != nil {
			return llm.Step{}, err
		}
		calls := step.ToolCalls
		if len(calls) == 0 && step.ToolCall != nil && step.ToolCall.Name != "spawn" {
			calls = []llm.ToolCall{*step.ToolCall}
		}
		if len(calls) == 0 {
			return step, nil
		}
		if p.Tools == nil {
			return llm.Step{}, fmt.Errorf("%w: tools unavailable", model.ErrPermanent)
		}
		messages = append(messages, llm.Message{Role: llm.RoleAssistant, Content: step.Result, ToolCalls: calls})
		for _, call := range calls {
			execute := func() (json.RawMessage, model.Usage, error) {
				result, err := p.Tools.Run(ctx, t, seq, call)
				return result, model.Usage{}, err
			}
			var result json.RawMessage
			if p.Journal != nil {
				req, err := json.Marshal(call)
				if err != nil {
					return llm.Step{}, err
				}
				result, err = p.Journal.Journal(ctx, t, seq, model.KindToolCall, req, execute)
				if err != nil {
					return llm.Step{}, err
				}
			} else {
				result, _, err = execute()
				if err != nil {
					return llm.Step{}, err
				}
			}
			messages = append(messages, llm.Message{Role: llm.RoleTool, ToolCallID: call.ID, Content: string(result)})
			seq++
		}
	}
	return llm.Step{}, fmt.Errorf("%w: model turn limit reached", model.ErrPermanent)
}
