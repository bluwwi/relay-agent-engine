package store

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
)

func (s *Store) RecentRuns(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	err := s.pool.QueryRow(ctx, `SELECT coalesce(jsonb_agg(to_jsonb(r) ORDER BY submitted_at DESC,id),'[]') FROM (SELECT id,goal,status,submitted_at FROM runs ORDER BY submitted_at DESC,id LIMIT 100) r`).Scan(&raw)
	return raw, err
}
func (s *Store) InspectRun(ctx context.Context, id string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := s.pool.QueryRow(ctx, `SELECT jsonb_build_object('id',r.id,'goal',r.goal,'status',r.status,'tokens',r.tokens_used,
 'tasks',coalesce((SELECT jsonb_agg(to_jsonb(t) ORDER BY depth,created_at,child_index) FROM (SELECT id,parent_id,child_index,depth,prompt,status,model_tier,attempt,assigned_worker,result,error,created_at FROM tasks WHERE run_id=r.id)t),'[]'),
 'events',coalesce((SELECT jsonb_agg(to_jsonb(e) ORDER BY seq DESC) FROM (SELECT seq,type,payload,created_at FROM events WHERE run_id=r.id ORDER BY seq DESC LIMIT 200)e),'[]'),
 'effects',coalesce((SELECT jsonb_agg(to_jsonb(c) ORDER BY claimed_at DESC) FROM (SELECT tool_name,task_id,step_seq,claimed_at,result FROM tool_calls WHERE run_id=r.id ORDER BY claimed_at DESC LIMIT 200)c),'[]'))
 FROM runs r WHERE id=$1`, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTaskNotFound
	}
	return raw, err
}
