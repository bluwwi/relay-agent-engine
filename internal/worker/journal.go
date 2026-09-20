package worker

import (
	"context"
	"encoding/json"
	"relay-agent-engine/internal/llm"
	"relay-agent-engine/internal/model"
)

type Journal interface {
	Journal(context.Context, *model.Task, int, model.Kind, json.RawMessage, func() (json.RawMessage, model.Usage, error)) (json.RawMessage, error)
}

func (p Processor) modelStep(ctx context.Context, t *model.Task, seq int, messages []llm.Message, specs []llm.ToolSpec) (llm.Step, error) {
	call := func() (llm.Step, error) { return p.Model.Step(ctx, t.ModelTier, t.RunID, messages, specs, nil) }
	if p.Journal == nil {
		return call()
	}
	request, err := json.Marshal(struct {
		Tier     string
		Messages []llm.Message
		Tools    []llm.ToolSpec
	}{t.ModelTier, messages, specs})
	if err != nil {
		return llm.Step{}, err
	}
	result, err := p.Journal.Journal(ctx, t, seq, model.KindModelCall, request, func() (json.RawMessage, model.Usage, error) {
		step, err := call()
		if err != nil {
			return nil, model.Usage{}, err
		}
		raw, err := json.Marshal(step)
		return raw, model.Usage(step.Usage), err
	})
	if err != nil {
		return llm.Step{}, err
	}
	var step llm.Step
	err = json.Unmarshal(result, &step)
	// The journal transaction already posted this usage to the run.
	step.Usage = llm.Usage{}
	return step, err
}
