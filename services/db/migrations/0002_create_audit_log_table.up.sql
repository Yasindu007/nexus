-- The Audit Log (Control Plane Spec §1, §6, D-019) is a permanent,
-- append-only record of every Platform Action invocation attempt.
-- Deliberately its own table, not a row in `resources`: an audit record has
-- no spec/status split, no optimistic-concurrency need, and no RBAC scope of
-- its own (internal/audit/record.go explains this in full).

CREATE TABLE audit_log (
    audit_id            UUID PRIMARY KEY,
    action_id           UUID NOT NULL,
    action_type         TEXT NOT NULL,
    action_version      INT NOT NULL,

    caller_user_id      UUID,
    caller_ai_agent_id  UUID,
    organization_id     UUID NOT NULL,

    target_resource_ids JSONB NOT NULL DEFAULT '[]',

    decision            TEXT NOT NULL,
    matched_rule        TEXT NOT NULL DEFAULT '',

    operation_id        UUID,
    error_code          TEXT NOT NULL DEFAULT '',

    "timestamp"         TIMESTAMPTZ NOT NULL
);

-- Immutability today is enforced at the Go API surface only
-- (audit.Repository exposes Append/List*, no Update/Delete method exists).
-- A DB-level REVOKE UPDATE, DELETE would be a no-op against the single
-- superuser-equivalent role this project's docker-compose currently grants
-- (an owning role's privileges aren't restricted by REVOKE) — real DB-level
-- enforcement needs a non-owning application role, which doesn't exist yet.
-- Flagged for the mandatory security-review pass on this step.

CREATE INDEX audit_log_action_id_idx ON audit_log (action_id);
CREATE INDEX audit_log_operation_id_idx ON audit_log (operation_id);
CREATE INDEX audit_log_organization_id_idx ON audit_log (organization_id);
