package coord

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"relay-agent-engine/internal/model"
)

type outboxRecorder struct {
	mu     sync.Mutex
	events []string
}

func (r *outboxRecorder) add(event string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

func (r *outboxRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

type fakeOutboxStore struct {
	mu          sync.Mutex
	rows        []model.OutboxRow
	rowsFor     func(call int) []model.OutboxRow
	dueErr      error
	deleteErr   map[int64]error
	dueCalls    int
	limits      []int
	deleted     []int64
	rec         *outboxRecorder
	onDue       func(call int)
	onDueCalled bool
}

func (f *fakeOutboxStore) DueOutbox(_ context.Context, limit int) ([]model.OutboxRow, error) {
	f.mu.Lock()
	f.dueCalls++
	call := f.dueCalls
	f.limits = append(f.limits, limit)
	rows := append([]model.OutboxRow(nil), f.rows...)
	if f.rowsFor != nil {
		rows = append([]model.OutboxRow(nil), f.rowsFor(call)...)
	}
	err := f.dueErr
	onDue := f.onDue
	f.mu.Unlock()

	if f.rec != nil {
		f.rec.add("due")
	}
	if onDue != nil {
		onDue(call)
	}
	return rows, err
}

func (f *fakeOutboxStore) DeleteOutbox(_ context.Context, id int64) error {
	f.mu.Lock()
	err := f.deleteErr[id]
	f.mu.Unlock()
	if f.rec != nil {
		f.rec.add("delete:" + itoa(id))
	}
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.deleted = append(f.deleted, id)
	f.mu.Unlock()
	return nil
}

func (f *fakeOutboxStore) snapshot() (calls int, limits []int, deleted []int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dueCalls, append([]int(nil), f.limits...), append([]int64(nil), f.deleted...)
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}

type fakePublisher struct {
	mu        sync.Mutex
	errs      map[string]error
	published []string
	rec       *outboxRecorder
	onPublish func(routingKey string)
}

func (f *fakePublisher) PublishConfirmed(_ context.Context, routingKey string, _ []byte) error {
	f.mu.Lock()
	err := f.errs[routingKey]
	f.published = append(f.published, routingKey)
	onPublish := f.onPublish
	f.mu.Unlock()
	if f.rec != nil {
		f.rec.add("publish:" + routingKey)
	}
	if onPublish != nil {
		onPublish(routingKey)
	}
	return err
}

func (f *fakePublisher) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.published...)
}

func TestOutboxRelayDrainPublishesThenDeletes(t *testing.T) {
	rec := &outboxRecorder{}
	store := &fakeOutboxStore{
		rows: []model.OutboxRow{
			{ID: 1, RoutingKey: "tasks.pro", Payload: []byte(`{"task_id":"a"}`)},
			{ID: 2, RoutingKey: "results", Payload: []byte(`{"task_id":"b"}`)},
		},
		rec: rec,
	}
	pub := &fakePublisher{rec: rec}
	relay := OutboxRelay{Store: store, Publisher: pub, IsConnectionError: func(error) bool { return false }}

	relay.Drain(context.Background())

	wantEvents := []string{"due", "publish:tasks.pro", "delete:1", "publish:results", "delete:2"}
	if got := rec.snapshot(); strings.Join(got, ",") != strings.Join(wantEvents, ",") {
		t.Fatalf("events = %v; want %v", got, wantEvents)
	}
	if calls, limits, _ := store.snapshot(); calls != 1 || len(limits) != 1 || limits[0] != 100 {
		t.Fatalf("DueOutbox calls=%d limits=%v; want 1 call with limit 100", calls, limits)
	}
	if deleted := store.deleted; len(deleted) != 2 || deleted[0] != 1 || deleted[1] != 2 {
		t.Fatalf("deleted = %v; want [1 2]", deleted)
	}
}

func TestOutboxRelayDrainSkipsPoisonRow(t *testing.T) {
	rec := &outboxRecorder{}
	poison := errors.New("bad message")
	store := &fakeOutboxStore{
		rows: []model.OutboxRow{
			{ID: 1, RoutingKey: "tasks.pro", Payload: []byte(`{"bad":true}`)},
			{ID: 2, RoutingKey: "results", Payload: []byte(`{"ok":true}`)},
		},
		rec: rec,
	}
	pub := &fakePublisher{errs: map[string]error{"tasks.pro": poison}, rec: rec}
	var logs bytes.Buffer
	relay := OutboxRelay{
		Store:             store,
		Publisher:         pub,
		IsConnectionError: func(error) bool { return false },
		Logger:            log.New(&logs, "", 0),
	}

	relay.Drain(context.Background())

	wantEvents := []string{"due", "publish:tasks.pro", "publish:results", "delete:2"}
	if got := rec.snapshot(); strings.Join(got, ",") != strings.Join(wantEvents, ",") {
		t.Fatalf("events = %v; want %v", got, wantEvents)
	}
	if deleted := store.deleted; len(deleted) != 1 || deleted[0] != 2 {
		t.Fatalf("deleted = %v; want [2]", deleted)
	}
	if !strings.Contains(logs.String(), "poison outbox row 1") {
		t.Fatalf("log = %q; want poison row message", logs.String())
	}
}

