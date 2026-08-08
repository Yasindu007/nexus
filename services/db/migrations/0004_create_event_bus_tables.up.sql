-- The Durable Event Bus (System Architecture §7.1, D-008). Four tables,
-- since four distinct concerns need durable storage: the log itself, each
-- consumer group's read position, per-(group, event) delivery-attempt
-- tracking, and poison messages that keep failing.
--
-- No concrete broker (Kafka/NATS/RabbitMQ) is chosen here -- CLAUDE.md
-- defers technology-tier product choices until after the Vertical Slice
-- (Step 10). This is a Postgres-backed durable log that satisfies §7.1's
-- required properties (at-least-once delivery, ordered-per-aggregate,
-- consumer groups, replay, partitioning, dead-letter queue) with the one
-- Postgres instance the platform already runs -- not presented as the
-- permanent choice, only the one available before a technology decision
-- is made.

-- event_log is the durable, append-only log every Publish call inserts
-- into and every consumer group reads from independently. `sequence` is a
-- single global, monotonic offset (Postgres IDENTITY column) serving two
-- roles at once: it's the unit "replay from a given point" (§7.1) resumes
-- from, and -- combined with the aggregate_id index below -- it's what
-- makes "ordered delivery per aggregate" (DDD §7's aggregate-instance
-- ordering) a cheap query rather than a separate per-aggregate sequence.
--
-- aggregate_id is the logical partition key §7.1 asks for. Physical
-- Postgres table partitioning (PARTITION BY HASH(aggregate_id)) is
-- deliberately not done: the contract requires the property (events are
-- partitionable by aggregate), not a specific physical mechanism, and
-- physical partitioning is exactly the kind of tuning decision that
-- belongs in the technology tier, not here.
CREATE TABLE event_log (
    sequence     BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id     UUID NOT NULL UNIQUE,
    event_type   TEXT NOT NULL,
    aggregate_id UUID NOT NULL,
    payload      JSONB NOT NULL DEFAULT '{}',
    occurred_at  TIMESTAMPTZ NOT NULL,
    recorded_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX event_log_aggregate_id_sequence_idx ON event_log (aggregate_id, sequence);
CREATE INDEX event_log_event_type_idx ON event_log (event_type);

-- event_consumer_cursors holds one row per named consumer group: only its
-- read position (last_sequence). This -- not SELECT ... FOR UPDATE SKIP
-- LOCKED -- is what gives §7.1's "consumer groups don't compete for the
-- same message": each group has its own cursor over the same append-only
-- log, so groups are independent by construction. SKIP LOCKED would solve
-- a different problem (splitting one group's work across competing worker
-- replicas within that group), which is out of scope until a real
-- consumer with multiple replicas exists.
--
-- Correctness note: last_sequence only ever moves forward (enforced in Go
-- via GREATEST, not here) and Ack(ev) sets it to ev.Sequence directly --
-- callers must resolve (Ack or Fail) fetched events in Sequence order
-- within a group. Acking a later event before an earlier one in the same
-- fetched batch is resolved will advance the cursor past the earlier one,
-- silently skipping it. There is no per-event gap-tracking here (e.g. a
-- bitmap of specifically-acked sequences beyond the contiguous cursor) --
-- that is real additional complexity deliberately deferred: no consumer
-- exists yet to require concurrent/out-of-order batch processing, and
-- building it now would be speculative.
CREATE TABLE event_consumer_cursors (
    consumer_group TEXT NOT NULL PRIMARY KEY,
    last_sequence  BIGINT NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- event_delivery_attempts tracks failed-delivery attempts per (consumer
-- group, event), not per consumer group alone -- a shared per-group
-- counter would conflate failures on different events within the same
-- fetched batch (e.g. one event failing twice and a different event
-- failing three times would together read as "5 failures" against
-- whichever one happened to be passed to the 5th Fail call). A row here
-- is removed once its event is Acked or dead-lettered, so the table only
-- ever holds genuinely in-flight failure streaks.
CREATE TABLE event_delivery_attempts (
    consumer_group TEXT NOT NULL,
    event_sequence BIGINT NOT NULL REFERENCES event_log (sequence),
    attempt_count  INT NOT NULL DEFAULT 0,
    last_error     TEXT NOT NULL DEFAULT '',
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (consumer_group, event_sequence)
);

-- event_dead_letters is the poison-message landing zone (§7.1's "dead
-- letter queue for poison messages"). Keyed per (event_sequence,
-- consumer_group), not just event_sequence: one group can fail
-- repeatedly on an event a different group processes successfully, so
-- dead-letter status is scoped per group, matching every other
-- independence property in this schema.
CREATE TABLE event_dead_letters (
    dead_letter_id   UUID NOT NULL PRIMARY KEY,
    event_sequence   BIGINT NOT NULL REFERENCES event_log (sequence),
    consumer_group   TEXT NOT NULL,
    failure_count    INT NOT NULL,
    last_error       TEXT NOT NULL,
    dead_lettered_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (event_sequence, consumer_group)
);
