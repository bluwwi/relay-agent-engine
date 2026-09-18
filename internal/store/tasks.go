package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"relay-agent-engine/internal/model"
)

var ErrTaskNotFound = errors.New("task not found")

func (s *Store) ClaimTask(ctx context.Context, taskID, workerID string, lease time.Duration) (*model.Task, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	task := new(model.Task)
	err = tx.QueryRow(ctx, `
		UPDATE tasks SET status = 'running', assigned_worker = $2,
			lease_expires_at = now() + $3 * interval '1 second', updated_at = now()
		WHERE id = $1 AND status = 'pending'
		RETURNING depth,id::text, run_id::text, prompt, model_tier, attempt, status, assigned_worker, lease_expires_at`,
		taskID, workerID, lease.Seconds()).Scan(&task.Depth, &task.ID, &task.RunID, &task.Prompt, &task.ModelTier, &task.Attempt, &task.Status, &task.AssignedTo, &task.LeaseExpiry)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if err := tx.QueryRow(ctx, `SELECT count(*),coalesce(jsonb_agg(result ORDER BY seq)::text,'') FROM task_events WHERE task_id=$1 AND kind='spawn' AND result IS NOT NULL`, taskID).Scan(&task.SpawnRounds, &task.ChildResults); err != nil {
		return nil, err
	}
	var seq int64
	if err := tx.QueryRow(ctx, `UPDATE runs SET next_seq = next_seq + 1 WHERE id = $1 RETURNING next_seq`, task.RunID).Scan(&seq); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(map[string]any{"task_id": task.ID, "worker_id": workerID, "attempt": task.Attempt})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO events (run_id, seq, type, payload) VALUES ($1, $2, 'task_started', $3)`, task.RunID, seq, payload); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return task, nil
}
func (s *Store) TaskStatus(ctx context.Context, taskID string) (model.TaskStatus, error) {
	var status model.TaskStatus
	err := s.pool.QueryRow(ctx, `SELECT status FROM tasks WHERE id = $1`, taskID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrTaskNotFound
	}
	return status, err
}

func (s *Store) HeartbeatTask(ctx context.Context, taskID, workerID string, attempt int, lease time.Duration) error {
	command, err := s.pool.Exec(ctx, `
		UPDATE tasks SET lease_expires_at = now() + $4 * interval '1 second', updated_at = now()
		WHERE id = $1 AND assigned_worker = $2 AND attempt = $3 AND status = 'running'`, taskID, workerID, attempt, lease.Seconds())
	if err != nil {
		return err
	}
	if command.RowsAffected() == 0 {
		return model.ErrFenced
	}
	return nil
}
