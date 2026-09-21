package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync/atomic"
	"time"

	"relay-agent-engine/internal/llm"
	"relay-agent-engine/internal/model"
)

// TaskStore is the task lifecycle surface a worker needs. The store, not the
// queue message, decides whether this worker really owns the task.
type TaskStore interface {
	ClaimTask(context.Context, string, string, time.Duration) (*model.Task, error)
	TaskStatus(context.Context, string) (model.TaskStatus, error)
	HeartbeatTask(context.Context, string, string, int, time.Duration) error
}

// ResultPublisher sends finished outcomes to RabbitMQ. PublishJSON must only
// return nil after the broker has confirmed the message.
type ResultPublisher interface {
	PublishJSON(context.Context, string, any) error
}

// TaskDelivery is the acknowledgement surface shared by the real broker
// delivery and test fakes.
type TaskDelivery interface {
	Ack(bool) error
	Nack(bool, bool) error
	Body() []byte
}

// Processor handles one task delivery at a time: claim in Postgres, run the
// model under a renewable lease, publish the outcome, then acknowledge the
// queue message. Ack happens last so a crash before publication gets the task
// redelivered instead of losing it.
type Processor struct {
	Tools             ToolRunner
	MaxTurns          int
	Journal           Journal
	Store             TaskStore
	Publisher         ResultPublisher
	Model             llm.Model
	WorkerID          string
	Lease             time.Duration
	HeartbeatInterval time.Duration
	InFlight          *atomic.Int32
	Slot              chan struct{}
	Logger            *log.Logger
}

// Handle is intentionally scoped to one delivery so the lease heartbeat lives
// through result publication and acknowledgement.
func (p Processor) Handle(ctx context.Context, delivery TaskDelivery) {
	if p.Slot != nil {
		select {
		case p.Slot <- struct{}{}:
			defer func() { <-p.Slot }()
		case <-ctx.Done():
			return
		}
	}
	var dispatch model.Dispatch
	if err := json.Unmarshal(delivery.Body(), &dispatch); err != nil || dispatch.TaskID == "" {
		// Unparseable dispatch can never succeed; dead-letter it.
		_ = delivery.Nack(false, false)
		return
	}
	task, err := p.Store.ClaimTask(ctx, dispatch.TaskID, p.WorkerID, p.Lease)
	if err != nil {
		// Claim failure may be transient (database hiccup): retry later.
		p.logf("claim task %s: %v", dispatch.TaskID, err)
		_ = delivery.Nack(false, true)
		return
	}
	if task == nil {
		// Another worker won the claim or the task already moved on. Look at
		// the authoritative status: finished work is dropped, live work is
		// simply acknowledged because its owner already has it.
		status, statusErr := p.Store.TaskStatus(ctx, dispatch.TaskID)
		if statusErr == nil && status.IsTerminal() {
			_ = delivery.Nack(false, false)
		} else {
			_ = delivery.Ack(false)
		}
		return
	}

	p.InFlight.Add(1)
	defer p.InFlight.Add(-1)
	// agentCtx is cancelled by the lease heartbeat when ownership is lost, so
	// a fenced worker stops the model call instead of finishing stale work.
	agentCtx, abandon := context.WithCancel(ctx)
	defer abandon()
	hbCtx, stopHeartbeat := context.WithCancel(ctx)
	defer stopHeartbeat()
	go p.heartbeat(hbCtx, abandon, task)

	messages := []llm.Message{{Role: llm.RoleUser, Content: task.Prompt}}
	if task.ChildResults != "" {
		messages = append(messages, llm.Message{Role: llm.RoleUser, Content: "Ordered results from delegated subtasks: " + task.ChildResults})
	}
	step, err := p.turns(agentCtx, task, messages)
	if agentCtx.Err() != nil {
		_ = delivery.Nack(false, true)
		return
	}
	outcome := model.Outcome{
		TaskID: task.ID, RunID: task.RunID, Attempt: task.Attempt, WorkerID: p.WorkerID,
		Kind: model.OutcomeCompleted, Result: step.Result,
		Usage: model.Usage{PromptTokens: step.Usage.PromptTokens, CompletionTokens: step.Usage.CompletionTokens, CachedTokens: step.Usage.CachedTokens},
	}
	switch {
	case err != nil:
		p.logf("model task %s: %v", task.ID, err)
		outcome.Kind = model.OutcomeFailed
		outcome.Error = err.Error()
		outcome.Permanent = errors.Is(err, model.ErrNonDeterministic) || errors.Is(err, model.ErrPermanent)
	case (step.ToolCall != nil && step.ToolCall.Name == "spawn") || len(step.Children) > 0:
		outcome.Kind = model.OutcomeSpawned
		outcome.Children = step.Children
	case step.ToolCall != nil:
		outcome.Kind = model.OutcomeFailed
		outcome.Permanent = true
		outcome.Error = "unsupported tool: " + step.ToolCall.Name
	}
	if err := p.Publisher.PublishJSON(ctx, "results", outcome); err != nil {
		// Without a confirmed publish the task must stay unacked so it can be
		// retried rather than silently dropped.
		p.logf("publish result for task %s: %v", task.ID, err)
		_ = delivery.Nack(false, true)
		return
	}
	_ = delivery.Ack(false)
}

// heartbeat renews the task lease until the task finishes or ownership is
// lost. ErrFenced means the task was reclaimed or reassigned, so the model
// call is abandoned immediately.
func (p Processor) heartbeat(ctx context.Context, abandon context.CancelFunc, task *model.Task) {
	ticker := time.NewTicker(p.HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := p.Store.HeartbeatTask(ctx, task.ID, p.WorkerID, task.Attempt, p.Lease); errors.Is(err, model.ErrFenced) {
				abandon()
				return
			} else if err != nil {
				p.logf("heartbeat task %s: %v", task.ID, err)
			}
		}
	}
}

func (p Processor) logf(format string, args ...any) {
	if p.Logger != nil {
		p.Logger.Printf(format, args...)
	}
}
