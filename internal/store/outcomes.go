package store

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"relay-agent-engine/internal/model"
)

type taskState struct {
	runID, tier, status, owner             string
	parent                                 *string
	base, attempt, depth, rounds, reserved int
}

func (s *Store) ApplyOutcome(ctx context.Context, out model.Outcome, l Limits) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var t taskState
	err = tx.QueryRow(ctx, `SELECT run_id::text,model_tier,status,coalesce(assigned_worker,''),parent_id::text,attempt,depth,reserved_tokens,replay_base FROM tasks WHERE id=$1 FOR UPDATE`, out.TaskID).Scan(&t.runID, &t.tier, &t.status, &t.owner, &t.parent, &t.attempt, &t.depth, &t.reserved, &t.base)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrTaskNotFound
	}
	if err != nil {
		return false, err
	}
	if t.status != "running" || t.owner != out.WorkerID || t.attempt != out.Attempt || t.runID != out.RunID {
		return false, nil
	}
	var available int
	err = tx.QueryRow(ctx, `UPDATE runs SET tokens_used=tokens_used+$2,token_budget_remaining=token_budget_remaining-$2 WHERE id=$1 RETURNING token_budget_remaining`, t.runID, out.Usage.Total()).Scan(&available)
	if err != nil {
		return false, err
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM task_events WHERE task_id=$1 AND kind='spawn'`, out.TaskID).Scan(&t.rounds); err != nil {
		return false, err
	}
	if out.Kind == model.OutcomeSpawned {
		if reason := l.rejectSpawn(out.Children, t.depth, t.rounds, available); reason != "" {
			out.Kind = model.OutcomeFailed
			out.Permanent = true
			out.Error = reason
		}
	}
	switch out.Kind {
	case model.OutcomeSpawned:
		err = spawnChildren(ctx, tx, out, t.depth, t.rounds, l.Estimate)
	case model.OutcomeCompleted, model.OutcomeFailed:
		if out.Kind == model.OutcomeFailed && !out.Permanent && t.attempt+1-t.rounds-t.base < l.MaxAttempts {
			_, err = tx.Exec(ctx, `UPDATE tasks SET status='pending',attempt=attempt+1,assigned_worker=NULL,lease_expires_at=NULL,error=$2,updated_at=now() WHERE id=$1`, out.TaskID, out.Error)
			if err == nil {
				err = enqueue(ctx, tx, out.TaskID, t.runID, t.tier)
			}
			if err == nil {
				err = recordEvent(ctx, tx, t.runID, "task_retried", map[string]any{"task_id": out.TaskID, "error": out.Error})
			}
		} else {
			err = finishTask(ctx, tx, t, out)
		}
	default:
		return false, fmt.Errorf("unknown outcome kind %q", out.Kind)
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}
func finishTask(ctx context.Context, tx pgx.Tx, t taskState, out model.Outcome) error {
	taskStatus, runStatus := "completed", "completed"
	if out.Kind == model.OutcomeFailed {
		taskStatus, runStatus = "dead", "failed"
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET status=$2,result=$3,error=NULLIF($4,''),reserved_tokens=0,assigned_worker=NULL,lease_expires_at=NULL,updated_at=now() WHERE id=$1`, out.TaskID, taskStatus, out.Result, out.Error); err != nil {
		return err
	}
	if err := recordEvent(ctx, tx, t.runID, "task_"+taskStatus, map[string]any{"task_id": out.TaskID, "attempt": out.Attempt}); err != nil {
		return err
	}
	if t.parent == nil {
		if _, err := tx.Exec(ctx, `UPDATE runs SET status=$2,completed_at=now() WHERE id=$1`, t.runID, runStatus); err != nil {
			return err
		}
		return recordEvent(ctx, tx, t.runID, "run_"+runStatus, map[string]string{"task_id": out.TaskID})
	}
	if _, err := tx.Exec(ctx, `UPDATE runs SET token_budget_remaining=token_budget_remaining+$2 WHERE id=$1`, t.runID, t.reserved); err != nil {
		return err
	}
	var pending int
	var tier string
	err := tx.QueryRow(ctx, `UPDATE tasks SET pending_children=pending_children-1,updated_at=now() WHERE id=$1 AND status='blocked' AND pending_children>0 RETURNING pending_children,model_tier`, *t.parent).Scan(&pending, &tier)
	if err != nil || pending > 0 {
		return err
	}
	return resumeParent(ctx, tx, *t.parent, t.runID, tier)
}
func resumeParent(ctx context.Context, tx pgx.Tx, id, runID, tier string) error {
	var err error
	if _, err = tx.Exec(ctx, `UPDATE task_events e SET result=(SELECT jsonb_agg(jsonb_build_object('prompt',prompt,'status',status,'result',result,'error',error) ORDER BY child_index) FROM tasks WHERE parent_id=e.task_id AND spawn_seq=e.seq) WHERE task_id=$1 AND kind='spawn' AND result IS NULL`, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE tasks SET status='pending',pending_children=0,updated_at=now(),attempt=attempt+1 WHERE id=$1`, id); err != nil {
		return err
	}
	if err = enqueue(ctx, tx, id, runID, tier); err != nil {
		return err
	}
	return recordEvent(ctx, tx, runID, "task_unblocked", map[string]string{"task_id": id})
}
