package store

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"relay-agent-engine/internal/model"
	"time"
)

// Recover processes one locked task at a time, so independent coordinators can share a sweep.
func (s *Store) Recover(ctx context.Context, stale time.Duration, limit Limits) error {
	for i := 0; i < 100; i++ {
		found, err := s.recoverOne(ctx, stale, limit)
		if err != nil || !found {
			return err
		}
	}
	return nil
}
func (s *Store) recoverOne(ctx context.Context, stale time.Duration, l Limits) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var id string
	var t taskState
	err = tx.QueryRow(ctx, `SELECT id::text,run_id::text,parent_id::text,model_tier,status,attempt,reserved_tokens,replay_base,
 (SELECT count(*) FROM task_events WHERE task_id=t.id AND kind='spawn') FROM tasks t WHERE
 (status='running' AND lease_expires_at<now()) OR
 (status='pending' AND updated_at<now()-$1*interval '1 second' AND NOT EXISTS(SELECT 1 FROM outbox WHERE task_id=t.id)) OR
 (status='blocked' AND EXISTS(SELECT 1 FROM tasks WHERE parent_id=t.id) AND NOT EXISTS(SELECT 1 FROM tasks WHERE parent_id=t.id AND status NOT IN ('completed','dead')))
 ORDER BY updated_at LIMIT 1 FOR UPDATE OF t SKIP LOCKED`, stale.Seconds()).Scan(&id, &t.runID, &t.parent, &t.tier, &t.status, &t.attempt, &t.reserved, &t.base, &t.rounds)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch {
	case t.status == "blocked":
		err = resumeParent(ctx, tx, id, t.runID, t.tier)
	case t.status == "running" && t.attempt+1-t.rounds-t.base >= l.MaxAttempts:
		err = finishTask(ctx, tx, t, model.Outcome{TaskID: id, RunID: t.runID, Attempt: t.attempt, Kind: model.OutcomeFailed, Error: "lease expired at attempt limit"})
	default:
		_, err = tx.Exec(ctx, `UPDATE tasks SET status='pending',attempt=attempt+CASE WHEN status='running' THEN 1 ELSE 0 END,assigned_worker=NULL,lease_expires_at=NULL,updated_at=now() WHERE id=$1`, id)
		if err == nil {
			err = enqueue(ctx, tx, id, t.runID, t.tier)
		}
		if err == nil {
			err = recordEvent(ctx, tx, t.runID, "task_requeued", map[string]string{"task_id": id, "previous_status": t.status})
		}
	}
	if err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}
