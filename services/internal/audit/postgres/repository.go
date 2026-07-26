// Package postgres implements audit.Repository against PostgreSQL using
// pgx/v5 directly, mirroring internal/resource/postgres's conventions
// (hand-written SQL, no ORM, scanner interface shared by pgx.Row/pgx.Rows).
package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexus-cloud-platform/nexus/internal/audit"
)

// Repository is a PostgreSQL-backed audit.Repository.
type Repository struct {
	pool *pgxpool.Pool
}

// New returns a Repository backed by the given connection pool. The caller
// owns the pool's lifecycle.
func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ audit.Repository = (*Repository)(nil)

func (r *Repository) Append(ctx context.Context, rec audit.Record) error {
	targetIDs, err := marshalTargetResourceIDs(rec)
	if err != nil {
		return err
	}

	_, err = r.pool.Exec(ctx, insertAuditSQL,
		rec.AuditID, rec.ActionID, rec.ActionType, rec.ActionVersion,
		rec.CallerUserID, rec.CallerAIAgentID, rec.OrganizationID, targetIDs,
		string(rec.Decision), rec.MatchedRule, rec.OperationID, rec.ErrorCode, rec.Timestamp,
	)
	return err
}

func (r *Repository) ListByActionID(ctx context.Context, actionID uuid.UUID) ([]audit.Record, error) {
	return r.query(ctx, selectByActionIDSQL, actionID)
}

func (r *Repository) ListByOperationID(ctx context.Context, operationID uuid.UUID) ([]audit.Record, error) {
	return r.query(ctx, selectByOperationIDSQL, operationID)
}

func (r *Repository) query(ctx context.Context, sql string, arg uuid.UUID) ([]audit.Record, error) {
	rows, err := r.pool.Query(ctx, sql, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []audit.Record
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}
