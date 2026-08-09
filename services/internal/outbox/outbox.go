// Package outbox implements the transactional-outbox pattern
// RESOURCE_MANAGER.md Section 8 requires: "writing the Resource row and
// publishing its lifecycle event must be atomic from the outside observer's
// perspective." Enqueue writes a durable record inside the same database
// transaction as the Resource mutation that caused it (via
// resource.Executor, enlisted through resource.TxRunner.RunInTx); a
// separate Relay (outbox/postgres) later reads that record and calls the
// existing eventbus.Publisher — this package never imports eventbus itself,
// keeping the write side (this package) and the transport (eventbus)
// independent, the same separation resource.Repository and eventbus
// already have from each other.
package outbox

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// Event is the durable record of a lifecycle event, queued for later
// publication. Shape mirrors eventbus.Event deliberately (Type/AggregateID/
// Payload/OccurredAt) — Relay's whole job is turning one into the other —
// but this package doesn't import eventbus, so a Resource mutation can be
// made durable even if the event-bus mechanism itself changes later.
type Event struct {
	Type        string
	AggregateID uuid.UUID
	Payload     json.RawMessage
	OccurredAt  time.Time
}

// Writer enqueues a lifecycle event durably. Enqueue must be called with the
// exec handle from the same resource.TxRunner.RunInTx call as the Resource
// mutation ev describes — that shared transaction is what makes the write
// atomic with the mutation; Writer has no way to enforce this itself, it's
// a caller contract (resourcemanager.Manager is the one intended caller).
type Writer interface {
	Enqueue(ctx context.Context, exec resource.Executor, ev Event) error
}
