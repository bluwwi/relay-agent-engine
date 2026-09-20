package coord

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"net/http"
	"relay-agent-engine/internal/store"
)

type TaskReplayer interface {
	ReplayTask(context.Context, string) error
}

func ReplayHandler(s TaskReplayer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, err := uuid.Parse(id); err != nil {
			http.Error(w, "invalid task ID", 400)
			return
		}
		err := s.ReplayTask(r.Context(), id)
		switch {
		case err == nil:
			w.WriteHeader(http.StatusAccepted)
		case errors.Is(err, store.ErrTaskNotFound):
			http.NotFound(w, r)
		case errors.Is(err, store.ErrReplayConflict):
			http.Error(w, err.Error(), 409)
		default:
			http.Error(w, "storage unavailable", 503)
		}
	}
}
