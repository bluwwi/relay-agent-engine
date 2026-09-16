package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"relay-agent-engine/internal/model"
	"relay-agent-engine/internal/store"
)

type stubRuns struct {
	gotGoal   string
	gotBudget int
	err       error

	view        model.RunStatusView
	statusErr   error
	statusCalls int
	gotRunID    string
}

func (s *stubRuns) CreateRun(_ context.Context, goal string, budget int) (model.Run, error) {
	s.gotGoal, s.gotBudget = goal, budget
	if s.err != nil {
		return model.Run{}, s.err
	}
	return model.Run{ID: "run-7"}, nil
}

func (s *stubRuns) RunStatus(_ context.Context, runID string) (model.RunStatusView, error) {
	s.statusCalls++
	s.gotRunID = runID
	if s.statusErr != nil {
		return model.RunStatusView{}, s.statusErr
	}
	return s.view, nil
}

type stubWorkers struct {
	items []model.Worker
	err   error
}

func (s stubWorkers) Workers(context.Context) ([]model.Worker, error) {
	return s.items, s.err
}

func TestNewMuxRoutes(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		runs       *stubRuns
		workers    stubWorkers
		wantStatus int
	}{
		{
			name:       "post runs",
			method:     http.MethodPost,
			path:       "/runs",
			body:       `{"goal":"write a report"}`,
			runs:       &stubRuns{},
			wantStatus: http.StatusCreated,
		},
		{
			name:       "post runs with blank goal",
			method:     http.MethodPost,
			path:       "/runs",
			body:       `{"goal":" "}`,
			runs:       &stubRuns{},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "post runs with store failure",
			method:     http.MethodPost,
			path:       "/runs",
			body:       `{"goal":"x"}`,
			runs:       &stubRuns{err: errors.New("db down")},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "wrong method on runs",
			method:     http.MethodGet,
			path:       "/runs",
			runs:       &stubRuns{},
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "get run status",
			method:     http.MethodGet,
			path:       "/runs/run-7",
			runs:       &stubRuns{view: model.RunStatusView{ID: "run-7", Status: model.RunActive, TaskStatus: model.StatusPending}},
			wantStatus: http.StatusOK,
		},
		{
			name:       "get run status not found",
			method:     http.MethodGet,
			path:       "/runs/missing",
			runs:       &stubRuns{statusErr: store.ErrTaskNotFound},
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "get run status store failure",
			method:     http.MethodGet,
			path:       "/runs/run-7",
			runs:       &stubRuns{statusErr: errors.New("db down")},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "get cluster",
			method:     http.MethodGet,
			path:       "/cluster",
			runs:       &stubRuns{},
			workers:    stubWorkers{items: []model.Worker{{ID: "worker-1", LastHeartbeat: now}}},
			wantStatus: http.StatusOK,
		},
		{
			name:       "get cluster with store failure",
			method:     http.MethodGet,
			path:       "/cluster",
			runs:       &stubRuns{},
			workers:    stubWorkers{err: errors.New("db down")},
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "unknown path",
			method:     http.MethodGet,
			path:       "/nope",
			runs:       &stubRuns{},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mux := newMux(tc.runs, tc.runs, tc.workers, 20*time.Second, root, 1000)

			request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)

			if response.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, tc.wantStatus, response.Body)
			}
		})
	}
}

func TestNewMuxRunsResponseAndWorkspace(t *testing.T) {
	root := t.TempDir()
	runs := &stubRuns{}
	mux := newMux(runs, runs, stubWorkers{}, 20*time.Second, root, 5000)

	request := httptest.NewRequest(http.MethodPost, "/runs", strings.NewReader(`{"goal":"  write a report  "}`))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", response.Code, response.Body)
	}
	var body struct {
		RunID string `json:"run_id"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.RunID != "run-7" {
		t.Fatalf("run_id = %q, want run-7", body.RunID)
	}
	if runs.gotGoal != "write a report" || runs.gotBudget != 5000 {
		t.Fatalf("store got goal=%q budget=%d", runs.gotGoal, runs.gotBudget)
	}
	if _, err := os.Stat(filepath.Join(root, "run-7")); err != nil {
		t.Fatalf("workspace dir missing: %v", err)
	}
}

func TestNewMuxClusterResponse(t *testing.T) {
	now := time.Now()
	workers := stubWorkers{items: []model.Worker{
		{ID: "alive", Tiers: []string{"flash"}, LastHeartbeat: now.Add(-5 * time.Second)},
		{ID: "gone", Tiers: []string{"pro"}, LastHeartbeat: now.Add(-90 * time.Second)},
	}}
	runs := &stubRuns{}
	mux := newMux(runs, runs, workers, 20*time.Second, t.TempDir(), 1)

	request := httptest.NewRequest(http.MethodGet, "/cluster", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body)
	}
	var body struct {
		Workers []model.Worker `json:"workers"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Workers) != 2 {
		t.Fatalf("got %d workers, want 2", len(body.Workers))
	}
	if !body.Workers[0].Alive || body.Workers[1].Alive {
		t.Fatalf("alive flags = %v, %v; want true, false", body.Workers[0].Alive, body.Workers[1].Alive)
	}
}

func TestNewMuxRunStatusResponse(t *testing.T) {
	runs := &stubRuns{view: model.RunStatusView{
		ID: "run-7", Status: model.RunCompleted, TaskStatus: model.StatusCompleted, Result: "scripted response",
	}}
	mux := newMux(runs, runs, stubWorkers{}, 20*time.Second, t.TempDir(), 1)

	request := httptest.NewRequest(http.MethodGet, "/runs/run-7", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body)
	}
	if runs.statusCalls != 1 || runs.gotRunID != "run-7" {
		t.Fatalf("reader calls=%d runID=%q; want 1, run-7", runs.statusCalls, runs.gotRunID)
	}
	var body model.RunStatusView
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.ID != "run-7" || body.Status != model.RunCompleted || body.TaskStatus != model.StatusCompleted || body.Result != "scripted response" {
		t.Fatalf("body = %+v", body)
	}
}
