package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"relay-agent-engine/internal/llm"
	"relay-agent-engine/internal/model"
	"sync/atomic"
	"testing"
	"time"
)

func leasedRoot(t *testing.T, s *Store, ctx context.Context) *model.Task {
	t.Helper()
	run, err := s.CreateRun(ctx, "recover", 100)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err = s.pool.QueryRow(ctx, "SELECT id::text FROM tasks WHERE run_id=$1", run.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	task, err := s.ClaimTask(ctx, id, "first", time.Minute)
	if err != nil || task == nil {
		t.Fatalf("claim: %v", err)
	}
	return task
}
func TestJournalSurvivesTakeover(t *testing.T) {
	s, ctx := integrationStore(t)
	task := leasedRoot(t, s, ctx)
	calls := 0
	execute := func() (json.RawMessage, model.Usage, error) {
		calls++
		return json.RawMessage(`{"z":0,"a":1}`), model.Usage{PromptTokens: 9, CachedTokens: 3}, nil
	}
	step := func(tk *model.Task, request string) (json.RawMessage, error) {
		return s.Journal(ctx, tk, 0, model.KindModelCall, json.RawMessage(request), execute)
	}
	first, err := step(task, `{"b":1,"a":0}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.pool.Exec(ctx, "UPDATE tasks SET lease_expires_at=now()-interval '1 second' WHERE id=$1", task.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Recover(ctx, time.Hour, Limits{MaxAttempts: 3}); err != nil {
		t.Fatal(err)
	}
	if _, err = step(task, "{}"); !errors.Is(err, model.ErrFenced) {
		t.Fatalf("old owner: %v", err)
	}
	next, err := s.ClaimTask(ctx, task.ID, "second", time.Minute)
	if err != nil || next == nil {
		t.Fatalf("reclaim: %v", err)
	}
	saved, err := step(next, `{"a":0,"b":1}`)
	if err != nil || !bytes.Equal(saved, first) || calls != 1 {
		t.Fatalf("replay: %s %s calls=%d err=%v", saved, first, calls, err)
	}
	if _, err = step(next, "{}"); !errors.Is(err, model.ErrNonDeterministic) {
		t.Fatalf("changed input: %v", err)
	}
	var used int
	if err = s.pool.QueryRow(ctx, "SELECT tokens_used FROM runs WHERE id=$1", task.RunID).Scan(&used); err != nil || used != 9 {
		t.Fatalf("usage=%d %v", used, err)
	}
	out := model.Outcome{TaskID: task.ID, RunID: task.RunID, WorkerID: "first", Attempt: task.Attempt, Kind: model.OutcomeCompleted}
	if ok, err := s.ApplyOutcome(ctx, out, Limits{}); err != nil || ok {
		t.Fatalf("accepted stale outcome: %v %v", ok, err)
	}
	out.WorkerID = "second"
	out.Attempt = next.Attempt
	out.Kind = model.OutcomeFailed
	out.Permanent = true
	if ok, err := s.ApplyOutcome(ctx, out, Limits{}); err != nil || !ok {
		t.Fatalf("failure: %v %v", ok, err)
	}
	if err = s.ReplayTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.ReplayTask(ctx, task.ID); !errors.Is(err, ErrReplayConflict) {
		t.Fatalf("duplicate replay: %v", err)
	}
}
func TestConcurrentAndAbandonedEffects(t *testing.T) {
	s, ctx := integrationStore(t)
	task := leasedRoot(t, s, ctx)
	ledger := Effects{Store: s, Reclaim: time.Minute}
	call := llm.ToolCall{Name: "notify", Args: json.RawMessage(`{"message":"hello"}`)}
	var deliveries atomic.Int32
	exec := func() (json.RawMessage, error) {
		deliveries.Add(1)
		time.Sleep(25 * time.Millisecond)
		return json.RawMessage(`{"ok":true}`), nil
	}
	done := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := ledger.Effect(ctx, task, 1, call, false, exec); done <- err }()
	}
	for i := 0; i < 2; i++ {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	_, err := ledger.Effect(ctx, task, 2, call, false, func() (json.RawMessage, error) { deliveries.Add(1); return nil, fmt.Errorf("reply lost") })
	if !errors.Is(err, model.ErrPermanent) {
		t.Fatal(err)
	}
	if _, err = s.pool.Exec(ctx, "UPDATE tool_calls SET claimed_at=now()-interval '1 hour' WHERE task_id=$1", task.ID); err != nil {
		t.Fatal(err)
	}
	_, err = ledger.Effect(ctx, task, 2, call, false, exec)
	if !errors.Is(err, model.ErrPermanent) || deliveries.Load() != 2 {
		t.Fatalf("uncertain send repeated: count=%d err=%v", deliveries.Load(), err)
	}
}

func TestReplaceMissingDispatchAndRepairParent(t *testing.T) {
	s, ctx := integrationStore(t)
	task := leasedRoot(t, s, ctx)
	out := model.Outcome{TaskID: task.ID, RunID: task.RunID, WorkerID: task.AssignedTo, Attempt: task.Attempt, Kind: model.OutcomeSpawned, Children: []model.ChildSpec{{Prompt: "answer", ModelTier: "flash"}}}
	limits := Limits{MaxChildren: 2, MaxDepth: 2, MaxTurns: 3, Estimate: 1, MaxAttempts: 2}
	if ok, err := s.ApplyOutcome(ctx, out, limits); err != nil || !ok {
		t.Fatal(err)
	}
	var child string
	if err := s.pool.QueryRow(ctx, "SELECT id::text FROM tasks WHERE parent_id=$1", task.ID).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, "DELETE FROM outbox WHERE task_id=$1", child); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, "UPDATE tasks SET updated_at=now()-interval '1 hour' WHERE id=$1", child); err != nil {
		t.Fatal(err)
	}
	if err := s.Recover(ctx, time.Minute, limits); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM outbox WHERE task_id=$1", child).Scan(&count); err != nil || count != 1 {
		t.Fatalf("dispatches=%d %v", count, err)
	}
	if _, err := s.pool.Exec(ctx, "UPDATE tasks SET status='completed',result='answer' WHERE id=$1", child); err != nil {
		t.Fatal(err)
	}
	if err := s.Recover(ctx, time.Minute, limits); err != nil {
		t.Fatal(err)
	}
	next, err := s.ClaimTask(ctx, task.ID, "replacement", time.Minute)
	if err != nil || next == nil || next.ChildResults == "" {
		t.Fatalf("parent=%v err=%v", next, err)
	}
}
