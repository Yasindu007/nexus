-- D-024 (Resource Envelope Parent Scope). §8's "name unique within
-- immediate parent scope" was only approximated by 0001's
-- (organization_id, kind, name) index -- coarser than the spec, and
-- actively wrong for a kind like Environment: two Environments named
-- "dev" in two different Projects of the same Organization are
-- legitimate, but that index rejects the second one.
--
-- Backfilled to organization_id for every existing row, matching every
-- current caller's effective scoping exactly (organization_id was the
-- coarsest safe default 0001 could enforce) -- this migration changes
-- nothing observable for any Resource that doesn't set a finer parent,
-- which as of Step 5 is only resourcemanager.CreateEnvironment.
ALTER TABLE resources ADD COLUMN parent_resource_id UUID;
UPDATE resources SET parent_resource_id = organization_id WHERE parent_resource_id IS NULL;
ALTER TABLE resources ALTER COLUMN parent_resource_id SET NOT NULL;

DROP INDEX resources_org_kind_name_active_idx;

-- Same 'deleted' == resource.PhaseDeleted caveat as 0001's own index --
-- internal/resource/envelope_test.go's
-- TestPhaseDeletedMatchesMigrationLiteral covers this file too, not just
-- 0001, since both hardcode the same literal.
CREATE UNIQUE INDEX resources_org_kind_name_parent_active_idx
    ON resources (organization_id, kind, name, parent_resource_id)
    WHERE status_phase <> 'deleted';
