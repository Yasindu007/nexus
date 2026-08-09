//go:build integration

package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/dbtest"
	"github.com/nexus-cloud-platform/nexus/internal/eventbus"
)

func TestEventBus_PublishThenFetch(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()
	group := uuid.NewString()
	aggregateID := uuid.New()

	for _, evtType := range []string{"OrganizationCreated", "ProjectCreated", "ApplicationCreated"} {
		if err := bus.Publish(ctx, eventbus.Event{Type: evtType, AggregateID: aggregateID, OccurredAt: time.Now()}); err != nil {
			t.Fatalf("Publish(%s): %v", evtType, err)
		}
	}

	got, err := bus.Fetch(ctx, group, 10)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("Fetch: got %d events, want 3", len(got))
	}
	want := []string{"OrganizationCreated", "ProjectCreated", "ApplicationCreated"}
	for i, ev := range got {
		if ev.Type != want[i] {
			t.Errorf("Fetch()[%d].Type = %s, want %s", i, ev.Type, want[i])
		}
		if i > 0 && ev.Sequence <= got[i-1].Sequence {
			t.Errorf("Fetch()[%d].Sequence = %d, not increasing from %d", i, ev.Sequence, got[i-1].Sequence)
		}
	}
}

// TestEventBus_Publish_ConcurrentPublishesPreserveOrder is the regression
// test for the code-review finding that event_log.sequence (a GENERATED
// ALWAYS AS IDENTITY column) is allocated at INSERT time, not COMMIT time:
// without Publish's advisory-lock serialization, two concurrent
// transactions could commit out of allocation order, and a Fetch landing
// in that window could observe the higher sequence while the lower one was
// still invisible — permanently skipping it once a consumer's cursor
// advanced past the gap. With every Publish call serialized, N concurrent
// Publish calls must always result in N contiguous, gap-free sequences,
// all visible together once every call has returned.
func TestEventBus_Publish_ConcurrentPublishesPreserveOrder(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()
	group := uuid.NewString()
	aggregateID := uuid.New()

	const n = 20
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = bus.Publish(ctx, eventbus.Event{Type: "Concurrent", AggregateID: aggregateID, OccurredAt: time.Now()})
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("Publish %d: %v", i, err)
		}
	}

	got, err := bus.Fetch(ctx, group, n+1)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(got) != n {
		t.Fatalf("Fetch: got %d events, want %d (no event should be skipped)", len(got), n)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Sequence != got[i-1].Sequence+1 {
			t.Fatalf("Fetch()[%d].Sequence = %d, want %d (contiguous, gap-free sequence)", i, got[i].Sequence, got[i-1].Sequence+1)
		}
	}
}

