package eventbus

import "context"

// NoopPublisher discards every event. It is Step 2's stand-in for the real
// Event Bus (Step 4) — genuine call sites exist (Dispatcher, operation.Tracker)
// so wiring is real, only the transport is fake.
type NoopPublisher struct{}

var _ Publisher = NoopPublisher{}

func (NoopPublisher) Publish(ctx context.Context, ev Event) error { return nil }
