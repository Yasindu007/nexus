package resource

import (
	"context"

	"github.com/google/uuid"
)

// ListOptions filters and paginates List queries. Cursor-based pagination
// matches API Standards §6's rationale, even though pagination-over-HTTP
// itself is Step 2's concern, not this package's.
type ListOptions struct {
	OrganizationID uuid.UUID
	Kind           Kind
	LabelSelector  map[string]string
	IncludeDeleted bool

	Cursor   string
	PageSize int
}

// ListResult is one page of List results.
type ListResult struct {
	Items      []Resource
	NextCursor string
}

// Repository is the single persistence boundary for the Resource envelope.
// Every method operates on exactly one ResourceID per call — there is
// deliberately no batch-mutation method — so DDD §6's "a transaction never
// spans more than one aggregate instance" rule holds by construction, not by
// convention.
//
// Repository is a trusted internal boundary: no RBAC, audit, or event
// emission happens here — those belong to the Action API (Step 2) once a
// named Platform Action exists.
type Repository interface {
	// Create persists a new Resource. Returns ErrNameConflict if a non-deleted
	// Resource with the same (OrganizationID, Kind, Name) already exists.
	Create(ctx context.Context, in CreateInput) (Resource, error)

	// Get retrieves a Resource by ID, including deleted ones — callers that
	// must exclude deleted Resources should use List, or check
	// Status.Phase themselves.
	Get(ctx context.Context, resourceID uuid.UUID) (Resource, error)

	// Update performs an atomic compare-and-swap against ExpectedVersion,
	// updating only mutable metadata and Spec. Returns ErrNotFound if no such
	// Resource exists, or *ErrVersionConflict if ExpectedVersion is stale.
	Update(ctx context.Context, in UpdateInput) (Resource, error)

	// UpdateStatus performs an atomic compare-and-swap writing only Status.
	// This is a separate method from Update because §2.3 restricts status
	// writes to the reconciliation loop (Resource Manager, Step 5) — the
	// Action API (Step 2) should never need to import a path capable of
	// calling this.
	UpdateStatus(ctx context.Context, resourceID uuid.UUID, expectedVersion int64, status Status) (Resource, error)

	// SetManagementMode performs an atomic compare-and-swap writing only
	// ManagementMode. This is a separate method from Update because §2.1
	// restricts ManagementMode's mutation to the "detach"/"adopt" Platform
	// Actions — it must never be a side effect of an ordinary metadata
	// update, so there is no way to change it through Update at all.
	SetManagementMode(ctx context.Context, resourceID uuid.UUID, expectedVersion int64, mode ManagementMode) (Resource, error)

	// List returns a page of Resources matching the given filters.
	List(ctx context.Context, opts ListOptions) (ListResult, error)

	// Delete soft-deletes a Resource: it sets Status.Phase to PhaseDeleted via
	// the same compare-and-swap path used by UpdateStatus and never issues a
	// hard delete (§8: retained, not hard-deleted).
	Delete(ctx context.Context, resourceID uuid.UUID, expectedVersion int64) (Resource, error)
}
