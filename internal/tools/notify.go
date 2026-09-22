package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"relay-agent-engine/internal/llm"
	"strings"
	"time"
)

func Notify(base string) Tool {
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return Tool{Spec: llm.ToolSpec{Name: "notify", Description: "Deliver a message to the notifier", Schema: json.RawMessage(`{"type":"object","properties":{"message":{"type":"string"}},"required":["message"]}`)}, Execute: func(ctx context.Context, id string, args json.RawMessage) (any, error) {
		var a struct{ Message string }
		if err := json.Unmarshal(args, &a); err != nil || strings.TrimSpace(a.Message) == "" {
			return map[string]string{"error": "message is required"}, nil
		}
		payload, _ := json.Marshal(map[string]string{"run_id": id, "message": a.Message})
		req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(base, "/")+"/notify", bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrBeforeSend, err)
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			var op *net.OpError
			if errors.As(err, &op) && op.Op == "dial" {
				return nil, fmt.Errorf("%w: %v", ErrBeforeSend, err)
			}
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode/100 != 2 {
			return nil, fmt.Errorf("notifier returned %s", res.Status)
		}
		var receipt json.RawMessage
		err = json.NewDecoder(res.Body).Decode(&receipt)
		return receipt, err
	}}
}
