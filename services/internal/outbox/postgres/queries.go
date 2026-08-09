package postgres

const insertOutboxSQL = `
INSERT INTO resource_lifecycle_outbox (outbox_id, event_type, aggregate_id, payload, occurred_at)
VALUES ($1, $2, $3, $4, $5)`

// selectBatchSQL deliberately has no locking clause (no FOR UPDATE SKIP
// LOCKED) — see Relay's doc comment for why that's a correct simplification
// for Step 5's actual deployment topology, not an oversight.
const selectBatchSQL = `
SELECT outbox_id, event_type, aggregate_id, payload, occurred_at
FROM resource_lifecycle_outbox
ORDER BY created_at
LIMIT $1`

const deleteOutboxRowSQL = `DELETE FROM resource_lifecycle_outbox WHERE outbox_id = $1`

const recordOutboxFailureSQL = `
UPDATE resource_lifecycle_outbox SET attempts = attempts + 1, last_error = $2 WHERE outbox_id = $1`
