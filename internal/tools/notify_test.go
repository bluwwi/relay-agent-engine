package tools

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestLostReplyAndRefusedConnection(t *testing.T) {
	var received atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		conn.Close()
	}))
	tool := Notify(server.URL)
	args := json.RawMessage(`{"message":"done"}`)
	_, err := tool.Execute(context.Background(), "r", args)
	server.Close()
	if err == nil || errors.Is(err, ErrBeforeSend) || received.Load() != 1 {
		t.Fatalf("lost reply: err=%v received=%d", err, received.Load())
	}
	_, err = tool.Execute(context.Background(), "r", args)
	if !errors.Is(err, ErrBeforeSend) {
		t.Fatalf("refused connection: %v", err)
	}
}
