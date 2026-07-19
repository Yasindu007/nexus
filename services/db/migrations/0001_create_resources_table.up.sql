-- One table for every Resource kind (Core Resource Model §2), not
-- table-per-kind: the generic envelope is kind-agnostic by design (D-006),
-- and a shared table avoids a migration per new kind. Per-kind schema
-- validation is deferred to Resource Manager (Step 5), not enforced here.

CREATE TABLE resources (
    resource_id       UUID PRIMARY KEY,
    kind              TEXT NOT NULL,
    organization_id   UUID NOT NULL,

    name              TEXT NOT NULL,
    labels            JSONB NOT NULL DEFAULT '{}',
    annotations       JSONB NOT NULL DEFAULT '{}',

    management_mode   TEXT NOT NULL,
    owner_id          UUID NOT NULL,

    created_by        UUID NOT NULL,
    updated_by        UUID NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    resource_version  BIGINT NOT NULL DEFAULT 1,

    spec              JSONB NOT NULL DEFAULT '{}',

    -- status_phase/status_drift are flattened into real columns (not buried
    -- inside a single status JSONB blob) because the generic layer itself
    -- needs to filter/index on them -- e.g. Step 5's "list all drifted
    -- resources". status_conditions/status_extra stay JSONB since they're
    -- arrays/opaque per-kind data rarely filtered at this layer.
    status_phase       TEXT NOT NULL,
    status_drift       TEXT NOT NULL,
    status_conditions JSONB NOT NULL DEFAULT '[]',
    status_extra      JSONB NOT NULL DEFAULT '{}'
);

-- Approximates §8's "name unique within immediate parent scope" using the one
-- universal tenant field the envelope carries (organizationId) -- the
-- coarsest safe default given the envelope has no generic parentId field.
-- Excludes deleted resources so a deleted resource's name can be reused,
-- consistent with "retained but excluded from active queries" (§8).
--
-- The 'deleted' literal below must match resource.PhaseDeleted's Go string
-- value exactly -- a static index predicate can't reference a Go constant.
-- internal/resource/envelope_test.go's TestPhaseDeletedMatchesMigrationLiteral
-- fails loudly if that constant is ever renamed without updating this file.
CREATE UNIQUE INDEX resources_org_kind_name_active_idx
    ON resources (organization_id, kind, name)
    WHERE status_phase <> 'deleted';

CREATE INDEX resources_org_kind_idx ON resources (organization_id, kind);
CREATE INDEX resources_status_phase_idx ON resources (status_phase);
CREATE INDEX resources_status_drift_idx ON resources (status_drift);
