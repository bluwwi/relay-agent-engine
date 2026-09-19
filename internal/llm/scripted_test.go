package llm

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestScriptedReturnsConfiguredSteps(t *testing.T) {
	model := NewScripted([]Step{{Result: "first"}, {Result: "second"}}, nil)
	first, err := model.Step(context.Background(), "pro", "run", nil, nil, nil)
	if err != nil {
		t.Fatalf("first step: %v", err)
	}
	second, err := model.Step(context.Background(), "pro", "run", nil, nil, nil)
	if err != nil {
		t.Fatalf("second step: %v", err)
	}
	if first.Result != "first" || second.Result != "second" {
		t.Fatalf("results = %q, %q; want first, second", first.Result, second.Result)
	}
	if model.Calls() != 2 {
		t.Fatalf("calls = %d; want 2", model.Calls())
	}
}

func TestScriptedDefaultsToScriptedResponse(t *testing.T) {
	model := NewScripted(nil, nil)
	step, err := model.Step(context.Background(), "flash", "run", nil, nil, nil)
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if step.Result != "scripted response" {
		t.Fatalf("result = %q; want scripted response", step.Result)
	}
}

func TestScriptedRepeatsLastStepWhenExhausted(t *testing.T) {
	model := NewScripted([]Step{{Result: "only"}}, nil)
	for i := 0; i < 3; i++ {
		step, err := model.Step(context.Background(), "pro", "run", nil, nil, nil)
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if step.Result != "only" {
			t.Fatalf("step %d result = %q; want only", i, step.Result)
		}
	}
	if model.Calls() != 3 {
		t.Fatalf("calls = %d; want 3", model.Calls())
	}
}

func TestScriptedReturnsError(t *testing.T) {
	boom := errors.New("boom")
	model := NewScripted(nil, boom)
	if _, err := model.Step(context.Background(), "pro", "run", nil, nil, nil); !errors.Is(err, boom) {
		t.Fatalf("err = %v; want boom", err)
	}
}

func TestScriptedRespectsCancelledContext(t *testing.T) {
	model := NewScripted(nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := model.Step(ctx, "pro", "run", nil, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v; want context.Canceled", err)
	}
	if model.Calls() != 0 {
		t.Fatalf("calls = %d; want 0", model.Calls())
	}
}

func TestScriptedStreamsTokens(t *testing.T) {
	model := NewScripted([]Step{{Result: "hello"}}, nil)
	var chunks []string
	step, err := model.Step(context.Background(), "pro", "run", nil, nil, func(token string) {
		chunks = append(chunks, token)
	})
	if err != nil {
		t.Fatalf("step: %v", err)
	}
	if len(chunks) != 1 || chunks[0] != "hello" {
		t.Fatalf("chunks = %v; want [hello]", chunks)
	}
	if step.Result != "hello" {
		t.Fatalf("result = %q; want hello", step.Result)
	}
}

func TestScriptedConcurrentCallsAreCounted(t *testing.T) {
	const workers = 50
	model := NewScripted(nil, nil)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			if _, err := model.Step(context.Background(), "pro", "run", nil, nil, nil); err != nil {
				t.Errorf("step: %v", err)
			}
		}()
	}
	wg.Wait()
	if model.Calls() != workers {
		t.Fatalf("calls = %d; want %d", model.Calls(), workers)
	}
}
