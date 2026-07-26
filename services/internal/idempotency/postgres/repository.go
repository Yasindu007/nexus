// Package postgres implements idempotency.Store against PostgreSQL.
package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexus-cloud-platform/nexus/internal/idempotency"
)

const uniqueViolationCode = "23505"

const lookupSQL = `SELECT status_code, response FROM idempotency_keys WHERE key = $1 AND action_type = $2 AND caller_subject_id = $3 AND organization_id = $4 AND target_resource_id = $5`

const insertSQL = `INSERT INTO idempotency_keys (key, action_type, caller_subject_id, organization_id, target_resource_id, status_code, response) VALUES ($1, $2, $3, $4, $5, $6, $7)`

// Repository is a PostgreSQL-backed idempotency.Store.
type Repository struct {
	pool *pgxpool.Pool
}

// New returns a Repository backed by the given connection pool. The caller
// owns the pool's lifecycle.
func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ idempotency.Store = (*Repository)(nil)

func (r *Repository) Lookup(ctx context.Context, key, actionType string, callerSubjectID, organizationID, targetResourceID uuid.UUID) (int, []byte, bool, error) {
	var statusCode int
	var body []byte
	err := r.pool.QueryRow(ctx, lookupSQL, key, actionType, callerSubjectID, organizationID, targetResourceID).Scan(&statusCode, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, false, nil
	}
	if err != nil {
		return 0, nil, false, err
	}
	return statusCode, body, true, nil
}

func (r *Repository) Store(ctx context.Context, key, actionType string, callerSubjectID, organizationID, targetResourceID uuid.UUID, statusCode int, body []byte) error {
	_, err := r.pool.Exec(ctx, insertSQL, key, actionType, callerSubjectID, organizationID, targetResourceID, statusCode, body)
	if err != nil && isUniqueViolation(err) {
		// A concurrent request from the same caller/org already stored this
		// (key, actionType) — the stored response is authoritative either
		// way, so this is not an error the caller needs to see.
		return nil
	}
	return err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode
}