func TestOutboxRelayDrainStopsBatchOnConnectionError(t *testing.T) {
	rec := &outboxRecorder{}
	connErr := errors.New("broker closed")
	store := &fakeOutboxStore{
		rows: []model.OutboxRow{
			{ID: 1, RoutingKey: "tasks.pro", Payload: []byte(`{"a":1}`)},
			{ID: 2, RoutingKey: "results", Payload: []byte(`{"b":2}`)},
		},
		rec: rec,
	}
	pub := &fakePublisher{errs: map[string]error{"tasks.pro": connErr}, rec: rec}
	var logs bytes.Buffer
	relay := OutboxRelay{
		Store:             store,
		Publisher:         pub,
		IsConnectionError: func(err error) bool { return errors.Is(err, connErr) },
		Logger:            log.New(&logs, "", 0),
	}

	relay.Drain(context.Background())

	wantEvents := []string{"due", "publish:tasks.pro"}
	if got := rec.snapshot(); strings.Join(got, ",") != strings.Join(wantEvents, ",") {
		t.Fatalf("events = %v; want %v", got, wantEvents)
	}
	if len(store.deleted) != 0 {
		t.Fatalf("deleted = %v; want none", store.deleted)
	}
	if !strings.Contains(logs.String(), "publish outbox") {
		t.Fatalf("log = %q; want publish failure logged", logs.String())
	}
}

func TestOutboxRelayDrainHandlesDueOutboxError(t *testing.T) {
	rec := &outboxRecorder{}
	store := &fakeOutboxStore{dueErr: errors.New("database down"), rec: rec}
	pub := &fakePublisher{rec: rec}
	var logs bytes.Buffer
	relay := OutboxRelay{
		Store:             store,
		Publisher:         pub,
		IsConnectionError: func(error) bool { return false },
		Logger:            log.New(&logs, "", 0),
	}

	relay.Drain(context.Background())

	if got := rec.snapshot(); strings.Join(got, ",") != "due" {
		t.Fatalf("events = %v; want [due]", got)
	}
	if len(pub.published) != 0 {
		t.Fatalf("published = %v; want none", pub.published)
	}
	if !strings.Contains(logs.String(), "read outbox") {
		t.Fatalf("log = %q; want read outbox failure", logs.String())
	}
}

func TestOutboxRelayDrainContinuesAfterDeleteError(t *testing.T) {
	rec := &outboxRecorder{}
	store := &fakeOutboxStore{
		rows: []model.OutboxRow{
			{ID: 1, RoutingKey: "tasks.pro", Payload: []byte(`{"a":1}`)},
			{ID: 2, RoutingKey: "results", Payload: []byte(`{"b":2}`)},
		},
		deleteErr: map[int64]error{1: errors.New("delete failed")},
		rec:       rec,
	}
	pub := &fakePublisher{rec: rec}
	var logs bytes.Buffer
	relay := OutboxRelay{
		Store:             store,
		Publisher:         pub,
		IsConnectionError: func(error) bool { return false },
		Logger:            log.New(&logs, "", 0),
	}

	relay.Drain(context.Background())

	wantEvents := []string{"due", "publish:tasks.pro", "delete:1", "publish:results", "delete:2"}
	if got := rec.snapshot(); strings.Join(got, ",") != strings.Join(wantEvents, ",") {
		t.Fatalf("events = %v; want %v", got, wantEvents)
	}
	if deleted := store.deleted; len(deleted) != 1 || deleted[0] != 2 {
		t.Fatalf("deleted = %v; want [2]", deleted)
	}
	if !strings.Contains(logs.String(), "delete outbox row 1") {
		t.Fatalf("log = %q; want delete failure logged", logs.String())
	}
}

func TestOutboxRelayRunDrainsImmediatelyAndPollsUntilCancelled(t *testing.T) {
	rec := &outboxRecorder{}
	calls := make(chan int, 10)
	store := &fakeOutboxStore{
		rowsFor: func(call int) []model.OutboxRow {
			if call == 1 {
				return []model.OutboxRow{{ID: 1, RoutingKey: "results", Payload: []byte(`{"a":1}`)}}
			}
			return nil
		},
		rec: rec,
		onDue: func(call int) {
			select {
			case calls <- call:
			default:
			}
		},
	}
	pub := &fakePublisher{rec: rec}
	relay := OutboxRelay{Store: store, Publisher: pub, IsConnectionError: func(error) bool { return false }}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		relay.Run(ctx)
		close(done)
	}()

	timeout := time.After(2 * time.Second)
	for want := 1; want <= 2; want++ {
		select {
		case got := <-calls:
			if got != want {
				t.Fatalf("DueOutbox call = %d; want %d", got, want)
			}
		case <-timeout:
			cancel()
			t.Fatalf("timed out waiting for DueOutbox call %d", want)
		}
	}
	if got := pub.snapshot(); len(got) != 1 || got[0] != "results" {
		cancel()
		t.Fatalf("published = %v; want [results]", got)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after context cancellation")
	}
}
