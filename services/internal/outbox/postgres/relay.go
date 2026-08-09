package postgres

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
)

// DefaultRelayInterval and DefaultRelayBatchSize are Relay's polling
// defaults. Not exposed as constructor options yet — no caller needs
// anything else in Step 5.
const (
	DefaultRelayInterval  = 2 * time.Second
	DefaultRelayBatchSize = 50
)

// Relay polls resource_lifecycle_outbox and publishes each row through an
// eventbus.Publisher, deleting the row once Publish succeeds. A row that
// fails to publish is left in place (with attempts/last_error recorded) for
// the next poll to retry — a crash between Publish succeeding and the row's
// delete committing produces an at-least-once duplicate, consistent with
// eventbus.Consumer's own documented at-least-once contract, not a new
// inconsistency this design introduces.
//
// selectBatchSQL deliberately has no row-locking clause (no FOR UPDATE SKIP
// LOCKED): that only matters if more than one Relay instance could poll the
// same table concurrently, and Step 5 runs exactly one Relay.Run goroutine
// inside the single cmd/controlplane process — the same single-process
// scope internal/reconcile.Loop is explicitly built around. Run's own loop
// already serializes passes (each relayOnce completes before the next
// tick), so no two passes from this Relay ever overlap either. Real
// claim/lease locking becomes necessary the moment a second Relay instance
// exists (horizontal scaling); logged in IMPLEMENTATION_NOTES.md rather
// than built speculatively now.
type Relay struct {
	pool      *pgxpool.Pool
	publisher eventbus.Publisher
	logger    *slog.Logger
	interval  time.Duration
	batchSize int
}

// NewRelay returns a Relay backed by pool, publishing through publisher.
func NewRelay(pool *pgxpool.Pool, publisher eventbus.Publisher, logger *slog.Logger) *Relay {
	return &Relay{pool: pool, publisher: publisher, logger: logger, interval: DefaultRelayInterval, batchSize: DefaultRelayBatchSize}
}

// Run polls every interval until ctx is cancelled or reaches its deadline.
// A single relayOnce failure is logged, not fatal — Run keeps polling on
// the next tick rather than exiting, since a transient error (e.g. the
// event bus's Postgres backend briefly unreachable) shouldn't take the
// whole relay down.
func (r *Relay) Run(ctx context.Context) error {
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		r.relayOnce(ctx)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

type outboxRow struct {
	id          uuid.UUID
	eventType   string
	aggregateID uuid.UUID
	payload     json.RawMessage
	occurredAt  time.Time
}

// relayOnce is exported-shaped (lowercase, but a single self-contained
// pass) so a test can drive exactly one poll deterministically instead of
// waiting on Run's ticker.
func (r *Relay) relayOnce(ctx context.Context) {
	batch, err := r.claimBatch(ctx)
	if err != nil {
		r.logger.Error("failed to read outbox batch", "error", err)
		return
	}
	for _, row := range batch {
		r.relayOne(ctx, row)
	}
}

func (r *Relay) claimBatch(ctx context.Context) ([]outboxRow, error) {
	rows, err := r.pool.Query(ctx, selectBatchSQL, r.batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var batch []outboxRow
	for rows.Next() {
		var row outboxRow
		if err := rows.Scan(&row.id, &row.eventType, &row.aggregateID, &row.payload, &row.occurredAt); err != nil {
			return nil, err
		}
		batch = append(batch, row)
	}
	return batch, rows.Err()
}

func (r *Relay) relayOne(ctx context.Context, row outboxRow) {
	pubErr := r.publisher.Publish(ctx, eventbus.Event{
		Type:        row.eventType,
		AggregateID: row.aggregateID,
		Payload:     row.payload,
		OccurredAt:  row.occurredAt,
	})
	if pubErr != nil {
		r.logger.Error("failed to publish outbox event", "outboxId", row.id, "eventType", row.eventType, "error", pubErr)
		if _, err := r.pool.Exec(ctx, recordOutboxFailureSQL, row.id, pubErr.Error()); err != nil {
			r.logger.Error("failed to record outbox failure", "outboxId", row.id, "error", err)
		}
		return
	}
	if _, err := r.pool.Exec(ctx, deleteOutboxRowSQL, row.id); err != nil {
		r.logger.Error("failed to delete relayed outbox row", "outboxId", row.id, "error", err)
	}
}
