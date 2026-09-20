package store

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
)

var ErrReplayConflict = errors.New("task is ineligible for replay")

func (s *Store) ReplayTask(ctx context.Context, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var run, tier, status string
	var root bool
	err = tx.QueryRow(ctx, `SELECT run_id::text,model_tier,status,parent_id IS NULL FROM tasks WHERE id=$1 FOR UPDATE`, id).Scan(&run, &tier, &status, &root)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTaskNotFound
	}
	if err != nil {
		return err
	}
	if !root || status != "dead" {
		return ErrReplayConflict
	}
	// Keep previous spawn rounds and completed effect receipts. An uncertain
	// external delivery needs reconciliation before an operator can rerun it.
	var uncertain bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tool_calls WHERE task_id=$1 AND result IS NULL)`, id).Scan(&uncertain); err != nil {
		return err
	}
	if uncertain {
		return ErrReplayConflict
	}
	if _, err = tx.Exec(ctx, `DELETE FROM task_steps WHERE task_id=$1 AND round=(SELECT count(*) FROM task_events WHERE task_id=$1 AND kind='spawn')`, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE tasks SET status='pending',attempt=attempt+1,replay_base=attempt+1-(SELECT count(*) FROM task_events WHERE task_id=$1 AND kind='spawn'),result=NULL,error=NULL,assigned_worker=NULL,lease_expires_at=NULL,updated_at=now() WHERE id=$1`, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE runs SET status='active',completed_at=NULL WHERE id=$1`, run); err != nil {
		return err
	}
	if err = enqueue(ctx, tx, id, run, tier); err != nil {
		return err
	}
	if err = recordEvent(ctx, tx, run, "task_replayed", map[string]string{"task_id": id}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
