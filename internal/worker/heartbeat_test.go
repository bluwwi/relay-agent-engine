package worker

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeRegistry struct {
	mu    sync.Mutex
	calls int
	last  struct {
		id       string
		tiers    []string
		inFlight int
	}
	err error
}

func (f *fakeRegistry) UpsertWorker(_ context.Context, id string, tiers []string, inFlight int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.calls++
	f.last.id = id
	f.last.tiers = append([]string(nil), tiers...)
	f.last.inFlight = inFlight
	return nil
}

func (f *fakeRegistry) snapshot() (int, string, []string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, f.last.id, f.last.tiers, f.last.inFlight
}

func TestRunHeartbeatsRegistersImmediately(t *testing.T) {
	registry := &fakeRegistry{}
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() {
		done <- RunHeartbeats(ctx, registry, "worker-1", []string{"flash", "pro"}, func() int { return 2 }, time.Hour)
	}()

	deadline := time.Now().Add(time.Second)
	for {
		if calls, _, _, _ := registry.snapshot(); calls == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker was never registered")
		}
		time.Sleep(5 * time.Millisecond)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunHeartbeats returned %v after cancel, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("RunHeartbeats did not return after cancel")
	}

	calls, id, tiers, inFlight := registry.snapshot()
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if id != "worker-1" || len(tiers) != 2 || tiers[0] != "flash" || tiers[1] != "pro" || inFlight != 2 {
		t.Fatalf("last beat = id=%q tiers=%v inFlight=%d", id, tiers, inFlight)
	}
}

func TestRunHeartbeatsRepeats(t *testing.T) {
	registry := &fakeRegistry{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	var inFlight atomic.Int64
	inFlight.Store(1)
	go func() {
		done <- RunHeartbeats(ctx, registry, "worker-1", []string{"flash"}, func() int { return int(inFlight.Load()) }, 5*time.Millisecond)
	}()

	deadline := time.Now().Add(time.Second)
	for {
		calls, _, _, got := registry.snapshot()
		if calls >= 3 && got == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d heartbeats observed, want at least 3 with in_flight=1", calls)
		}
		time.Sleep(5 * time.Millisecond)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("RunHeartbeats returned %v, want nil", err)
	}
}

func TestRunHeartbeatsRejectsInvalidConfiguration(t *testing.T) {
	registry := &fakeRegistry{}
	cases := []struct {
		name     string
		id       string
		interval time.Duration
	}{
		{"missing worker id", "", time.Second},
		{"zero interval", "worker-1", 0},
		{"negative interval", "worker-1", -time.Second},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := RunHeartbeats(context.Background(), registry, tc.id, nil, func() int { return 0 }, tc.interval)
			if err == nil {
				t.Fatal("RunHeartbeats returned nil error, want error")
			}
			if calls, _, _, _ := registry.snapshot(); calls != 0 {
				t.Fatalf("registry was called %d times, want 0", calls)
			}
		})
	}
}

func TestRunHeartbeatsReturnsStoreError(t *testing.T) {
	boom := errors.New("database down")
	registry := &fakeRegistry{err: boom}

	err := RunHeartbeats(context.Background(), registry, "worker-1", nil, func() int { return 0 }, time.Millisecond)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}
