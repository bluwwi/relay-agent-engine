package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"relay-agent-engine/internal/llm"
	"relay-agent-engine/internal/model"
	"relay-agent-engine/internal/tools"
	"time"
)

type Effects struct {
	Store   *Store
	Reclaim time.Duration
}

func (e Effects) Effect(ctx context.Context, t *model.Task, seq int, call llm.ToolCall, repeatable bool, execute func() (json.RawMessage, error)) (json.RawMessage, error) {
	owner := uuid.NewString()
	for {
		key, saved, wait, err := e.claim(ctx, t, seq, call, owner, repeatable)
		if err != nil {
			return nil, err
		}
		if saved != nil {
			return saved, nil
		}
		if wait {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(100 * time.Millisecond):
				continue
			}
		}
		raw, err := execute()
		if err != nil {
			if errors.Is(err, tools.ErrBeforeSend) {
				_, releaseErr := e.Store.pool.Exec(ctx, "DELETE FROM tool_calls WHERE idem_key=$1 AND claimed_by=$2 AND result IS NULL", key, owner)
				if releaseErr != nil {
					return nil, releaseErr
				}
				return nil, err
			}
			if !repeatable {
				return nil, fmt.Errorf("%w: notification delivery uncertain: %v", model.ErrPermanent, err)
			}
			return nil, err
		}
		tx, err := e.Store.pool.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback(ctx)
		if err = lockOwner(ctx, tx, t); err != nil {
			return nil, err
		}
		err = tx.QueryRow(ctx, `UPDATE tool_calls SET result=$3 WHERE idem_key=$1 AND claimed_by=$2 AND result IS NULL RETURNING result`, key, owner, raw).Scan(&saved)
		if err != nil {
			return nil, err
		}
		return saved, tx.Commit(ctx)
	}
}
func (e Effects) claim(ctx context.Context, t *model.Task, seq int, call llm.ToolCall, owner string, repeatable bool) (string, json.RawMessage, bool, error) {
	tx, err := e.Store.pool.Begin(ctx)
	if err != nil {
		return "", nil, false, err
	}
	defer tx.Rollback(ctx)
	if err = lockOwner(ctx, tx, t); err != nil {
		return "", nil, false, err
	}
	var hash string
	if err = tx.QueryRow(ctx, `SELECT encode(sha256(convert_to($1::jsonb::text,'UTF8')),'hex')`, call.Args).Scan(&hash); err != nil {
		return "", nil, false, err
	}
	key := fmt.Sprintf("%s/%s/%d/%d/%s/%s", t.RunID, t.ID, t.SpawnRounds, seq, call.Name, hash)
	_, err = tx.Exec(ctx, `INSERT INTO tool_calls(idem_key,run_id,task_id,step_seq,tool_name,args_hash,claimed_by) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`, key, t.RunID, t.ID, seq, call.Name, hash, owner)
	if err != nil {
		return "", nil, false, err
	}
	var current string
	var stale bool
	var saved json.RawMessage
	err = tx.QueryRow(ctx, `SELECT claimed_by,claimed_at <=now()-$2*interval '1 second',result FROM tool_calls WHERE idem_key=$1 FOR UPDATE`, key, e.Reclaim.Seconds()).Scan(&current, &stale, &saved)
	if err != nil {
		return "", nil, false, err
	}
	wait := false
	if saved == nil && current != owner {
		switch {
		case !stale:
			wait = true
		case !repeatable:
			return "", nil, false, fmt.Errorf("%w: abandoned %s claim has uncertain delivery", model.ErrPermanent, call.Name)
		default:
			_, err = tx.Exec(ctx, "UPDATE tool_calls SET claimed_by=$2,claimed_at=now() WHERE idem_key=$1", key, owner)
			if err != nil {
				return "", nil, false, err
			}
		}
	}
	return key, saved, wait, tx.Commit(ctx)
}
