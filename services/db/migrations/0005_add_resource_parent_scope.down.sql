DROP INDEX resources_org_kind_name_parent_active_idx;
CREATE UNIQUE INDEX resources_org_kind_name_active_idx
    ON resources (organization_id, kind, name)
    WHERE status_phase <> 'deleted';
ALTER TABLE resources DROP COLUMN parent_resource_id;
