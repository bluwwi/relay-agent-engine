package main

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

type unavailableStore struct{}

func (unavailableStore) Create(context.Context, string) (string, error) {
	return "", errors.New("database offline")
}

func TestSubmit(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		store  runCreator
		status int
	}{
		{"accepted", `{"goal":"write a report"}`, &memoryRuns{}, 201},
		{"blank", `{"goal":"  "}`, &memoryRuns{}, 400},
		{"malformed", `{`, &memoryRuns{}, 400},
		{"unavailable", `{"goal":"write a report"}`, unavailableStore{}, 503},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/runs", strings.NewReader(tc.body))
			res := httptest.NewRecorder()
			submit(tc.store).ServeHTTP(res, req)
			if res.Code != tc.status {
				t.Fatalf("got %d, want %d; body=%s", res.Code, tc.status, res.Body)
			}
		})
	}
}
