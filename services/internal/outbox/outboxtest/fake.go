// Package outboxtest provides an in-memory fake outbox.Writer for fast unit
// tests of resourcemanager.Manager, which needs to assert that a mutation
// enqueued the lifecycle event it claims to, without a real Postgres
// instance or Relay running.
package outboxtest

import (
	"context"
	"sync"

	"github.com/nexus-cloud-platform/nexus/internal/outbox"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// Writer records every Enqueue call in order. It never returns an error —
// Manager's own tests are the ones responsible for asserting failure
// handling around resource.TxRunner.RunInTx itself, not around Writer.
type Writer struct {
	mu     sync.Mutex
	events []outbox.Event
}

// New returns an empty Writer.
func New() *Writer {
	return &Writer{}
}

var _ outbox.Writer = (*Writer)(nil)

func (w *Writer) Enqueue(_ context.Context, _ resource.Executor, ev outbox.Event) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.events = append(w.events, ev)
	return nil
}

// Events returns a copy of every Event recorded so far, in enqueue order.
func (w *Writer) Events() []outbox.Event {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]outbox.Event, len(w.events))
	copy(out, w.events)
	return out
}
