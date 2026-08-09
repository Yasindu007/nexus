package postgres

import (
	"encoding/json"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

const resourceColumns = `resource_id, kind, organization_id, parent_resource_id, name, labels, annotations,
	management_mode, owner_id, created_by, updated_by, created_at, updated_at,
	resource_version, spec, status_phase, status_drift, status_conditions, status_extra`

const insertResourceSQL = `
INSERT INTO resources (
	resource_id, kind, organization_id, parent_resource_id, name, labels, annotations,
	management_mode, owner_id, created_by, updated_by, created_at, updated_at,
	spec, status_phase, status_drift, status_conditions, status_extra
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
RETURNING ` + resourceColumns

const getResourceSQL = `SELECT ` + resourceColumns + ` FROM resources WHERE resource_id = $1`

const updateStatusSQL = `
UPDATE resources SET
	status_phase = $1, status_drift = $2, status_conditions = $3, status_extra = $4,
	resource_version = resource_version + 1, updated_at = now()
WHERE resource_id = $5 AND resource_version = $6
RETURNING ` + resourceColumns

const setManagementModeSQL = `
UPDATE resources SET
	management_mode = $1, resource_version = resource_version + 1, updated_at = now()
WHERE resource_id = $2 AND resource_version = $3
RETURNING ` + resourceColumns

// deleteResourceSQL takes the deleted-phase value as a parameter ($3) rather
// than a literal, so it can never drift from resource.PhaseDeleted the way a
// hardcoded SQL string could.
const deleteResourceSQL = `
UPDATE resources SET
	status_phase = $3, resource_version = resource_version + 1, updated_at = now()
WHERE resource_id = $1 AND resource_version = $2
RETURNING ` + resourceColumns

const selectVersionSQL = `SELECT resource_version FROM resources WHERE resource_id = $1`

// scanner is satisfied by both pgx.Row (QueryRow) and pgx.Rows (Query), so
// scanResource works for both a single-row lookup and a List loop.
type scanner interface {
	Scan(dest ...any) error
}

func scanResource(row scanner) (resource.Resource, error) {
	var res resource.Resource
	var kindStr, mgmtStr, phaseStr, driftStr string
	var labelsRaw, annotationsRaw, specRaw, conditionsRaw, statusExtraRaw []byte

	err := row.Scan(
		&res.Metadata.ResourceID, &kindStr, &res.Metadata.OrganizationID, &res.Metadata.ParentResourceID, &res.Metadata.Name,
		&labelsRaw, &annotationsRaw, &mgmtStr, &res.Metadata.OwnerID,
		&res.Metadata.CreatedBy, &res.Metadata.UpdatedBy, &res.Metadata.CreatedAt, &res.Metadata.UpdatedAt,
		&res.Metadata.ResourceVersion, &specRaw, &phaseStr, &driftStr, &conditionsRaw, &statusExtraRaw,
	)
	if err != nil {
		return resource.Resource{}, err
	}

	res.Metadata.Kind = resource.Kind(kindStr)
	res.Metadata.ManagementMode = resource.ManagementMode(mgmtStr)
	res.Status.Phase = resource.Phase(phaseStr)
	res.Status.DriftStatus = resource.DriftStatus(driftStr)
	res.Spec = json.RawMessage(specRaw)
	res.Status.StatusExtra = json.RawMessage(statusExtraRaw)

	if err := json.Unmarshal(labelsRaw, &res.Metadata.Labels); err != nil {
		return resource.Resource{}, err
	}
	if err := json.Unmarshal(annotationsRaw, &res.Metadata.Annotations); err != nil {
		return resource.Resource{}, err
	}
	if err := json.Unmarshal(conditionsRaw, &res.Status.Conditions); err != nil {
		return resource.Resource{}, err
	}
	return res, nil
}

func marshalMap(m map[string]string) ([]byte, error) {
	if m == nil {
		m = map[string]string{}
	}
	return json.Marshal(m)
}

func marshalConditions(c []resource.Condition) ([]byte, error) {
	if c == nil {
		c = []resource.Condition{}
	}
	return json.Marshal(c)
}

func rawOrEmptyObject(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}
	return raw
}
