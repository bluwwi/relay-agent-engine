package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"relay-agent-engine/internal/llm"
	"relay-agent-engine/internal/model"
)

type processorRecorder struct {
	mu     sync.Mutex
	events []string
}

func (r *processorRecorder) add(event string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

func (r *processorRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

type fakeProcessorStore struct {
	mu           sync.Mutex
	task         *model.Task
	claimErr     error
	status       model.TaskStatus
	statusErr    error
	heartbeatErr error

	claimCalls  int
	claimTaskID string
	claimWorker string
	claimLease  time.Duration
	statusCalls int
	statusTask  string
	heartbeats  int
}

func (s *fakeProcessorStore) ClaimTask(_ context.Context, taskID, workerID string, lease time.Duration) (*model.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.claimCalls++
	s.claimTaskID, s.claimWorker, s.claimLease = taskID, workerID, lease
	if s.claimErr != nil {
		return nil, s.claimErr
	}
	if s.task == nil {
		return nil, nil
	}
	copyTask := *s.task
	return &copyTask, nil
}

func (s *fakeProcessorStore) TaskStatus(_ context.Context, taskID string) (model.TaskStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statusCalls++
	s.statusTask = taskID
	return s.status, s.statusErr
}

func (s *fakeProcessorStore) HeartbeatTask(context.Context, string, string, int, time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heartbeats++
	return s.heartbeatErr
}

type fakeResultPublisher struct {
	mu      sync.Mutex
	err     error
	key     string
	outcome model.Outcome
	calls   int
	rec     *processorRecorder
}

func (p *fakeResultPublisher) PublishJSON(_ context.Context, key string, value any) error {
	p.mu.Lock()
	p.calls++
	p.key = key
	p.rec.add("publish:" + key)
	if p.err != nil {
		err := p.err
		p.mu.Unlock()
		return err
	}
	p.outcome = value.(model.Outcome)
	p.mu.Unlock()
	return nil
}

func (p *fakeResultPublisher) snapshot() (calls int, key string, outcome model.Outcome) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls, p.key, p.outcome
}

type fakeProcessorDelivery struct {
	mu           sync.Mutex
	body         []byte
	acked        bool
	nacked       bool
	nackRequeue  bool
	ackMultiple  bool
	nackMultiple bool
	rec          *processorRecorder
}

func (d *fakeProcessorDelivery) Ack(multiple bool) error {
	d.mu.Lock()
	d.acked, d.ackMultiple = true, multiple
	d.rec.add("ack")
	d.mu.Unlock()
	return nil
}

func (d *fakeProcessorDelivery) Nack(multiple, requeue bool) error {
	d.mu.Lock()
	d.nacked, d.nackMultiple, d.nackRequeue = true, multiple, requeue
	if requeue {
		d.rec.add("nack:requeue")
	} else {
		d.rec.add("nack:drop")
	}
	d.mu.Unlock()
	return nil
}

func (d *fakeProcessorDelivery) Body() []byte { return d.body }

type fakeProcessorModel struct {
	mu     sync.Mutex
	calls  int
	tier   string
	msgs   []llm.Message
	step   llm.Step
	err    error
	handle func(ctx context.Context) (llm.Step, error)
}

func (m *fakeProcessorModel) Step(ctx context.Context, tier string, messages []llm.Message, _ func(string)) (llm.Step, error) {
	m.mu.Lock()
	m.calls++
	m.tier = tier
	m.msgs = append([]llm.Message(nil), messages...)
	handle := m.handle
	m.mu.Unlock()
	if handle != nil {
		return handle(ctx)
	}
	return m.step, m.err
}

func (m *fakeProcessorModel) snapshot() (int, string, []llm.Message) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls, m.tier, append([]llm.Message(nil), m.msgs...)
}

func dispatchBody(t *testing.T, taskID string) []byte {
	t.Helper()
	body, err := json.Marshal(model.Dispatch{TaskID: taskID, RunID: "run-1", ModelTier: "pro"})
	if err != nil {
		t.Fatalf("marshal dispatch: %v", err)
	}
	return body
}

