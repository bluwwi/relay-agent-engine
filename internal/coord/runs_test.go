package coord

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

	"relay-agent-engine/internal/model"
)

type fakeRunCreator struct {
	goal   string
	budget int
	runID  string
	err    error
	calls  int
}

func (f *fakeRunCreator) CreateRun(_ context.Context, goal string, budget int) (model.Run, error) {
	f.calls++
	f.goal, f.budget = goal, budget
	if f.err != nil {
		return model.Run{}, f.err
	}
	id := f.runID
	if id == "" {
		id = "run-1"
	}
	return model.Run{ID: id}, nil
}

func TestRunsHandlerCreatesRunAndWorkspace(t *testing.T) {
	root := t.TempDir()
	creator := &fakeRunCreator{runID: "run-42"}
	handler := RunsHandler(creator, root, 123)

	request := httptest.NewRequest(http.MethodPost, "/runs", strings.NewReader(`{"goal":"  write a note  "}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", response.Code, response.Body)
	}
	if ct := response.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var body struct {
		RunID string `json:"run_id"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.RunID != "run-42" {
		t.Fatalf("run_id = %q, want run-42", body.RunID)
	}
	if creator.goal != "write a note" {
		t.Fatalf("goal = %q, want trimmed %q", creator.goal, "write a note")
	}
	if creator.budget != 123 {
		t.Fatalf("budget = %d, want 123", creator.budget)
	}
	if info, err := os.Stat(filepath.Join(root, "run-42")); err != nil || !info.IsDir() {
		t.Fatalf("workspace dir missing: info=%v err=%v", info, err)
	}
}

func TestRunsHandlerRejectsInvalidRequests(t *testing.T) {
	boom := errors.New("database down")
	cases := []struct {
		name       string
		method     string
		body       string
		creator    *fakeRunCreator
		wantStatus int
		wantAllow  string
	}{
		{"empty object", http.MethodPost, `{}`, &fakeRunCreator{}, http.StatusBadRequest, ""},
		{"blank goal", http.MethodPost, `{"goal":"   "}`, &fakeRunCreator{}, http.StatusBadRequest, ""},
		{"malformed json", http.MethodPost, `{`, &fakeRunCreator{}, http.StatusBadRequest, ""},
		{"unknown field", http.MethodPost, `{"goal":"hi","extra":true}`, &fakeRunCreator{}, http.StatusBadRequest, ""},
		{"wrong method", http.MethodGet, ``, &fakeRunCreator{}, http.StatusMethodNotAllowed, http.MethodPost},
		{"store failure", http.MethodPost, `{"goal":"hi"}`, &fakeRunCreator{err: boom}, http.StatusServiceUnavailable, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			handler := RunsHandler(tc.creator, root, 100)
			request := httptest.NewRequest(tc.method, "/runs", strings.NewReader(tc.body))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, tc.wantStatus, response.Body)
			}
			if tc.wantAllow != "" {
				if got := response.Header().Get("Allow"); got != tc.wantAllow {
					t.Fatalf("Allow = %q, want %q", got, tc.wantAllow)
				}
			}
			// Rejected input must never reach the store; a store failure has
			// obviously been reached exactly once.
			wantCalls := 0
			if tc.wantStatus == http.StatusServiceUnavailable {
				wantCalls = 1
			}
			if tc.creator.calls != wantCalls {
				t.Fatalf("store calls = %d, want %d", tc.creator.calls, wantCalls)
			}
			if entries, _ := os.ReadDir(root); len(entries) != 0 {
				t.Fatalf("workspace root is not empty: %v", entries)
			}
		})
	}
}
