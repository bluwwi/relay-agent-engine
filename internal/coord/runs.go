package coord

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"relay-agent-engine/internal/model"
)

type RunCreator interface {
	CreateRun(ctx context.Context, goal string, budget int) (model.Run, error)
}

func RunsHandler(runs RunCreator, workspaceRoot string, budget int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		defer r.Body.Close()

		var request struct {
			Goal string `json:"goal"`
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}

		goal := strings.TrimSpace(request.Goal)
		if goal == "" {
			http.Error(w, "goal is required", http.StatusBadRequest)
			return
		}

		run, err := runs.CreateRun(r.Context(), goal, budget)
		if err != nil {
			http.Error(w, "unable to create run", http.StatusServiceUnavailable)
			return
		}

		if err := os.MkdirAll(filepath.Join(workspaceRoot, run.ID), 0o755); err != nil {
			http.Error(w, "unable to create workspace", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		if err := json.NewEncoder(w).Encode(struct {
			RunID string `json:"run_id"`
		}{RunID: run.ID}); err != nil && !errors.Is(err, context.Canceled) {
			return
		}
	})
}
