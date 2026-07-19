package postgres

import (
	"encoding/json"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/audit"
)

const auditColumns = `audit_id, action_id, action_type, action_version, caller_user_id,
	caller_ai_agent_id, organization_id, target_resource_ids, decision, matched_rule,
	operation_id, error_code, "timestamp"`

const insertAuditSQL = `
INSERT INTO audit_log (
	audit_id, action_id, action_type, action_version, caller_user_id,
	caller_ai_agent_id, organization_id, target_resource_ids, decision, matched_rule,
	operation_id, error_code, "timestamp"
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`

const selectByActionIDSQL = `SELECT ` + auditColumns + ` FROM audit_log WHERE action_id = $1 ORDER BY "timestamp" ASC`

const selectByOperationIDSQL = `SELECT ` + auditColumns + ` FROM audit_log WHERE operation_id = $1 ORDER BY "timestamp" ASC`

// scanner is satisfied by both pgx.Row and pgx.Rows, matching
// internal/resource/postgres's own convention.
type scanner interface {
	Scan(dest ...any) error
}

func scanRecord(row scanner) (audit.Record, error) {
	var rec audit.Record
	var decisionStr string
	var targetIDsRaw []byte

	err := row.Scan(
		&rec.AuditID, &rec.ActionID, &rec.ActionType, &rec.ActionVersion,
		&rec.CallerUserID, &rec.CallerAIAgentID, &rec.OrganizationID, &targetIDsRaw,
		&decisionStr, &rec.MatchedRule, &rec.OperationID, &rec.ErrorCode, &rec.Timestamp,
	)
	if err != nil {
		return audit.Record{}, err
	}

	rec.Decision = audit.Decision(decisionStr)
	if err := json.Unmarshal(targetIDsRaw, &rec.TargetResourceIDs); err != nil {
		return audit.Record{}, err
	}
	return rec, nil
}

func marshalTargetResourceIDs(rec audit.Record) ([]byte, error) {
	ids := rec.TargetResourceIDs
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return json.Marshal(ids)
}
