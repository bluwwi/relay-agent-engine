package store

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"relay-agent-engine/internal/model"
)

// lockOwner serializes journal and ledger writes with lease takeover.
func lockOwner(ctx context.Context, tx pgx.Tx, t *model.Task) error {
	var active bool
	err := tx.QueryRow(ctx, `SELECT status='running' AND assigned_worker=$2 AND attempt=$3 AND lease_expires_at>now() FROM tasks WHERE id=$1 FOR UPDATE`, t.ID, t.AssignedTo, t.Attempt).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !active {
		return model.ErrFenced
	}
	return err
}
func (s *Store) Journal(ctx context.Context, t *model.Task, seq int, kind model.Kind, request json.RawMessage, execute func() (json.RawMessage, model.Usage, error)) (json.RawMessage, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = lockOwner(ctx, tx, t); err != nil {
		return nil, err
	}
	var result json.RawMessage
	err = tx.QueryRow(ctx, `INSERT INTO task_steps(task_id,round,seq,kind,request,request_hash)
 VALUES($1,$2,$3,$4,$5::jsonb,encode(sha256(convert_to($5::jsonb::text,'UTF8')),'hex'))
 ON CONFLICT(task_id,round,seq) DO UPDATE SET kind=excluded.kind WHERE task_steps.kind=excluded.kind AND task_steps.request_hash=excluded.request_hash
 RETURNING result`, t.ID, t.SpawnRounds, seq, kind, request).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, model.ErrNonDeterministic
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	if result != nil {
		return result, nil
	}
	raw, usage, err := execute()
	if err != nil {
		return nil, err
	}
	finish, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer finish.Rollback(ctx)
	if err = lockOwner(ctx, finish, t); err != nil {
		return nil, err
	}
	err = finish.QueryRow(ctx, `UPDATE task_steps SET result=$4 WHERE task_id=$1 AND round=$2 AND seq=$3 AND result IS NULL RETURNING result`, t.ID, t.SpawnRounds, seq, raw).Scan(&result)
	if err != nil {
		return nil, err
	}
	if usage.Total() != 0 {
		if _, err = finish.Exec(ctx, `UPDATE runs SET tokens_used=tokens_used+$2,token_budget_remaining=token_budget_remaining-$2 WHERE id=$1`, t.RunID, usage.Total()); err != nil {
			return nil, err
		}
	}
	return result, finish.Commit(ctx)
}
