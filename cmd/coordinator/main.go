package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
)

type runCreator interface {
	Create(context.Context, string) (string, error)
}

type memoryRuns struct {
	mu    sync.Mutex
	goals []string
}

func (s *memoryRuns) Create(ctx context.Context, goal string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.goals = append(s.goals, goal)
	return fmt.Sprintf("run-%d", len(s.goals)), nil
}

func submit(store runCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Goal string `json:"goal"`
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		goal := strings.TrimSpace(input.Goal)
		if goal == "" {
			http.Error(w, "goal is required", http.StatusBadRequest)
			return
		}
		id, err := store.Create(r.Context(), goal)
		if err != nil {
			http.Error(w, "unable to create run", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		if err := json.NewEncoder(w).Encode(map[string]string{"run_id": id}); err != nil {
			log.Print(err)
		}
	}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /runs", submit(&memoryRuns{}))
	address := os.Getenv("HTTP_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}
	log.Fatal(http.ListenAndServe(address, mux))
}
