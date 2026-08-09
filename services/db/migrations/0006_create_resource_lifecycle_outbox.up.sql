-- The transactional outbox for Resource Manager's own write paths
-- (RESOURCE_MANAGER.md §8: "writing the Resource row and publishing its
-- lifecycle event must be atomic from the outside observer's perspective").
-- A row here is written inside the same DB transaction as the Resource
-- mutation that caused it (internal/outbox.Writer.Enqueue, called through
-- resource.TxRunner.RunInTx); internal/outbox/postgres.Relay later reads
-- rows here and publishes them through the existing eventbus.Publisher
-- (event_log, migration 0004) -- this table is not itself the durable
-- event log, only the durable queue of "still needs to be published".
--
-- Scope: only resourcemanager's new write paths get this guarantee.
-- dispatcher.go's existing OperationUpdated publish and vslice's remaining
-- handlers (DeployApplication/CreateConfigurationPack/CreateSecret) are a
-- separate, already-tracked gap (IMPLEMENTATION_NOTES.md), not retrofitted
-- here.
CREATE TABLE resource_lifecycle_outbox (
    outbox_id    UUID PRIMARY KEY,
    event_type   TEXT NOT NULL,
    aggregate_id UUID NOT NULL,
    payload      JSONB NOT NULL,
    occurred_at  TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    attempts     INT NOT NULL DEFAULT 0,
    last_error   TEXT
);

-- Relay reads oldest-first (selectBatchSQL: ORDER BY created_at LIMIT $1),
-- with no locking clause -- see outbox/postgres.Relay's doc comment for why
-- that's correct for Step 5's single-Relay-instance topology, not an
-- oversight.
CREATE INDEX resource_lifecycle_outbox_created_at_idx ON resource_lifecycle_outbox (created_at);
