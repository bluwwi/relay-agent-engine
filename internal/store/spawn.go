package store

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"relay-agent-engine/internal/model"
	"strings"
)

type Limits struct{ MaxDepth, MaxChildren, MaxTurns, MaxAttempts, Estimate int }

func (l Limits) rejectSpawn(children []model.ChildSpec, depth, rounds, available int) string {
	switch {
	case len(children) == 0:
		return "spawn requires children"
	case len(children) > l.MaxChildren:
		return "child count limit exceeded"
	case depth >= l.MaxDepth:
		return "depth limit exceeded"
	case rounds+1 >= l.MaxTurns:
		return "turn limit exceeded"
	case l.Estimate <= 0 || available/l.Estimate < len(children):
		return "insufficient token budget"
	}
	for _, c := range children {
		if strings.TrimSpace(c.Prompt) == "" || (c.ModelTier != "flash" && c.ModelTier != "pro") {
			return "invalid child prompt or model tier"
		}
	}
	return ""
}
func enqueue(ctx context.Context, tx pgx.Tx, id, runID, tier string) error {
	payload, err := json.Marshal(model.Dispatch{TaskID: id, RunID: runID, ModelTier: tier})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox (routing_key,task_id,payload) VALUES ($1,$2,$3)`, "tasks."+tier, id, payload)
	return err
}
func recordEvent(ctx context.Context, tx pgx.Tx, runID, kind string, details any) error {
	payload, err := json.Marshal(details)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `WITH advanced AS (UPDATE runs SET next_seq=next_seq+1 WHERE id=$1 RETURNING id,next_seq)
 INSERT INTO events(run_id,seq,type,payload) SELECT id,next_seq,$2,$3 FROM advanced`, runID, kind, payload)
	return err
}

// Caller holds the run and parent locks throughout reservation and dispatch.
func spawnChildren(ctx context.Context, tx pgx.Tx, out model.Outcome, depth, round, estimate int) error {
	request, err := json.Marshal(out.Children)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO task_events(task_id,seq,kind,request_hash,request) VALUES($1,$2,'spawn',$3,$4)`, out.TaskID, round, fmt.Sprintf("%x", sha256.Sum256(request)), request); err != nil {
		return err
	}
	for i, c := range out.Children {
		id := uuid.NewString()
		if _, err = tx.Exec(ctx, `INSERT INTO tasks(id,run_id,parent_id,spawn_seq,child_index,prompt,depth,model_tier,reserved_tokens) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, out.RunID, out.TaskID, round, i, c.Prompt, depth+1, c.ModelTier, estimate); err != nil {
			return err
		}
		if err = enqueue(ctx, tx, id, out.RunID, c.ModelTier); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE runs SET token_budget_remaining=token_budget_remaining-$2 WHERE id=$1`, out.RunID, len(out.Children)*estimate); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE tasks SET status='blocked',pending_children=$2,assigned_worker=NULL,lease_expires_at=NULL,updated_at=now() WHERE id=$1`, out.TaskID, len(out.Children)); err != nil {
		return err
	}
	return recordEvent(ctx, tx, out.RunID, "task_spawned", map[string]any{"task_id": out.TaskID, "children": len(out.Children), "spawn_seq": round})
}
