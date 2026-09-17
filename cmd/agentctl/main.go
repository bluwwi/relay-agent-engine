package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"relay-agent-engine/internal/model"
	"strings"
	"time"
)

func request(ctx context.Context, method, endpoint string, body []byte, result any) error {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s %s: %s", method, endpoint, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(result)
}
func run(ctx context.Context, endpoint string, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: agentctl run <goal> | status <run-id>")
	}
	var id string
	switch args[0] {
	case "run":
		body, _ := json.Marshal(map[string]string{"goal": strings.Join(args[1:], " ")})
		var created struct {
			ID string `json:"run_id"`
		}
		if err := request(ctx, "POST", endpoint+"/runs", body, &created); err != nil {
			return err
		}
		id = created.ID
		if id == "" {
			return fmt.Errorf("coordinator returned an empty run ID")
		}
		fmt.Fprintln(os.Stderr, id)
	case "status":
		id = args[1]
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	for {
		var view model.RunStatusView
		if err := request(ctx, "GET", endpoint+"/runs/"+url.PathEscape(id), nil, &view); err != nil {
			return err
		}
		if args[0] == "status" {
			return json.NewEncoder(os.Stdout).Encode(view)
		}
		switch view.Status {
		case "completed":
			fmt.Println(view.Result)
			return nil
		case "active":
		default:
			return fmt.Errorf("run %s ended with status %q", id, view.Status)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}
func main() {
	endpoint := strings.TrimRight(os.Getenv("COORDINATOR_URL"), "/")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:8080"
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, endpoint, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
