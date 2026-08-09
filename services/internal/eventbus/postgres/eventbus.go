// Package postgres implements the Durable Event Bus (System Architecture
// §7.1) against PostgreSQL: eventbus.Publisher (the write side) and
// eventbus.Consumer (the read side), backed by four tables (migration
// 0004_create_event_bus_tables) — event_log (the durable append-only log),
// event_consumer_cursors (one read position per named consumer group),
// event_delivery_attempts (per-(group, event) failure tracking Fail
// depends on), and event_dead_letters (poison messages that exhausted
// delivery attempts).
//
// No concrete broker product (Kafka/NATS/RabbitMQ) is adopted here —
// CLAUDE.md defers that technology-tier choice until after the Vertical
// Slice (Step 10). This satisfies the §7.1 contract's required properties
// with the platform's one existing Postgres instance in the meantime.
package postgres

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
)

// DefaultMaxDeliveryAttempts is how many consecutive failed deliveries of
// the same event to the same consumer group triggers dead-lettering. Not
// configurable in Step 4 — no real consumer exists yet to need tuning this.
const DefaultMaxDeliveryAttempts = 5

// EventBus is a PostgreSQL-backed Durable Event Bus. One concrete type
// implements both eventbus.Publisher and eventbus.Consumer, since one
// Postgres component genuinely does both jobs — mirrors how a single real
// broker would also serve both roles.
type EventBus struct {
	pool *pgxpool.Pool
}

// New returns an EventBus backed by the given connection pool. The caller
// owns the pool's lifecycle.
func New(pool *pgxpool.Pool) *EventBus {
	return &EventBus{pool: pool}
}

var (
	_ eventbus.Publisher = (*EventBus)(nil)
	_ eventbus.Consumer  = (*EventBus)(nil)
)
