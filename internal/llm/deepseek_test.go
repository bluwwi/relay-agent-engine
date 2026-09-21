package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProviderStreaming(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string
			Tools []json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "deepseek-v4-pro" || len(body.Tools) != 1 || r.Header.Get("Authorization") != "Bearer test" {
			t.Error("unexpected provider request")
		}
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"hello"}}],"usage":{"prompt_tokens":10,"prompt_cache_hit_tokens":3,"completion_tokens":2}}`)
		fmt.Fprintln(w, "data: [DONE]")
	}))
	defer s.Close()
	var tokens strings.Builder
	step, err := NewDeepSeek("test", s.URL).Step(context.Background(), "pro", "run", []Message{{Role: RoleUser, Content: "goal"}}, []ToolSpec{SpawnTool()}, func(s string) { tokens.WriteString(s) })
	if err != nil || step.Result != "hello" || tokens.String() != step.Result || step.Usage != (Usage{10, 2, 3}) {
		t.Fatalf("step=%+v error=%v", step, err)
	}
}
