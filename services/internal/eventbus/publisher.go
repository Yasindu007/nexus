// Package eventbus defines the Durable Event Bus (System Architecture §7.1):
// Publisher, the write side Step 2 already calls at its real domain-event
// call sites (Operation created/updated/terminal — Control Plane Spec §4:
// "Also publishes OperationUpdated for long-running Actions"), and Consumer,
// the read side Step 4 adds for future subscribers (Resource Manager, Step
// 5, is the first real one). See eventbus/postgres for the durable
// implementation of both; NoopPublisher here remains a valid no-op stand-in
// for any call site that legitimately wants one. No named event catalog
// (SecretRotated, IncidentOpened, etc.) lives here — those belong to their
// owning services in later steps; this package is the bus mechanism only.
package eventbus

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Event is a domain event published after a Platform Action or Operation
// state change (D-008).
type Event struct {
	Type string
	// AggregateID is the DDD §7 aggregate-instance this Event is scoped to —
	// the ordering/partition key the Durable Event Bus contract (System
	// Architecture §7.1, "ordered delivery per aggregate") requires. Every
	// Publisher implementation must reject a zero AggregateID at Publish
	// time; an unordered/unpartitioned event violates the contract, not a
	// valid edge case. For today's only real emitter (Dispatcher.runAsync's
	// "OperationUpdated" event), the Operation resource IS the aggregate, so
	// this is the Operation's own resource.Metadata.ResourceID.
	AggregateID uuid.UUID
	Payload     json.RawMessage
	OccurredAt  time.Time
}

// Publisher publishes domain events. Publish errors are logged by the caller
// but never fail the invocation that produced the event — event propagation
// is asynchronous and best-effort per the Blueprint's "state propagation is
// always asynchronous" communication rule; a subscriber's absence must never
// block a command.
type Publisher interface {
	Publish(ctx context.Context, ev Event) error
}
