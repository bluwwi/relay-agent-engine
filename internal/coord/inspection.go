package coord

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"net/http"
	"relay-agent-engine/internal/store"
)

type Inspector interface {
	RecentRuns(context.Context) (json.RawMessage, error)
	InspectRun(context.Context, string) (json.RawMessage, error)
}

func RegisterInspection(mux *http.ServeMux, s Inspector) {
	respond := func(w http.ResponseWriter, data json.RawMessage, err error) {
		if errors.Is(err, store.ErrTaskNotFound) {
			http.Error(w, "Run not found", 404)
			return
		}
		if err != nil {
			http.Error(w, "Run data unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(data)
	}
	mux.HandleFunc("GET /runs", func(w http.ResponseWriter, r *http.Request) {
		data, err := s.RecentRuns(r.Context())
		respond(w, data, err)
	})
	mux.HandleFunc("GET /runs/{id}/inspection", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if _, err := uuid.Parse(id); err != nil {
			http.Error(w, "Invalid run ID", 400)
			return
		}
		data, err := s.InspectRun(r.Context(), id)
		respond(w, data, err)
	})
}
