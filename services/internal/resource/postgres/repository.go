// Package postgres implements resource.Repository against PostgreSQL using
// pgx/v5 directly, with no ORM: every query lives in this package, so "no
// direct store writes bypassing the repository layer" (Core Resource Model
// §8) is a package-boundary fact rather than a convention someone could
// violate elsewhere in the codebase.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

const uniqueViolationCode = "23505"

// querier is the subset of *pgxpool.Pool's and pgx.Tx's methods this package
// actually calls — satisfied by both, so every query method below can run
// identically whether Repository is backed directly by the pool or by an
// in-flight transaction started by RunInTx (tx.go).
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Repository is a PostgreSQL-backed resource.Repository — the only concrete
// implementation in Step 1. The interface exists so a future implementation
// (or a test fake) can be substituted without any caller change.
//
// pool is non-nil only on a Repository returned by New — it's what lets
// RunInTx (tx.go) start a real transaction. A Repository RunInTx hands to
// its callback has pool == nil (there is no nested-transaction support) and
// db set to the in-flight pgx.Tx instead; every query method below reads
// through db, never pool, so both shapes behave identically except for
// whether RunInTx itself is callable.
type Repository struct {
	pool *pgxpool.Pool
	db   querier
}

// New returns a Repository backed by the given connection pool. The caller
// owns the pool's lifecycle, including closing it.
func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, db: pool}
}

var (
	_ resource.Repository = (*Repository)(nil)
	_ resource.TxRunner   = (*Repository)(nil)
)

func (r *Repository) Create(ctx context.Context, in resource.CreateInput) (resource.Resource, error) {
	if err := in.Validate(); err != nil {
		return resource.Resource{}, err
	}

	now := time.Now().UTC()
	id := uuid.New()
	if in.ResourceID != nil {
		id = *in.ResourceID
	}
	parentID := in.ParentResourceID
	if parentID == uuid.Nil {
		parentID = in.OrganizationID
	}

	labels, err := marshalMap(in.Labels)
	if err != nil {
		return resource.Resource{}, fmt.Errorf("marshal labels: %w", err)
	}
	annotations, err := marshalMap(in.Annotations)
	if err != nil {
		return resource.Resource{}, fmt.Errorf("marshal annotations: %w", err)
	}
	conditions, err := marshalConditions(in.InitialStatus.Conditions)
	if err != nil {
		return resource.Resource{}, fmt.Errorf("marshal conditions: %w", err)
	}

	row := r.db.QueryRow(ctx, insertResourceSQL,
		id, string(in.Kind), in.OrganizationID, parentID, in.Name, labels, annotations,
		string(in.ManagementMode), in.OwnerID, in.CreatedBy, in.CreatedBy, now, now,
		rawOrEmptyObject(in.Spec), string(in.InitialStatus.Phase), string(in.InitialStatus.DriftStatus),
		conditions, rawOrEmptyObject(in.InitialStatus.StatusExtra),
	)

	res, err := scanResource(row)
	if err != nil {
		if isPrimaryKeyViolation(err) {
			return resource.Resource{}, resource.ErrResourceIDConflict
		}
		if isUniqueViolation(err) {
			return resource.Resource{}, resource.ErrNameConflict
		}
		return resource.Resource{}, err
	}
	return res, nil
}

// finishCASMutation scans the result row of a compare-and-swap UPDATE and, if
// it affected zero rows, disambiguates ErrNotFound from *ErrVersionConflict.
// Update, UpdateStatus, SetManagementMode, and Delete all share this shape —
// a new Postgres error class only needs handling here, once.
func (r *Repository) finishCASMutation(ctx context.Context, row scanner, resourceID uuid.UUID, expectedVersion int64) (resource.Resource, error) {
	res, err := scanResource(row)
	if err == nil {
		return res, nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return r.disambiguateVersionConflict(ctx, resourceID, expectedVersion)
	}
	if isUniqueViolation(err) {
		return resource.Resource{}, resource.ErrNameConflict
	}
	return resource.Resource{}, err
}

