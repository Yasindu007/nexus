// Package eventbus defines the Publisher seam Step 2 uses at its real
// domain-event call sites (Operation created/updated/terminal — Control
// Plane Spec §4: "Also publishes OperationUpdated for long-running Actions")
// without a real broker existing yet (Event Bus is Step 4, per
// ARCHITECTURE_VERSION.md's build order). Nothing subscribes to these events
// until Step 4, so no in-memory pub/sub is implemented here — see NoopPublisher.
// Swapping in a real broker later is a one-line change in
// cmd/controlplane/main.go; no calling code changes.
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
	Type        string
	OperationID *uuid.UUID
	Payload     json.RawMessage
	OccurredAt  time.Time
}

// Publisher publishes domain events. Publish errors are logged by the caller
// but never fail the invocation that produced the event — event propagation
// is asynchronous and best-effort per the Blueprint's "state propagation is
// always asynchronous" communication rule; a subscriber's absence (or, here,
// every subscriber's absence before Step 4) must never block a command.
type Publisher interface {
	Publish(ctx context.Context, ev Event) error
}
