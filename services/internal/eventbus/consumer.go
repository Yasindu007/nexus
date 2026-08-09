package eventbus

import "context"

// DeliveredEvent is one Event as read back off the log, with the global
// Sequence a consumer group needs to Ack/Fail/resume from (System
// Architecture §7.1's "replay from a given point").
type DeliveredEvent struct {
	Sequence int64
	Event
}

// Consumer is the Event Bus's read side: a durable, ordered stream of
// Events, independently resumable per named consumer group. No real
// consumer exists yet. RESOURCE_MANAGER.md §6 is explicit that Resource
// Manager (Step 5) consumes nothing from this bus — its reconciliation
// loop's "observe current state" step watches Deployment/Capability
// Providers directly, a technical polling/watch relationship against
// infrastructure, not a domain-event subscription (a stale, pre-spec guess
// from the day Step 4 shipped previously claimed otherwise here). Resource
// Graph (Step 6) is expected to be the first real implementer, consuming
// the <Kind>Created/Updated/Deleted/Archived stream Resource Manager
// starts emitting. This defines the shape a future consumer polls against,
// not a running subscriber.
type Consumer interface {
	// Fetch returns up to maxEvents undelivered Events for group, in
	// ascending Sequence order. Returns an empty slice (not an error) when
	// the group is caught up. The same DeliveredEvent may be returned again
	// on a later Fetch if the caller never Acks it — at-least-once, not
	// exactly-once.
	Fetch(ctx context.Context, group string, maxEvents int) ([]DeliveredEvent, error)

	// Ack advances group's cursor to ev.Sequence and clears its failure
	// count. Callers must resolve (Ack or Fail) events from one Fetch batch
	// in ascending Sequence order: acking a later event before an earlier
	// one in the same batch is resolved silently skips the earlier one —
	// there is no per-event gap-tracking behind the cursor. A caller that
	// wants to process a batch concurrently must still Ack/Fail in Sequence
	// order once each result is known (e.g. buffer out-of-order completions
	// and resolve them as a prefix becomes available), not fire-and-forget.
	Ack(ctx context.Context, group string, ev DeliveredEvent) error

	// Fail records one failed delivery attempt of ev for group, tracked
	// independently per event — a different event failing in the same
	// batch never affects ev's own count. The cursor does not advance on
	// Fail, so the next Fetch redelivers ev. After an implementation-defined
	// number of consecutive failures on the same event, the implementation
	// dead-letters it and advances past it automatically — see
	// eventbus/postgres's doc comment for the exact mechanism.
	Fail(ctx context.Context, group string, ev DeliveredEvent, cause error) error

	// Seek moves group's cursor to sequence, which may be earlier than its
	// current position, so the next Fetch replays every Event after that
	// point again. This is §7.1's "replay from a given point" as an
	// explicit operation, not merely a byproduct of a brand-new group
	// starting at sequence 0.
	Seek(ctx context.Context, group string, sequence int64) error
}
