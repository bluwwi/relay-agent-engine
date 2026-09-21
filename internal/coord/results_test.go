package coord

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"relay-agent-engine/internal/model"
	"relay-agent-engine/internal/store"
)

type fakeCompletionApplier struct {
	applied bool
	err     error
	calls   int
	got     model.Outcome
}

func (f *fakeCompletionApplier) ApplyOutcome(_ context.Context, outcome model.Outcome, _ store.Limits) (bool, error) {
	f.calls++
	f.got = outcome
	return f.applied, f.err
}

type fakeResultDelivery struct {
	body         []byte
	acked        bool
	nacked       bool
	nackRequeue  bool
	nackMultiple bool
	ackMultiple  bool
}

func (d *fakeResultDelivery) Ack(multiple bool) error {
	d.acked, d.ackMultiple = true, multiple
	return nil
}

func (d *fakeResultDelivery) Nack(multiple, requeue bool) error {
	d.nacked, d.nackMultiple, d.nackRequeue = true, multiple, requeue
	return nil
}

func (d *fakeResultDelivery) Body() []byte { return d.body }

func TestResultApplierAppliesAndAcknowledges(t *testing.T) {
	applier := &fakeCompletionApplier{applied: true}
	delivery := &fakeResultDelivery{body: []byte(`{"task_id":"task-1","run_id":"run-1","attempt":2,"worker_id":"w1","kind":"completed","result":"answer","usage":{"prompt_tokens":3,"completion_tokens":4,"cached_tokens":1}}`)}
	var logs bytes.Buffer
	ResultApplier{Store: applier, Logger: log.New(&logs, "", 0)}.Apply(context.Background(), delivery)

	if !delivery.acked || delivery.nacked {
		t.Fatalf("acked=%v nacked=%v; want ack only", delivery.acked, delivery.nacked)
	}
	if delivery.ackMultiple {
		t.Fatal("Ack called with multiple=true; want single-message ack")
	}
	if applier.calls != 1 {
		t.Fatalf("store calls = %d; want 1", applier.calls)
	}
	if applier.got.TaskID != "task-1" || applier.got.Attempt != 2 || applier.got.Result != "answer" || applier.got.Usage.Total() != 7 {
		t.Fatalf("outcome = %+v", applier.got)
	}
	if logs.Len() != 0 {
		t.Fatalf("unexpected logs: %q", logs.String())
	}
}

func TestResultApplierAcknowledgesFencedOutcome(t *testing.T) {
	applier := &fakeCompletionApplier{applied: false}
	delivery := &fakeResultDelivery{body: []byte(`{"task_id":"task-1","kind":"completed"}`)}
	var logs bytes.Buffer
	ResultApplier{Store: applier, Logger: log.New(&logs, "", 0)}.Apply(context.Background(), delivery)

	if !delivery.acked || delivery.nacked {
		t.Fatalf("acked=%v nacked=%v; want ack only", delivery.acked, delivery.nacked)
	}
	if !strings.Contains(logs.String(), "fenced outcome for task task-1") {
		t.Fatalf("log = %q; want fenced message", logs.String())
	}
}

func TestResultApplierDeadLettersPoisonOutcome(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		err       error
		wantCalls int
	}{
		{"missing task", `{"task_id":"missing","kind":"completed"}`, store.ErrTaskNotFound, 1},
		{"malformed json", `not json`, errors.New("unused"), 0},
		{"unknown kind", `{"task_id":"task-1","kind":"exploded"}`, errors.New("unused"), 0},
		{"missing task id", `{"kind":"completed"}`, errors.New("unused"), 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			applier := &fakeCompletionApplier{err: tc.err}
			delivery := &fakeResultDelivery{body: []byte(tc.body)}
			ResultApplier{Store: applier}.Apply(context.Background(), delivery)

			if !delivery.nacked || delivery.acked {
				t.Fatalf("acked=%v nacked=%v; want nack only", delivery.acked, delivery.nacked)
			}
			if delivery.nackRequeue {
				t.Fatal("poison outcome requeued; want dead-lettered without requeue")
			}
			if delivery.nackMultiple {
				t.Fatal("Nack called with multiple=true; want single-message nack")
			}
			// Malformed/unknown payloads must be rejected before touching storage.
			if applier.calls != tc.wantCalls {
				t.Fatalf("store calls = %d; want %d", applier.calls, tc.wantCalls)
			}
		})
	}
}

func TestResultApplierRequeuesTransientStoreError(t *testing.T) {
	applier := &fakeCompletionApplier{err: errors.New("database down")}
	delivery := &fakeResultDelivery{body: []byte(`{"task_id":"task-1","kind":"completed"}`)}
	var logs bytes.Buffer
	ResultApplier{Store: applier, Logger: log.New(&logs, "", 0)}.Apply(context.Background(), delivery)

	if !delivery.nacked || delivery.acked {
		t.Fatalf("acked=%v nacked=%v; want nack only", delivery.acked, delivery.nacked)
	}
	if !delivery.nackRequeue {
		t.Fatal("transient storage error not requeued")
	}
	if !strings.Contains(logs.String(), "apply outcome for task task-1") {
		t.Fatalf("log = %q; want apply error", logs.String())
	}
}