func TestProcessorPublishesOutcomeBeforeAck(t *testing.T) {
	rec := &processorRecorder{}
	store := &fakeProcessorStore{task: &model.Task{ID: "task-1", RunID: "run-1", Prompt: "hello", ModelTier: "pro", Attempt: 2}}
	publisher := &fakeResultPublisher{rec: rec}
	delivery := &fakeProcessorDelivery{body: dispatchBody(t, "task-1"), rec: rec}
	modelStub := &fakeProcessorModel{step: llm.Step{Result: "answer", Usage: llm.Usage{PromptTokens: 2, CompletionTokens: 3, CachedTokens: 1}}}
	var inFlight atomic.Int32
	processor := Processor{
		Store: store, Publisher: publisher, Model: modelStub, WorkerID: "worker-1",
		Lease: 30 * time.Second, HeartbeatInterval: time.Hour, InFlight: &inFlight,
	}

	processor.Handle(context.Background(), delivery)

	got := rec.snapshot()
	if strings.Join(got, ",") != "publish:results,ack" {
		t.Fatalf("events = %v; want publish before ack", got)
	}
	if !delivery.acked || delivery.nacked || delivery.ackMultiple {
		t.Fatalf("delivery acked=%v nacked=%v ackMultiple=%v", delivery.acked, delivery.nacked, delivery.ackMultiple)
	}
	calls, key, outcome := publisher.snapshot()
	if calls != 1 || key != "results" {
		t.Fatalf("publish calls=%d key=%q; want 1, results", calls, key)
	}
	if outcome.TaskID != "task-1" || outcome.RunID != "run-1" || outcome.Attempt != 2 || outcome.WorkerID != "worker-1" ||
		outcome.Kind != model.OutcomeCompleted || outcome.Result != "answer" || outcome.Usage.Total() != 6 ||
		outcome.Usage.PromptTokens != 2 || outcome.Usage.CompletionTokens != 3 || outcome.Usage.CachedTokens != 1 {
		t.Fatalf("outcome = %+v", outcome)
	}
	modelCalls, tier, msgs := modelStub.snapshot()
	if modelCalls != 1 || tier != "pro" || len(msgs) != 1 || msgs[0].Role != llm.RoleUser || msgs[0].Content != "hello" {
		t.Fatalf("model got calls=%d tier=%q msgs=%+v", modelCalls, tier, msgs)
	}
	if store.claimCalls != 1 || store.claimTaskID != "task-1" || store.claimWorker != "worker-1" || store.claimLease != 30*time.Second {
		t.Fatalf("claim got calls=%d task=%q worker=%q lease=%v", store.claimCalls, store.claimTaskID, store.claimWorker, store.claimLease)
	}
	if inFlight.Load() != 0 {
		t.Fatalf("inFlight = %d; want 0", inFlight.Load())
	}
}

func TestProcessorRejectsMalformedDispatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		body []byte
	}{
		{"invalid json", []byte("not json")},
		{"missing task id", []byte(`{"run_id":"run-1"}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &processorRecorder{}
			store := &fakeProcessorStore{}
			publisher := &fakeResultPublisher{rec: rec}
			delivery := &fakeProcessorDelivery{body: tc.body, rec: rec}
			var inFlight atomic.Int32
			processor := Processor{Store: store, Publisher: publisher, Model: &fakeProcessorModel{}, WorkerID: "worker-1", Lease: time.Minute, HeartbeatInterval: time.Hour, InFlight: &inFlight}

			processor.Handle(context.Background(), delivery)

			if !delivery.nacked || delivery.acked || delivery.nackRequeue || delivery.nackMultiple {
				t.Fatalf("delivery acked=%v nacked=%v requeue=%v multiple=%v", delivery.acked, delivery.nacked, delivery.nackRequeue, delivery.nackMultiple)
			}
			if store.claimCalls != 0 {
				t.Fatalf("claim calls = %d; want 0", store.claimCalls)
			}
			if calls, _, _ := publisher.snapshot(); calls != 0 {
				t.Fatalf("publish calls = %d; want 0", calls)
			}
		})
	}
}

func TestProcessorClaimErrorRequeues(t *testing.T) {
	rec := &processorRecorder{}
	store := &fakeProcessorStore{claimErr: errors.New("database down")}
	publisher := &fakeResultPublisher{rec: rec}
	delivery := &fakeProcessorDelivery{body: dispatchBody(t, "task-1"), rec: rec}
	model := &fakeProcessorModel{}
	var inFlight atomic.Int32
	var logs bytes.Buffer
	processor := Processor{Store: store, Publisher: publisher, Model: model, WorkerID: "worker-1", Lease: time.Minute, HeartbeatInterval: time.Hour, InFlight: &inFlight, Logger: log.New(&logs, "", 0)}

	processor.Handle(context.Background(), delivery)

	if !delivery.nacked || delivery.acked || !delivery.nackRequeue {
		t.Fatalf("delivery acked=%v nacked=%v requeue=%v; want requeue nack", delivery.acked, delivery.nacked, delivery.nackRequeue)
	}
	if calls, _, _ := model.snapshot(); calls != 0 {
		t.Fatalf("model calls = %d; want 0", calls)
	}
	if calls, _, _ := publisher.snapshot(); calls != 0 {
		t.Fatalf("publish calls = %d; want 0", calls)
	}
	if !strings.Contains(logs.String(), "claim task task-1") {
		t.Fatalf("log = %q; want claim error", logs.String())
	}
}

func TestProcessorUnclaimedTaskBranches(t *testing.T) {
	cases := []struct {
		name        string
		status      model.TaskStatus
		statusErr   error
		wantAck     bool
		wantNack    bool
		wantRequeue bool
	}{
		{"already completed is dropped", model.StatusCompleted, nil, false, true, false},
		{"already dead is dropped", model.StatusDead, nil, false, true, false},
		{"still owned elsewhere is acked", model.StatusRunning, nil, true, false, false},
		{"unknown status is acked", model.StatusPending, nil, true, false, false},
		{"status lookup failure is acked", "", errors.New("db down"), true, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &processorRecorder{}
			store := &fakeProcessorStore{status: tc.status, statusErr: tc.statusErr}
			publisher := &fakeResultPublisher{rec: rec}
			delivery := &fakeProcessorDelivery{body: dispatchBody(t, "task-1"), rec: rec}
			model := &fakeProcessorModel{}
			var inFlight atomic.Int32
			processor := Processor{Store: store, Publisher: publisher, Model: model, WorkerID: "worker-1", Lease: time.Minute, HeartbeatInterval: time.Hour, InFlight: &inFlight}

			processor.Handle(context.Background(), delivery)

			if delivery.acked != tc.wantAck || delivery.nacked != tc.wantNack || delivery.nackRequeue != tc.wantRequeue {
				t.Fatalf("acked=%v nacked=%v requeue=%v; want ack=%v nack=%v requeue=%v",
					delivery.acked, delivery.nacked, delivery.nackRequeue, tc.wantAck, tc.wantNack, tc.wantRequeue)
			}
			if store.statusCalls != 1 || store.statusTask != "task-1" {
				t.Fatalf("status calls=%d task=%q; want 1, task-1", store.statusCalls, store.statusTask)
			}
			if calls, _, _ := model.snapshot(); calls != 0 {
				t.Fatalf("model calls = %d; want 0", calls)
			}
			if calls, _, _ := publisher.snapshot(); calls != 0 {
				t.Fatalf("publish calls = %d; want 0", calls)
			}
			if inFlight.Load() != 0 {
				t.Fatalf("inFlight = %d; want 0", inFlight.Load())
			}
		})
	}
}

func TestProcessorModelErrorRequeues(t *testing.T) {
	rec := &processorRecorder{}
	store := &fakeProcessorStore{task: &model.Task{ID: "task-1", RunID: "run-1", Prompt: "hello", ModelTier: "pro"}}
	publisher := &fakeResultPublisher{rec: rec}
	delivery := &fakeProcessorDelivery{body: dispatchBody(t, "task-1"), rec: rec}
	model := &fakeProcessorModel{err: errors.New("model exploded")}
	var inFlight atomic.Int32
	var logs bytes.Buffer
	processor := Processor{Store: store, Publisher: publisher, Model: model, WorkerID: "worker-1", Lease: time.Minute, HeartbeatInterval: time.Hour, InFlight: &inFlight, Logger: log.New(&logs, "", 0)}

	processor.Handle(context.Background(), delivery)

	if !delivery.nacked || delivery.acked || !delivery.nackRequeue {
		t.Fatalf("delivery acked=%v nacked=%v requeue=%v; want requeue nack", delivery.acked, delivery.nacked, delivery.nackRequeue)
	}
	if calls, _, _ := publisher.snapshot(); calls != 0 {
		t.Fatalf("publish calls = %d; want 0", calls)
	}
	if inFlight.Load() != 0 {
		t.Fatalf("inFlight = %d; want 0", inFlight.Load())
	}
	if !strings.Contains(logs.String(), "model task task-1") {
		t.Fatalf("log = %q; want model error", logs.String())
	}
}

func TestProcessorPublishErrorRequeues(t *testing.T) {
	rec := &processorRecorder{}
	store := &fakeProcessorStore{task: &model.Task{ID: "task-1", RunID: "run-1", Prompt: "hello", ModelTier: "pro"}}
	publisher := &fakeResultPublisher{err: errors.New("broker down"), rec: rec}
	delivery := &fakeProcessorDelivery{body: dispatchBody(t, "task-1"), rec: rec}
	model := &fakeProcessorModel{step: llm.Step{Result: "answer"}}
	var inFlight atomic.Int32
	var logs bytes.Buffer
	processor := Processor{Store: store, Publisher: publisher, Model: model, WorkerID: "worker-1", Lease: time.Minute, HeartbeatInterval: time.Hour, InFlight: &inFlight, Logger: log.New(&logs, "", 0)}

	processor.Handle(context.Background(), delivery)

	if !delivery.nacked || delivery.acked || !delivery.nackRequeue {
		t.Fatalf("delivery acked=%v nacked=%v requeue=%v; want requeue nack", delivery.acked, delivery.nacked, delivery.nackRequeue)
	}
	if got := rec.snapshot(); strings.Join(got, ",") != "publish:results,nack:requeue" {
		t.Fatalf("events = %v; want publish then requeue nack", got)
	}
	if inFlight.Load() != 0 {
		t.Fatalf("inFlight = %d; want 0", inFlight.Load())
	}
	if !strings.Contains(logs.String(), "publish result for task task-1") {
		t.Fatalf("log = %q; want publish error", logs.String())
	}
}

func TestProcessorHeartbeatFenceAbandonsModelCall(t *testing.T) {
	rec := &processorRecorder{}
	store := &fakeProcessorStore{
		task:         &model.Task{ID: "task-1", RunID: "run-1", Prompt: "hello", ModelTier: "pro"},
		heartbeatErr: model.ErrFenced,
	}
	publisher := &fakeResultPublisher{rec: rec}
	delivery := &fakeProcessorDelivery{body: dispatchBody(t, "task-1"), rec: rec}
	started := make(chan struct{})
	model := &fakeProcessorModel{handle: func(ctx context.Context) (llm.Step, error) {
		close(started)
		<-ctx.Done()
		return llm.Step{}, ctx.Err()
	}}
	var inFlight atomic.Int32
	processor := Processor{
		Store: store, Publisher: publisher, Model: model, WorkerID: "worker-1",
		Lease: time.Minute, HeartbeatInterval: 5 * time.Millisecond, InFlight: &inFlight,
	}

	done := make(chan struct{})
	go func() {
		processor.Handle(context.Background(), delivery)
		close(done)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("model call never started")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Handle did not return after lease was fenced")
	}

	if !delivery.nacked || delivery.acked || !delivery.nackRequeue {
		t.Fatalf("delivery acked=%v nacked=%v requeue=%v; want requeue nack", delivery.acked, delivery.nacked, delivery.nackRequeue)
	}
	if calls, _, _ := publisher.snapshot(); calls != 0 {
		t.Fatalf("publish calls = %d; want 0", calls)
	}
	if inFlight.Load() != 0 {
		t.Fatalf("inFlight = %d; want 0", inFlight.Load())
	}
	store.mu.Lock()
	heartbeats := store.heartbeats
	store.mu.Unlock()
	if heartbeats == 0 {
		t.Fatal("heartbeat was never called")
	}
}

func TestProcessorSlotFullRespectsCancellation(t *testing.T) {
	rec := &processorRecorder{}
	store := &fakeProcessorStore{}
	publisher := &fakeResultPublisher{rec: rec}
	delivery := &fakeProcessorDelivery{body: dispatchBody(t, "task-1"), rec: rec}
	var inFlight atomic.Int32
	slot := make(chan struct{}, 1)
	slot <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	processor := Processor{Store: store, Publisher: publisher, Model: &fakeProcessorModel{}, WorkerID: "worker-1", Lease: time.Minute, HeartbeatInterval: time.Hour, InFlight: &inFlight, Slot: slot}

	processor.Handle(ctx, delivery)

	if delivery.acked || delivery.nacked {
		t.Fatalf("delivery acked=%v nacked=%v; want untouched", delivery.acked, delivery.nacked)
	}
	if store.claimCalls != 0 {
		t.Fatalf("claim calls = %d; want 0", store.claimCalls)
	}
	if len(slot) != 1 {
		t.Fatalf("slot len = %d; want 1 (slot not released by caller that never acquired)", len(slot))
	}
}