func (r *Repository) Get(ctx context.Context, resourceID uuid.UUID) (resource.Resource, error) {
	row := r.db.QueryRow(ctx, getResourceSQL, resourceID)
	res, err := scanResource(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return resource.Resource{}, resource.ErrNotFound
		}
		return resource.Resource{}, err
	}
	return res, nil
}

func (r *Repository) Update(ctx context.Context, in resource.UpdateInput) (resource.Resource, error) {
	if err := in.Validate(); err != nil {
		return resource.Resource{}, err
	}

	now := time.Now().UTC()

	setClauses := []string{"updated_by = $1", "updated_at = $2", "resource_version = resource_version + 1"}
	args := []any{in.UpdatedBy, now}

	if in.Name != nil {
		args = append(args, *in.Name)
		setClauses = append(setClauses, fmt.Sprintf("name = $%d", len(args)))
	}
	if in.Labels != nil {
		b, err := marshalMap(in.Labels)
		if err != nil {
			return resource.Resource{}, fmt.Errorf("marshal labels: %w", err)
		}
		args = append(args, b)
		setClauses = append(setClauses, fmt.Sprintf("labels = $%d", len(args)))
	}
	if in.Annotations != nil {
		b, err := marshalMap(in.Annotations)
		if err != nil {
			return resource.Resource{}, fmt.Errorf("marshal annotations: %w", err)
		}
		args = append(args, b)
		setClauses = append(setClauses, fmt.Sprintf("annotations = $%d", len(args)))
	}
	if in.OwnerID != nil {
		args = append(args, *in.OwnerID)
		setClauses = append(setClauses, fmt.Sprintf("owner_id = $%d", len(args)))
	}
	if in.Spec != nil {
		args = append(args, []byte(rawOrEmptyObject(in.Spec)))
		setClauses = append(setClauses, fmt.Sprintf("spec = $%d", len(args)))
	}

	args = append(args, in.ResourceID)
	idIdx := len(args)
	args = append(args, in.ExpectedVersion)
	versionIdx := len(args)

	query := fmt.Sprintf(
		"UPDATE resources SET %s WHERE resource_id = $%d AND resource_version = $%d RETURNING %s",
		strings.Join(setClauses, ", "), idIdx, versionIdx, resourceColumns,
	)

	row := r.db.QueryRow(ctx, query, args...)
	return r.finishCASMutation(ctx, row, in.ResourceID, in.ExpectedVersion)
}

func (r *Repository) UpdateStatus(ctx context.Context, resourceID uuid.UUID, expectedVersion int64, status resource.Status) (resource.Resource, error) {
	if err := status.Validate(); err != nil {
		return resource.Resource{}, err
	}

	conditions, err := marshalConditions(status.Conditions)
	if err != nil {
		return resource.Resource{}, fmt.Errorf("marshal conditions: %w", err)
	}

	row := r.db.QueryRow(ctx, updateStatusSQL,
		string(status.Phase), string(status.DriftStatus), conditions, rawOrEmptyObject(status.StatusExtra),
		resourceID, expectedVersion,
	)
	return r.finishCASMutation(ctx, row, resourceID, expectedVersion)
}

func (r *Repository) SetManagementMode(ctx context.Context, resourceID uuid.UUID, expectedVersion int64, mode resource.ManagementMode) (resource.Resource, error) {
	if !mode.Valid() {
		return resource.Resource{}, fmt.Errorf("%w: invalid managementMode %q", resource.ErrInvalidInput, mode)
	}

	row := r.db.QueryRow(ctx, setManagementModeSQL, string(mode), resourceID, expectedVersion)
	return r.finishCASMutation(ctx, row, resourceID, expectedVersion)
}

