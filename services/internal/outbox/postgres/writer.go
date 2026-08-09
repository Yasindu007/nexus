// Package postgres implements the outbox package's Writer and Relay against
// PostgreSQL, backed by the resource_lifecycle_outbox table (migration
// 0006).
package postgres

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/outbox"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// Writer implements outbox.Writer. It holds no connection or pool of its
// own — Enqueue always runs through whatever transaction the caller's
// resource.TxRunner.RunInTx handed it via exec, which is what makes the
// enqueue atomic with the Resource mutation that caused it.
type Writer struct{}

// NewWriter returns a Writer. Stateless — a package-level value would do
// just as well, but a constructor matches this codebase's convention for
// every other <pkg>/postgres implementation.
func NewWriter() Writer { return Writer{} }

var _ outbox.Writer = Writer{}

func (Writer) Enqueue(ctx context.Context, exec resource.Executor, ev outbox.Event) error {
	payload := ev.Payload
	if len(payload) == 0 {
		payload = json.RawMessage("{}")
	}
	_, err := exec.Exec(ctx, insertOutboxSQL, uuid.New(), ev.Type, ev.AggregateID, []byte(payload), ev.OccurredAt)
	return err
}