func TestEventBus_TwoConsumerGroupsDontCompete(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()
	aggregateID := uuid.New()

	if err := bus.Publish(ctx, eventbus.Event{Type: "SecretRotated", AggregateID: aggregateID, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	groupA, groupB := uuid.NewString(), uuid.NewString()

	gotA, err := bus.Fetch(ctx, groupA, 10)
	if err != nil {
		t.Fatalf("Fetch group A: %v", err)
	}
	if len(gotA) != 1 {
		t.Fatalf("Fetch group A: got %d events, want 1", len(gotA))
	}
	if err := bus.Ack(ctx, groupA, gotA[0]); err != nil {
		t.Fatalf("Ack group A: %v", err)
	}

	// Acking group A must not advance group B's independent cursor.
	gotB, err := bus.Fetch(ctx, groupB, 10)
	if err != nil {
		t.Fatalf("Fetch group B: %v", err)
	}
	if len(gotB) != 1 {
		t.Fatalf("Fetch group B: got %d events, want 1 (groups must not compete for the same message)", len(gotB))
	}
}

func TestEventBus_AckAdvancesCursor_FailDoesNot(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()
	group := uuid.NewString()
	aggregateID := uuid.New()

	if err := bus.Publish(ctx, eventbus.Event{Type: "DeploymentStarted", AggregateID: aggregateID, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	got, err := bus.Fetch(ctx, group, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("Fetch: got %v, %d events, want 1 event no error", err, len(got))
	}
	ev := got[0]

	if err := bus.Fail(ctx, group, ev, errors.New("handler exploded")); err != nil {
		t.Fatalf("Fail: %v", err)
	}
	redelivered, err := bus.Fetch(ctx, group, 10)
	if err != nil {
		t.Fatalf("Fetch after Fail: %v", err)
	}
	if len(redelivered) != 1 || redelivered[0].Sequence != ev.Sequence {
		t.Fatalf("Fetch after Fail: got %+v, want the same event redelivered (cursor must not advance on Fail)", redelivered)
	}

	if err := bus.Ack(ctx, group, ev); err != nil {
		t.Fatalf("Ack: %v", err)
	}
	afterAck, err := bus.Fetch(ctx, group, 10)
	if err != nil {
		t.Fatalf("Fetch after Ack: %v", err)
	}
	if len(afterAck) != 0 {
		t.Fatalf("Fetch after Ack: got %d events, want 0 (cursor must advance on Ack)", len(afterAck))
	}
}

func TestEventBus_OrderedPerAggregate(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()
	group := uuid.NewString()
	aggregateA, aggregateB := uuid.New(), uuid.New()

	// Interleave publishes across two aggregates.
	if err := bus.Publish(ctx, eventbus.Event{Type: "A1", AggregateID: aggregateA, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish A1: %v", err)
	}
	if err := bus.Publish(ctx, eventbus.Event{Type: "B1", AggregateID: aggregateB, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish B1: %v", err)
	}
	if err := bus.Publish(ctx, eventbus.Event{Type: "A2", AggregateID: aggregateA, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish A2: %v", err)
	}
	if err := bus.Publish(ctx, eventbus.Event{Type: "B2", AggregateID: aggregateB, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish B2: %v", err)
	}

	got, err := bus.Fetch(ctx, group, 10)
	if err != nil || len(got) != 4 {
		t.Fatalf("Fetch: got %v, %d events, want 4 no error", err, len(got))
	}

	var aOrder, bOrder []string
	for _, ev := range got {
		switch ev.AggregateID {
		case aggregateA:
			aOrder = append(aOrder, ev.Type)
		case aggregateB:
			bOrder = append(bOrder, ev.Type)
		}
	}
	if len(aOrder) != 2 || aOrder[0] != "A1" || aOrder[1] != "A2" {
		t.Errorf("aggregate A order = %v, want [A1 A2]", aOrder)
	}
	if len(bOrder) != 2 || bOrder[0] != "B1" || bOrder[1] != "B2" {
		t.Errorf("aggregate B order = %v, want [B1 B2]", bOrder)
	}
}

func TestEventBus_ReplayViaSeek(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()
	group := uuid.NewString()
	aggregateID := uuid.New()

	for _, evtType := range []string{"E1", "E2", "E3"} {
		if err := bus.Publish(ctx, eventbus.Event{Type: evtType, AggregateID: aggregateID, OccurredAt: time.Now()}); err != nil {
			t.Fatalf("Publish(%s): %v", evtType, err)
		}
	}

	got, err := bus.Fetch(ctx, group, 10)
	if err != nil || len(got) != 3 {
		t.Fatalf("Fetch: got %v, %d events, want 3 no error", err, len(got))
	}
	for _, ev := range got {
		if err := bus.Ack(ctx, group, ev); err != nil {
			t.Fatalf("Ack: %v", err)
		}
	}

	caughtUp, err := bus.Fetch(ctx, group, 10)
	if err != nil || len(caughtUp) != 0 {
		t.Fatalf("Fetch after acking everything: got %v, %d events, want 0", err, len(caughtUp))
	}

	// Seek back to before the first event; the next Fetch must replay all 3.
	if err := bus.Seek(ctx, group, 0); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	replayed, err := bus.Fetch(ctx, group, 10)
	if err != nil {
		t.Fatalf("Fetch after Seek: %v", err)
	}
	if len(replayed) != 3 {
		t.Fatalf("Fetch after Seek: got %d events, want 3 replayed", len(replayed))
	}
}

func TestEventBus_PoisonMessageDeadLetters(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()
	group := uuid.NewString()
	aggregateID := uuid.New()

	if err := bus.Publish(ctx, eventbus.Event{Type: "PoisonEvent", AggregateID: aggregateID, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	got, err := bus.Fetch(ctx, group, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("Fetch: got %v, %d events, want 1 no error", err, len(got))
	}
	ev := got[0]

	for i := 0; i < DefaultMaxDeliveryAttempts; i++ {
		if err := bus.Fail(ctx, group, ev, errors.New("still exploding")); err != nil {
			t.Fatalf("Fail attempt %d: %v", i+1, err)
		}
	}

	var deadLetterCount int
	err = pool.QueryRow(ctx,
		`SELECT count(*) FROM event_dead_letters WHERE event_sequence = $1 AND consumer_group = $2`,
		ev.Sequence, group,
	).Scan(&deadLetterCount)
	if err != nil {
		t.Fatalf("query event_dead_letters: %v", err)
	}
	if deadLetterCount != 1 {
		t.Fatalf("event_dead_letters row count = %d, want 1 after %d failed attempts", deadLetterCount, DefaultMaxDeliveryAttempts)
	}

	// The poison message must not wedge the group — the cursor advances past
	// it once dead-lettered.
	afterDeadLetter, err := bus.Fetch(ctx, group, 10)
	if err != nil {
		t.Fatalf("Fetch after dead-lettering: %v", err)
	}
	if len(afterDeadLetter) != 0 {
		t.Fatalf("Fetch after dead-lettering: got %d events, want 0 (cursor must advance past a dead-lettered event)", len(afterDeadLetter))
	}
}

func TestEventBus_Publish_RejectsNilAggregateID(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()

	err := bus.Publish(ctx, eventbus.Event{Type: "NoAggregate", AggregateID: uuid.New(), OccurredAt: time.Now()})
	if err != nil {
		t.Fatalf("Publish with a valid Event: unexpected error %v", err)
	}

	err = bus.Publish(ctx, eventbus.Event{Type: "NoAggregate", OccurredAt: time.Now()})
	if !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("Publish with uuid.Nil AggregateID: got %v, want ErrInvalidEvent", err)
	}
}

func TestEventBus_Publish_RejectsZeroOccurredAt(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()

	err := bus.Publish(ctx, eventbus.Event{Type: "NoTimestamp", AggregateID: uuid.New()})
	if !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("Publish with zero OccurredAt: got %v, want ErrInvalidEvent", err)
	}
}

// TestEventBus_Ack_DoesNotMoveCursorBackward is the regression test for the
// code-review finding that Ack set last_sequence unconditionally: acking an
// earlier event (Sequence 1) after a later one (Sequence 2) was already
// acked must not un-advance the group's cursor.
func TestEventBus_Ack_DoesNotMoveCursorBackward(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()
	group := uuid.NewString()
	aggregateID := uuid.New()

	if err := bus.Publish(ctx, eventbus.Event{Type: "First", AggregateID: aggregateID, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish First: %v", err)
	}
	if err := bus.Publish(ctx, eventbus.Event{Type: "Second", AggregateID: aggregateID, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish Second: %v", err)
	}

	got, err := bus.Fetch(ctx, group, 10)
	if err != nil || len(got) != 2 {
		t.Fatalf("Fetch: got %v, %d events, want 2 no error", err, len(got))
	}
	first, second := got[0], got[1]

	if err := bus.Ack(ctx, group, second); err != nil {
		t.Fatalf("Ack second: %v", err)
	}
	// Acking the earlier event after the later one must not move the
	// cursor backward (GREATEST guard).
	if err := bus.Ack(ctx, group, first); err != nil {
		t.Fatalf("Ack first: %v", err)
	}

	caughtUp, err := bus.Fetch(ctx, group, 10)
	if err != nil {
		t.Fatalf("Fetch after both Acks: %v", err)
	}
	if len(caughtUp) != 0 {
		t.Fatalf("Fetch after both Acks: got %d events, want 0 (cursor must not have moved backward)", len(caughtUp))
	}
}

// TestEventBus_Fail_TracksAttemptsPerEvent is the regression test for the
// code-review finding that attempt_count was tracked per consumer_group
// only: two different events in the same fetched batch failing independent
// numbers of times must not share, or contaminate, each other's counts.
func TestEventBus_Fail_TracksAttemptsPerEvent(t *testing.T) {
	pool := dbtest.NewTestPool(t)
	bus := New(pool)
	ctx := context.Background()
	group := uuid.NewString()
	aggregateID := uuid.New()

	if err := bus.Publish(ctx, eventbus.Event{Type: "FailsOnce", AggregateID: aggregateID, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish FailsOnce: %v", err)
	}
	if err := bus.Publish(ctx, eventbus.Event{Type: "FailsRepeatedly", AggregateID: aggregateID, OccurredAt: time.Now()}); err != nil {
		t.Fatalf("Publish FailsRepeatedly: %v", err)
	}

	got, err := bus.Fetch(ctx, group, 10)
	if err != nil || len(got) != 2 {
		t.Fatalf("Fetch: got %v, %d events, want 2 no error", err, len(got))
	}
	failsOnce, failsRepeatedly := got[0], got[1]

	// failsOnce fails a single time, well under the dead-letter threshold.
	if err := bus.Fail(ctx, group, failsOnce, errors.New("transient")); err != nil {
		t.Fatalf("Fail failsOnce: %v", err)
	}
	// failsRepeatedly fails enough times, interleaved, to be dead-lettered
	// on its own — this must not be accelerated or slowed by failsOnce's
	// independent, separate failure above.
	for i := 0; i < DefaultMaxDeliveryAttempts; i++ {
		if err := bus.Fail(ctx, group, failsRepeatedly, errors.New("permanent")); err != nil {
			t.Fatalf("Fail failsRepeatedly attempt %d: %v", i+1, err)
		}
	}

	// Assert directly against the tables rather than via Fetch: once
	// failsRepeatedly (the later event) is dead-lettered, the cursor
	// advances past it, which — per the documented ordering constraint —
	// would also skip the still-unresolved failsOnce in a Fetch-based
	// check. That's the accepted limitation this test isn't exercising;
	// what it verifies is that the two events' attempt counts stayed
	// independent, which a direct table read confirms without depending on
	// cursor/resolution order.
	var deadLetteredEvents []int64
	rows, err := pool.Query(ctx, `SELECT event_sequence FROM event_dead_letters WHERE consumer_group = $1`, group)
	if err != nil {
		t.Fatalf("query event_dead_letters: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var seq int64
		if err := rows.Scan(&seq); err != nil {
			t.Fatalf("scan event_dead_letters: %v", err)
		}
		deadLetteredEvents = append(deadLetteredEvents, seq)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate event_dead_letters: %v", err)
	}

	if len(deadLetteredEvents) != 1 || deadLetteredEvents[0] != failsRepeatedly.Sequence {
		t.Fatalf("dead-lettered events = %v, want exactly [%d] (only failsRepeatedly, not failsOnce)",
			deadLetteredEvents, failsRepeatedly.Sequence)
	}

	var failsOnceAttempts int
	err = pool.QueryRow(ctx,
		`SELECT attempt_count FROM event_delivery_attempts WHERE consumer_group = $1 AND event_sequence = $2`,
		group, failsOnce.Sequence,
	).Scan(&failsOnceAttempts)
	if err != nil {
		t.Fatalf("query event_delivery_attempts for failsOnce: %v", err)
	}
	if failsOnceAttempts != 1 {
		t.Fatalf("failsOnce attempt_count = %d, want 1 (must not be inflated by failsRepeatedly's independent failures)", failsOnceAttempts)
	}
}
