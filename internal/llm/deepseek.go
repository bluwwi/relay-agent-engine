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
	request := map[string]any{"model": "deepseek-v4-" + tier, "messages": messages, "stream": true, "stream_options": map[string]bool{"include_usage": true}, "metadata": map[string]string{"run_id": runID}, "temperature": 0}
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
	var answer, name, args strings.Builder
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
			if name.Len() > 0 {
				step.ToolCall = &ToolCall{Name: name.String(), Args: json.RawMessage(args.String())}
			}
			if name.String() == "spawn" {
				var request struct{ Children json.RawMessage }
				if err := json.Unmarshal([]byte(args.String()), &request); err != nil {
					return Step{}, err
				}
				if err := json.Unmarshal(request.Children, &step.Children); err != nil {
					return Step{}, err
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
			step.Usage = Usage{PromptTokens: u.Prompt - u.Cached, CompletionTokens: u.Completion, CachedTokens: u.Cached}
		}
		for _, choice := range chunk.Choices {
			delta := choice.Delta
			answer.WriteString(delta.Content)
			if onToken != nil && delta.Content != "" {
				onToken(delta.Content)
			}
			for _, call := range delta.Calls {
				if call.Index != 0 {
					return Step{}, errors.New("multiple tool calls are unsupported")
				}
				name.WriteString(call.Function.Name)
				args.WriteString(call.Function.Arguments)
			}
		}
	}
	if err := scan.Err(); err != nil {
		return Step{}, err
	}
	return Step{}, io.ErrUnexpectedEOF
}
