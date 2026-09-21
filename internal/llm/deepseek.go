package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"relay-agent-engine/internal/model"
	"strings"
	"time"
)

type DeepSeek struct {
	key, url string
	client   *http.Client
}

func NewDeepSeek(key, url string) *DeepSeek {
	return NewDeepSeekWithClient(key, url, &http.Client{Timeout: 25 * time.Minute})
}
func NewDeepSeekWithClient(key, url string, client *http.Client) *DeepSeek {
	return &DeepSeek{key, strings.TrimRight(url, "/") + "/chat/completions", client}
}

func (d *DeepSeek) Step(ctx context.Context, tier, runID string, messages []Message, tools []ToolSpec, onToken func(string)) (Step, error) {
	if d.key == "" {
		return Step{}, errors.New("DeepSeek API key is required")
	}
	request := map[string]any{"model": "deepseek-v4-" + tier, "messages": providerMessages(messages), "stream": true, "stream_options": map[string]bool{"include_usage": true}, "metadata": map[string]string{"run_id": runID}, "temperature": 0}
	if len(tools) > 0 {
		functions := make([]map[string]any, 0, len(tools))
		for _, tool := range tools {
			functions = append(functions, map[string]any{"type": "function", "function": tool})
		}
		request["tools"] = functions
	}
	body, err := json.Marshal(request)
	if err != nil {
		return Step{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url, bytes.NewReader(body))
	if err != nil {
		return Step{}, err
	}
	req.Header.Set("Authorization", "Bearer "+d.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.client.Do(req)
	if err != nil {
		return Step{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Step{}, fmt.Errorf("DeepSeek returned %s", res.Status)
	}
	return readStream(res.Body, onToken)
}
func readStream(r io.Reader, onToken func(string)) (Step, error) {
	var answer strings.Builder
	type partial struct{ id, name, args strings.Builder }
	calls := map[int]*partial{}
	var step Step
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 4096), 4<<20)
	for scan.Scan() {
		line, ok := strings.CutPrefix(scan.Text(), "data:")
		if !ok {
			continue
		}
		line = strings.TrimSpace(line)
		if line == "[DONE]" {
			step.Result = answer.String()
			for i := 0; i < len(calls); i++ {
				c := calls[i]
				if c == nil || c.name.Len() == 0 || !json.Valid([]byte(c.args.String())) {
					return Step{}, errors.New("invalid streamed tool call")
				}
				call := ToolCall{ID: c.id.String(), Name: c.name.String(), Args: json.RawMessage(c.args.String())}
				if call.Name == "spawn" {
					if len(calls) != 1 {
						return Step{}, errors.New("spawn requires its own turn")
					}
					var request struct{ Children []model.ChildSpec }
					if err := json.Unmarshal(call.Args, &request); err != nil {
						return Step{}, err
					}
					step.Children = request.Children
					step.ToolCall = &call
				} else {
					if call.ID == "" {
						return Step{}, errors.New("missing tool call ID")
					}
					step.ToolCalls = append(step.ToolCalls, call)
				}
			}
			return step, nil
		}
		var chunk struct {
			Error   *struct{ Message string }
			Choices []struct {
				Delta struct {
					Content string
					Calls   []struct {
						ID       string
						Index    int
						Function struct{ Name, Arguments string }
					} `json:"tool_calls"`
				}
			}
			Usage *struct {
				Prompt     int `json:"prompt_tokens"`
				Completion int `json:"completion_tokens"`
				Cached     int `json:"prompt_cache_hit_tokens"`
			}
		}
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			return Step{}, err
		}
		if chunk.Error != nil {
			return Step{}, fmt.Errorf("DeepSeek stream: %s", chunk.Error.Message)
		}
		if u := chunk.Usage; u != nil {
			step.Usage = Usage{PromptTokens: u.Prompt, CompletionTokens: u.Completion, CachedTokens: u.Cached}
		}
		for _, choice := range chunk.Choices {
			delta := choice.Delta
			answer.WriteString(delta.Content)
			if onToken != nil && delta.Content != "" {
				onToken(delta.Content)
			}
			for _, call := range delta.Calls {
				c := calls[call.Index]
				if c == nil {
					c = &partial{}
					calls[call.Index] = c
				}
				c.id.WriteString(call.ID)
				c.name.WriteString(call.Function.Name)
				c.args.WriteString(call.Function.Arguments)
			}
		}
	}
	if err := scan.Err(); err != nil {
		return Step{}, err
	}
	return Step{}, io.ErrUnexpectedEOF
}

func providerMessages(messages []Message) []map[string]any {
	out := make([]map[string]any, 0, len(messages))
	for _, m := range messages {
		v := map[string]any{"role": m.Role, "content": m.Content}
		if m.ToolCallID != "" {
			v["tool_call_id"] = m.ToolCallID
		}
		if len(m.ToolCalls) > 0 {
			var calls []map[string]any
			for _, c := range m.ToolCalls {
				calls = append(calls, map[string]any{"id": c.ID, "type": "function", "function": map[string]string{"name": c.Name, "arguments": string(c.Args)}})
			}
			v["tool_calls"] = calls
		}
		out = append(out, v)
	}
	return out
}
