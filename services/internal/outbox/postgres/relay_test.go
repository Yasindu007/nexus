//go:build integration

package postgres

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/dbtest"
	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
	eventbuspg "github.com/nexus-cloud-platform/nexus/internal/eventbus/postgres"
	"github.com/nexus-cloud-platform/nexus/internal/outbox"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// TestRelay_RelayOnce_PublishesAndDeletesRow is the round-trip the plan
// calls for: a row written via Writer.Enqueue ends up in the real
// eventbus.Publisher's durable log (event_log, migration 0004) and is
// removed from the outbox once relayOnce processes it.
func TestRelay_RelayOnce_PublishesAndDeletesRow(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	ctx := context.Background()
	aggregateID := uuid.New()

	w := NewWriter()
	if err := w.Enqueue(ctx, poolExecutor{pool}, outbox.Event{
		Type:        "DatabaseCreated",
		AggregateID: aggregateID,
		Payload:     []byte(`{"name":"db-1"}`),
		OccurredAt:  time.Now(),
	}); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	bus := eventbuspg.New(pool)
	relay := NewRelay(pool, bus, testLogger())
	relay.relayOnce(ctx)

	var outboxCount int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM resource_lifecycle_outbox WHERE aggregate_id = $1", aggregateID).Scan(&outboxCount); err != nil {
		t.Fatalf("query outbox count: %v", err)
	}
	if outboxCount != 0 {
		t.Fatalf("outbox row count after relay = %d, want 0 (relayed row should be deleted)", outboxCount)
	}

	group := uuid.NewString()
	got, err := bus.Fetch(ctx, group, 10)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("Fetch: got %d events, want 1", len(got))
	}
	if got[0].Type != "DatabaseCreated" || got[0].AggregateID != aggregateID {
		t.Fatalf("Fetch()[0] = %+v, want Type=DatabaseCreated AggregateID=%s", got[0], aggregateID)
	}
}

type failingPublisher struct{ err error }

func (p failingPublisher) Publish(context.Context, eventbus.Event) error { return p.err }

// TestRelay_RelayOnce_LeavesRowAndRecordsFailureOnPublishError proves a
// failed Publish doesn't lose the row -- it stays queued (with attempts
// incremented) for the next poll to retry, per Relay's doc comment.
func TestRelay_RelayOnce_LeavesRowAndRecordsFailureOnPublishError(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	ctx := context.Background()
	aggregateID := uuid.New()

	w := NewWriter()
	if err := w.Enqueue(ctx, poolExecutor{pool}, outbox.Event{
		Type:        "DatabaseCreated",
		AggregateID: aggregateID,
		OccurredAt:  time.Now(),
	}); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	relay := NewRelay(pool, failingPublisher{err: errors.New("publish unavailable")}, testLogger())
	relay.relayOnce(ctx)

	var attempts int
	var lastError *string
	err := pool.QueryRow(ctx, "SELECT attempts, last_error FROM resource_lifecycle_outbox WHERE aggregate_id = $1", aggregateID).Scan(&attempts, &lastError)
	if err != nil {
		t.Fatalf("query row after failed relay: %v (row should still exist)", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	if lastError == nil || *lastError != "publish unavailable" {
		t.Fatalf("last_error = %v, want %q", lastError, "publish unavailable")
	}
}
