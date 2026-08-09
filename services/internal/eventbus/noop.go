package eventbus

import "context"

// NoopPublisher discards every event. It was Step 2's stand-in for the real
// Event Bus (now eventbus/postgres, Step 4) and remains a valid choice for
// any call site that legitimately wants a no-op — e.g. tests that only need
// to satisfy dispatcher.New's signature without asserting on published
// events.
type NoopPublisher struct{}

var _ Publisher = NoopPublisher{}

func (NoopPublisher) Publish(ctx context.Context, ev Event) error { return nil }
