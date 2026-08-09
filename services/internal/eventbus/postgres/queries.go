package postgres

// publishLockSQL takes a transaction-scoped advisory lock (auto-released on
// commit or rollback), serializing every Publish call. This isn't a
// performance choice -- it's what makes event_log.sequence (a
// GENERATED ALWAYS AS IDENTITY column, allocated at INSERT time, not at
// COMMIT time) actually safe to use as a delivery cursor: without it, two
// concurrent Publish transactions can commit out of allocation order (the
// transaction that allocated the higher sequence can become visible
// first), and once a consumer's cursor advances past that gap, the
// lower-sequence event -- now permanently invisible under MVCC to any
// future "sequence > cursor" query -- is skipped forever, silently
// violating at-least-once delivery (code-review finding). The lock key is
// an arbitrary fixed constant scoped to this table, not derived from any
// row data.
const publishLockSQL = `SELECT pg_advisory_xact_lock(hashtext('nexus_event_log_publish'))`

const insertEventSQL = `
INSERT INTO event_log (event_id, event_type, aggregate_id, payload, occurred_at)
VALUES ($1, $2, $3, $4, $5)`

const ensureCursorSQL = `
INSERT INTO event_consumer_cursors (consumer_group)
VALUES ($1)
ON CONFLICT (consumer_group) DO NOTHING`

const fetchEventsSQL = `
SELECT sequence, event_type, aggregate_id, payload, occurred_at
FROM event_log
WHERE sequence > (SELECT last_sequence FROM event_consumer_cursors WHERE consumer_group = $1)
ORDER BY sequence
LIMIT $2`

// ackSQL never moves last_sequence backward (GREATEST) — a defensive floor,
// not a fix for out-of-order resolution within a batch: acking a later
// event before an earlier one in the same batch still advances past the
// earlier one (see event_consumer_cursors's migration comment). It also
// removes any in-flight delivery-attempt row for the acked event, since a
// successful Ack means that event is no longer in-flight.
const ackSQL = `
UPDATE event_consumer_cursors
SET last_sequence = GREATEST(last_sequence, $2), updated_at = now()
WHERE consumer_group = $1`

const deleteDeliveryAttemptSQL = `
DELETE FROM event_delivery_attempts WHERE consumer_group = $1 AND event_sequence = $2`

const recordFailureSQL = `
INSERT INTO event_delivery_attempts (consumer_group, event_sequence, attempt_count, last_error)
VALUES ($1, $2, 1, $3)
ON CONFLICT (consumer_group, event_sequence) DO UPDATE
SET attempt_count = event_delivery_attempts.attempt_count + 1, last_error = $3, updated_at = now()
RETURNING attempt_count`

const insertDeadLetterSQL = `
INSERT INTO event_dead_letters (dead_letter_id, event_sequence, consumer_group, failure_count, last_error)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (event_sequence, consumer_group) DO NOTHING`

const seekSQL = `
INSERT INTO event_consumer_cursors (consumer_group, last_sequence)
VALUES ($1, $2)
ON CONFLICT (consumer_group) DO UPDATE
SET last_sequence = $2, updated_at = now()`

// clearDeliveryAttemptsAfterSQL resets any in-flight failure streak for
// events a Seek is about to make eligible for redelivery — otherwise an
// event that already had attempts recorded before the Seek would carry
// that count into its replayed delivery, potentially dead-lettering it
// after fewer genuinely-new failures than DefaultMaxDeliveryAttempts.
const clearDeliveryAttemptsAfterSQL = `
DELETE FROM event_delivery_attempts WHERE consumer_group = $1 AND event_sequence > $2`
