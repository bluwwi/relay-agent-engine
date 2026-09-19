package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSubmitAndPoll(t *testing.T) {
	gets := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/runs":
			w.WriteHeader(201)
			fmt.Fprint(w, `{"run_id":"r"}`)
		case r.Method == "GET" && r.URL.Path == "/runs/r":
			gets++
			if gets == 1 {
				fmt.Fprint(w, `{"status":"active"}`)
			} else {
				fmt.Fprint(w, `{"status":"completed","result":"answer"}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	if err := run(context.Background(), server.URL, []string{"run", "goal"}); err != nil || gets != 2 {
		t.Fatalf("polls=%d err=%v", gets, err)
	}
}
