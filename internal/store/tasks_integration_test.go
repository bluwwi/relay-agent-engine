package store

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"relay-agent-engine/internal/model"
	"strings"
	"testing"
	"time"
)

func integrationStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL integration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	admin, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := "phase5_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := Store{pool}
	migrations, err := filepath.Glob("../../migrations/*.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range migrations {
		sql, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	return &s, ctx
}
func TestThreeChildSpawnFanIn(t *testing.T) {
	s, ctx := integrationStore(t)
	pool := s.pool
	run, err := s.CreateRun(ctx, "delegate", 100)
	if err != nil {
		t.Fatal(err)
	}
	var root string
	if err = pool.QueryRow(ctx, "SELECT id::text FROM tasks WHERE run_id=$1", run.ID).Scan(&root); err != nil {
		t.Fatal(err)
	}
	claim := func(id string) *model.Task {
		t.Helper()
		task, err := s.ClaimTask(ctx, id, "worker", time.Minute)
		if err != nil || task == nil {
			t.Fatalf("claim %s: %v", id, err)
		}
		return task
	}
	limits := Limits{MaxDepth: 2, MaxChildren: 3, MaxTurns: 3, MaxAttempts: 2, Estimate: 10}
	apply := func(out model.Outcome, want bool) {
		t.Helper()
		ok, err := s.ApplyOutcome(ctx, out, limits)
		if err != nil || ok != want {
			t.Fatalf("apply %s: applied=%v err=%v", out.Kind, ok, err)
		}
	}
	outcome := func(task *model.Task) model.Outcome {
		return model.Outcome{TaskID: task.ID, RunID: run.ID, WorkerID: "worker", Attempt: task.Attempt, Kind: model.OutcomeCompleted, Result: task.Prompt, Usage: model.Usage{PromptTokens: 1}}
	}
	spawn := outcome(claim(root))
	spawn.Kind = model.OutcomeSpawned
	spawn.Children = []model.ChildSpec{{Prompt: "first", ModelTier: "flash"}, {Prompt: "second", ModelTier: "pro"}, {Prompt: "third", ModelTier: "flash"}}
	apply(spawn, true)
	apply(spawn, false)
	checkBudget := func(want int) {
		t.Helper()
		var got int
		if err := pool.QueryRow(ctx, "SELECT token_budget_remaining FROM runs WHERE id=$1", run.ID).Scan(&got); err != nil || got != want {
			t.Fatalf("budget=%d want %d err=%v", got, want, err)
		}
	}
	checkBudget(69)
	for i, index := range []int{2, 0, 1} {
		var id string
		if err := pool.QueryRow(ctx, "SELECT id::text FROM tasks WHERE parent_id=$1 AND child_index=$2", root, index).Scan(&id); err != nil {
			t.Fatal(err)
		}
		out := outcome(claim(id))
		apply(out, true)
		apply(out, false)
		if i < 2 {
			view, err := s.RunStatus(ctx, run.ID)
			if err != nil || view.Status != "active" || view.TaskStatus != "blocked" {
				t.Fatalf("premature completion: %+v %v", view, err)
			}
		}
	}
	var dispatches int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM outbox WHERE task_id=$1", root).Scan(&dispatches); err != nil || dispatches != 2 {
		t.Fatalf("root dispatches=%d err=%v", dispatches, err)
	}
	resumed := claim(root)
	var rounds [][]struct{ Result string }
	if err := json.Unmarshal([]byte(resumed.ChildResults), &rounds); err != nil || len(rounds) != 1 || len(rounds[0]) != 3 {
		t.Fatalf("results=%s err=%v", resumed.ChildResults, err)
	}
	for i, child := range rounds[0] {
		if child.Result != spawn.Children[i].Prompt {
			t.Fatalf("child %d result %q", i, child.Result)
		}
	}
	apply(spawn, false)
	apply(outcome(resumed), true)
	checkBudget(95)
	view, err := s.RunStatus(ctx, run.ID)
	if err != nil || view.Status != "completed" {
		t.Fatalf("final view=%+v err=%v", view, err)
	}
}