func (r *Repository) Delete(ctx context.Context, resourceID uuid.UUID, expectedVersion int64) (resource.Resource, error) {
	row := r.db.QueryRow(ctx, deleteResourceSQL, resourceID, expectedVersion, string(resource.PhaseDeleted))
	return r.finishCASMutation(ctx, row, resourceID, expectedVersion)
}

func (r *Repository) List(ctx context.Context, opts resource.ListOptions) (resource.ListResult, error) {
	var where []string
	var args []any

	if opts.OrganizationID != uuid.Nil {
		args = append(args, opts.OrganizationID)
		where = append(where, fmt.Sprintf("organization_id = $%d", len(args)))
	}
	if opts.Kind != "" {
		args = append(args, string(opts.Kind))
		where = append(where, fmt.Sprintf("kind = $%d", len(args)))
	}
	if !opts.IncludeDeleted {
		args = append(args, string(resource.PhaseDeleted))
		where = append(where, fmt.Sprintf("status_phase <> $%d", len(args)))
	}
	if len(opts.LabelSelector) > 0 {
		b, err := marshalMap(opts.LabelSelector)
		if err != nil {
			return resource.ListResult{}, fmt.Errorf("marshal label selector: %w", err)
		}
		args = append(args, b)
		where = append(where, fmt.Sprintf("labels @> $%d::jsonb", len(args)))
	}
	if opts.Cursor != "" {
		cursorID, err := uuid.Parse(opts.Cursor)
		if err != nil {
			return resource.ListResult{}, fmt.Errorf("invalid cursor: %w", err)
		}
		args = append(args, cursorID)
		where = append(where, fmt.Sprintf("resource_id > $%d", len(args)))
	}

	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}
	args = append(args, pageSize+1)
	limitIdx := len(args)

	whereClause := ""
	if len(where) > 0 {
		whereClause = "WHERE " + strings.Join(where, " AND ")
	}
	query := fmt.Sprintf(
		"SELECT %s FROM resources %s ORDER BY resource_id ASC LIMIT $%d",
		resourceColumns, whereClause, limitIdx,
	)

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return resource.ListResult{}, err
	}
	defer rows.Close()

	var items []resource.Resource
	for rows.Next() {
		res, err := scanResource(rows)
		if err != nil {
			return resource.ListResult{}, err
		}
		items = append(items, res)
	}
	if err := rows.Err(); err != nil {
		return resource.ListResult{}, err
	}

	var nextCursor string
	if len(items) > pageSize {
		items = items[:pageSize]
		nextCursor = items[len(items)-1].Metadata.ResourceID.String()
	}
	return resource.ListResult{Items: items, NextCursor: nextCursor}, nil
}

// disambiguateVersionConflict is called after a compare-and-swap UPDATE
// affects zero rows, to tell an apart-not-found Resource from a genuine
// version conflict — API Standards §4 requires callers get a typed,
// informative error, not a silent no-op.
func (r *Repository) disambiguateVersionConflict(ctx context.Context, id uuid.UUID, expected int64) (resource.Resource, error) {
	var actual int64
	err := r.db.QueryRow(ctx, selectVersionSQL, id).Scan(&actual)
	if errors.Is(err, pgx.ErrNoRows) {
		return resource.Resource{}, resource.ErrNotFound
	}
	if err != nil {
		return resource.Resource{}, err
	}
	return resource.Resource{}, &resource.ErrVersionConflict{ResourceID: id, Expected: expected, Actual: actual}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode
}

// isPrimaryKeyViolation reports whether err is a unique-violation on the
// resources table's own resource_id PRIMARY KEY, as opposed to the
// (organization_id, kind, name) index — distinguished so a caller-supplied
// CreateInput.ResourceID collision (self-referential kinds, e.g.
// Organization) is reported as resource.ErrResourceIDConflict, not the
// misleading resource.ErrNameConflict.
func isPrimaryKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode && pgErr.ConstraintName == "resources_pkey"
}
