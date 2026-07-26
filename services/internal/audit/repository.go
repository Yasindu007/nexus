package audit

import (
	"context"

	"github.com/google/uuid"
)

// Repository is the Audit Log's persistence boundary. It exposes only
// Append/List* — no Update/Delete method exists at all, so immutability is
// enforced at the Go API surface, not just convention. (The Postgres
// migration additionally revokes UPDATE/DELETE at the database level — see
// db/migrations/0002_create_audit_log_table.up.sql.)
type Repository interface {
	Append(ctx context.Context, rec Record) error
	ListByActionID(ctx context.Context, actionID uuid.UUID) ([]Record, error)
	ListByOperationID(ctx context.Context, operationID uuid.UUID) ([]Record, error)
}
