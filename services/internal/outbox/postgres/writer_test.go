//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexus-cloud-platform/nexus/internal/dbtest"
	"github.com/nexus-cloud-platform/nexus/internal/outbox"
)

// poolExecutor adapts *pgxpool.Pool directly to resource.Executor, so these
// tests can call Enqueue without needing a resource.TxRunner in scope --
// Enqueue itself only depends on the Executor seam, not on any Resource
// write actually having happened alongside it.
type poolExecutor struct{ pool *pgxpool.Pool }

func (e poolExecutor) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	tag, err := e.pool.Exec(ctx, sql, args...)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func TestWriter_Enqueue_PersistsRow(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	ctx := context.Background()
	w := NewWriter()
	aggregateID := uuid.New()

	err := w.Enqueue(ctx, poolExecutor{pool}, outbox.Event{
		Type:        "DatabaseCreated",
		AggregateID: aggregateID,
		Payload:     []byte(`{"name":"db-1"}`),
		OccurredAt:  time.Now(),
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM resource_lifecycle_outbox WHERE aggregate_id = $1", aggregateID).Scan(&count); err != nil {
		t.Fatalf("query row count: %v", err)
	}
	if count != 1 {
		t.Fatalf("row count = %d, want 1", count)
	}
}

func TestWriter_Enqueue_DefaultsEmptyPayload(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	ctx := context.Background()
	w := NewWriter()
	aggregateID := uuid.New()

	err := w.Enqueue(ctx, poolExecutor{pool}, outbox.Event{
		Type:        "DatabaseCreated",
		AggregateID: aggregateID,
		OccurredAt:  time.Now(),
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	var payload string
	if err := pool.QueryRow(ctx, "SELECT payload::text FROM resource_lifecycle_outbox WHERE aggregate_id = $1", aggregateID).Scan(&payload); err != nil {
		t.Fatalf("query payload: %v", err)
	}
	if payload != "{}" {
		t.Fatalf("payload = %q, want %q", payload, "{}")
	}
}
