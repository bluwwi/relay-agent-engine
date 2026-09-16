package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"relay-agent-engine/internal/model"
)

// RunStatus returns the run together with its root task's status and result.
// The root task is the row with no parent, so later child tasks cannot make
// the join ambiguous. A missing run is reported as ErrTaskNotFound, matching
// the handler's 404 path.
func (s *Store) RunStatus(ctx context.Context, runID string) (model.RunStatusView, error) {
	var view model.RunStatusView
	view.ID = runID
	err := s.pool.QueryRow(ctx, `
		SELECT r.status, t.status, COALESCE(t.result, '')
		FROM runs r
		JOIN tasks t ON t.run_id = r.id AND t.parent_id IS NULL
		WHERE r.id = $1`, runID).Scan(&view.Status, &view.TaskStatus, &view.Result)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.RunStatusView{}, ErrTaskNotFound
	}
	return view, err
}
