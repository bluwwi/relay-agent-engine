package coord

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"relay-agent-engine/internal/model"
)

type fakeWorkers struct {
	items []model.Worker
	err   error
	calls int
}

func (f *fakeWorkers) Workers(context.Context) ([]model.Worker, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.items, nil
}

func TestClusterHandlerDerivesLiveness(t *testing.T) {
	now := time.Now()
	// With heartbeat=20s the cutoff is 60s, so 59s is alive and 61s is dead.
	cases := []struct {
		name  string
		age   time.Duration
		alive bool
	}{
		{"fresh heartbeat", 5 * time.Second, true},
		{"just inside window", 59 * time.Second, true},
		{"just outside window", 61 * time.Second, false},
		{"stale heartbeat", 90 * time.Second, false},
		{"future timestamp counts as alive", -time.Second, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			readers := &fakeWorkers{items: []model.Worker{
				{ID: "w", LastHeartbeat: now.Add(-tc.age)},
			}}
			handler := ClusterHandler(readers, 20*time.Second)
			request := httptest.NewRequest(http.MethodGet, "/cluster", nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body)
			}
			if ct := response.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", ct)
			}
			var body struct {
				Workers []model.Worker `json:"workers"`
			}
			if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if len(body.Workers) != 1 {
				t.Fatalf("got %d workers, want 1", len(body.Workers))
			}
			if body.Workers[0].Alive != tc.alive {
				t.Fatalf("alive = %v, want %v", body.Workers[0].Alive, tc.alive)
			}
		})
	}
}

func TestClusterHandlerEmptyListIsJSON(t *testing.T) {
	handler := ClusterHandler(&fakeWorkers{}, 20*time.Second)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/cluster", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	body := response.Body.String()
	if body != "{\"workers\":null}\n" {
		t.Fatalf("body = %q", body)
	}
}

func TestClusterHandlerHandlesMethodAndStoreErrors(t *testing.T) {
	cases := []struct {
		name      string
		method    string
		readers   *fakeWorkers
		wantCode  int
		wantAllow string
	}{
		{"wrong method", http.MethodPost, &fakeWorkers{}, http.StatusMethodNotAllowed, http.MethodGet},
		{"store error", http.MethodGet, &fakeWorkers{err: errors.New("database down")}, http.StatusServiceUnavailable, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := ClusterHandler(tc.readers, time.Second)
			request := httptest.NewRequest(tc.method, "/cluster", nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, tc.wantCode, response.Body)
			}
			if tc.wantAllow != "" {
				if got := response.Header().Get("Allow"); got != tc.wantAllow {
					t.Fatalf("Allow = %q, want %q", got, tc.wantAllow)
				}
			}
			if tc.method != http.MethodGet && tc.readers.calls != 0 {
				t.Fatalf("store was called %d times on rejected method", tc.readers.calls)
			}
		})
	}
}
