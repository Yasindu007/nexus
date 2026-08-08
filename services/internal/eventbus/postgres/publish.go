package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
)

// ErrInvalidEvent indicates a Publish call missing a field the Durable
// Event Bus contract requires — an event with no AggregateID has nothing
// for §7.1's ordering/partitioning guarantee to key off, and an event with
// no Type can never be meaningfully consumed.
var ErrInvalidEvent = errors.New("eventbus: invalid event")

func (b *EventBus) Publish(ctx context.Context, ev eventbus.Event) error {
	if ev.AggregateID == uuid.Nil {
		return fmt.Errorf("%w: AggregateID is required", ErrInvalidEvent)
	}
	if ev.Type == "" {
		return fmt.Errorf("%w: Type is required", ErrInvalidEvent)
	}
	if ev.OccurredAt.IsZero() {
		return fmt.Errorf("%w: OccurredAt is required", ErrInvalidEvent)
	}

	payload := ev.Payload
	if len(payload) == 0 {
		payload = json.RawMessage("{}")
	}

	_, err := b.pool.Exec(ctx, insertEventSQL, uuid.New(), ev.Type, ev.AggregateID, []byte(payload), ev.OccurredAt)
	return err
}
