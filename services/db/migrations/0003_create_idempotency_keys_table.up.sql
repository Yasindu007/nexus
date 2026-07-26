-- Backs API Standards §5's Idempotency-Key contract. No TTL/GC column or
-- cleanup job in Step 2 -- fine at Vertical Slice volume, revisit before real
-- load (log-implementation-note candidate).
--
-- response is TEXT, not JSONB: the replayed response must be the caller's
-- original response bytes verbatim ("returns the original response rather
-- than re-executing"). JSONB normalizes key order and whitespace on
-- storage, which would silently change the replayed body's byte content
-- (though not its meaning) -- TEXT preserves exactly what was written.
--
-- caller_subject_id, organization_id, and target_resource_id are part of the
-- primary key, not just stored columns: an Idempotency-Key is a
-- client-supplied string, so without scoping by caller, one caller reusing
-- (or guessing/observing) another caller's key for the same actionType would
-- replay that other caller's stored response verbatim -- including resource
-- data -- with zero policy re-evaluation for the actual current caller.
-- Scoping by caller alone still isn't enough: the same caller may hold
-- RoleAssignments in multiple Organizations, so scoping by organization_id
-- too prevents that same caller from getting back a stale response captured
-- in a different Organization (or none) for the same key+actionType, which
-- would otherwise skip policy evaluation for the real request's actual
-- Organization. Even key+actionType+caller+organization isn't enough: a
-- caller can hold a Resource-scope RoleAssignment restricted to one specific
-- resource with no organization-wide grant -- without target_resource_id
-- too, reusing the same key against a different resource the caller has no
-- grant on would replay the first resource's cached success for the second,
-- again skipping policy evaluation for the real request (security-review
-- finding, Control Plane step). uuid.Nil (the all-zero UUID) is stored
-- as-is for creation-style actions, which have no target resource.

CREATE TABLE idempotency_keys (
    key                TEXT NOT NULL,
    action_type        TEXT NOT NULL,
    caller_subject_id  UUID NOT NULL,
    organization_id    UUID NOT NULL,
    target_resource_id UUID NOT NULL,
    status_code        INT NOT NULL,
    response           TEXT NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (key, action_type, caller_subject_id, organization_id, target_resource_id)
);
