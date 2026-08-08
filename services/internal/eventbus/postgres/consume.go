package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
)

func (b *EventBus) Fetch(ctx context.Context, group string, maxEvents int) ([]eventbus.DeliveredEvent, error) {
	if _, err := b.pool.Exec(ctx, ensureCursorSQL, group); err != nil {
		return nil, err
	}

	rows, err := b.pool.Query(ctx, fetchEventsSQL, group, maxEvents)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []eventbus.DeliveredEvent
	for rows.Next() {
		var (
			seq         int64
			eventType   string
			aggregateID uuid.UUID
			payloadRaw  []byte
			occurredAt  time.Time
		)
		if err := rows.Scan(&seq, &eventType, &aggregateID, &payloadRaw, &occurredAt); err != nil {
			return nil, err
		}
		out = append(out, eventbus.DeliveredEvent{
			Sequence: seq,
			Event: eventbus.Event{
				Type:        eventType,
				AggregateID: aggregateID,
				Payload:     json.RawMessage(payloadRaw),
				OccurredAt:  occurredAt,
			},
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (b *EventBus) Ack(ctx context.Context, group string, ev eventbus.DeliveredEvent) error {
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op

	if _, err := tx.Exec(ctx, ackSQL, group, ev.Sequence); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, deleteDeliveryAttemptSQL, group, ev.Sequence); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Fail records one failed delivery of ev for group, tracked per (group, ev)
// — not per group alone — so failures on different events within the same
// fetched batch never conflate their attempt counts. Once ev's own
// consecutive-failure count reaches DefaultMaxDeliveryAttempts, ev is
// atomically dead-lettered and the cursor advances past it — a poison
// message can retry at most DefaultMaxDeliveryAttempts times before it can
// no longer wedge the group, satisfying the Durable Event Bus contract's
// dead-letter-queue requirement (System Architecture §7.1).
func (b *EventBus) Fail(ctx context.Context, group string, ev eventbus.DeliveredEvent, cause error) error {
	errMsg := ""
	if cause != nil {
		errMsg = cause.Error()
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op

	var attempts int
	if err := tx.QueryRow(ctx, recordFailureSQL, group, ev.Sequence, errMsg).Scan(&attempts); err != nil {
		return err
	}

	if attempts >= DefaultMaxDeliveryAttempts {
		if _, err := tx.Exec(ctx, insertDeadLetterSQL, uuid.New(), ev.Sequence, group, attempts, errMsg); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, ackSQL, group, ev.Sequence); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, deleteDeliveryAttemptSQL, group, ev.Sequence); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (b *EventBus) Seek(ctx context.Context, group string, sequence int64) error {
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op

	if _, err := tx.Exec(ctx, seekSQL, group, sequence); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, clearDeliveryAttemptsAfterSQL, group, sequence); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
