package coord

import (
	"context"
	"encoding/json"
	"errors"
	"log"

	"relay-agent-engine/internal/model"
	"relay-agent-engine/internal/store"
)

// CompletionApplier is the storage operation the result consumer needs. The
// store decides atomically whether an outcome belongs to the current attempt.
type CompletionApplier interface {
	ApplyOutcome(context.Context, model.Outcome, store.Limits) (bool, error)
}

// Delivery is the acknowledgement surface shared by the real broker delivery
// and test fakes.
type Delivery interface {
	Ack(bool) error
	Nack(bool, bool) error
	Body() []byte
}

// ResultApplier consumes worker outcomes from the results queue and records
// them in Postgres.
type ResultApplier struct {
	Limits store.Limits
	Store  CompletionApplier
	Logger *log.Logger
}

// Apply handles one results-queue delivery. Messages that can never succeed
// (bad JSON, unknown kind, missing task) are dead-lettered with no requeue;
// temporary storage failures are requeued; and valid outcomes for a stale
// attempt are acknowledged and ignored because the task already moved on.
func (a ResultApplier) Apply(ctx context.Context, delivery Delivery) {
	var outcome model.Outcome
	if err := json.Unmarshal(delivery.Body(), &outcome); err != nil || (outcome.Kind != model.OutcomeCompleted && outcome.Kind != model.OutcomeFailed && outcome.Kind != model.OutcomeSpawned) || outcome.TaskID == "" {
		_ = delivery.Nack(false, false)
		return
	}
	applied, err := a.Store.ApplyOutcome(ctx, outcome, a.Limits)
	if errors.Is(err, store.ErrTaskNotFound) {
		// Poison outcome: the task never existed, so redelivery cannot help.
		_ = delivery.Nack(false, false)
		return
	}
	if err != nil {
		// Transient storage failure: keep the message so it can be retried.
		a.logf("apply outcome for task %s: %v", outcome.TaskID, err)
		_ = delivery.Nack(false, true)
		return
	}
	if !applied {
		// Already completed or fenced by a newer attempt: ack so the stale
		// duplicate does not loop forever.
		a.logf("fenced outcome for task %s", outcome.TaskID)
	}
	_ = delivery.Ack(false)
}

func (a ResultApplier) logf(format string, args ...any) {
	if a.Logger != nil {
		a.Logger.Printf(format, args...)
	}
}
