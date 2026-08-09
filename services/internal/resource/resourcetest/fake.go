// Package resourcetest provides an in-memory fake resource.Repository for
// fast unit tests of Step 2's subsystems (policy, operation, dispatcher,
// vslice) that depend on resource.Repository but shouldn't need a real
// Postgres instance to exercise their own logic. It is additive to Step 1 —
// nothing in internal/resource or internal/resource/postgres is modified.
//
// The fake reproduces the same observable semantics as the Postgres
// implementation (name-conflict/version-conflict/not-found errors, soft
// delete, cursor pagination) so tests written against it exercise real
// contract behavior, not a simplified stand-in.
package resourcetest

import (
	"context"
	"maps"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// Repository is an in-memory, map-backed resource.Repository. Safe for
// concurrent use.
type Repository struct {
	mu    sync.Mutex
	items map[uuid.UUID]resource.Resource
}

// New returns an empty in-memory Repository.
func New() *Repository {
	return &Repository{items: make(map[uuid.UUID]resource.Resource)}
}

var (
	_ resource.Repository = (*Repository)(nil)
	_ resource.TxRunner   = (*Repository)(nil)
)

func cloneResource(r resource.Resource) resource.Resource {
	out := r
	out.Metadata.Labels = cloneMap(r.Metadata.Labels)
	out.Metadata.Annotations = cloneMap(r.Metadata.Annotations)
	if r.Spec != nil {
		out.Spec = append([]byte(nil), r.Spec...)
	}
	if r.Status.StatusExtra != nil {
		out.Status.StatusExtra = append([]byte(nil), r.Status.StatusExtra...)
	}
	if r.Status.Conditions != nil {
		out.Status.Conditions = append([]resource.Condition(nil), r.Status.Conditions...)
	}
	return out
}

func cloneMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	maps.Copy(out, m)
	return out
}

// nameConflict mirrors the real Postgres repository's unique index exactly:
// (organizationId, kind, name, parentResourceId) among non-deleted rows
// (D-024) — not just (organizationId, kind, name), so two same-named
// Resources with different parents (e.g. two Environments named "dev" in
// different Projects) are correctly not a conflict here either.
func (r *Repository) nameConflict(organizationID uuid.UUID, kind resource.Kind, name string, parentResourceID, excludeID uuid.UUID) bool {
	for id, existing := range r.items {
		if id == excludeID {
			continue
		}
		if existing.Status.Phase == resource.PhaseDeleted {
			continue
		}
		if existing.Metadata.OrganizationID == organizationID && existing.Metadata.Kind == kind &&
			existing.Metadata.Name == name && existing.Metadata.ParentResourceID == parentResourceID {
			return true
		}
	}
	return false
}

func (r *Repository) Create(ctx context.Context, in resource.CreateInput) (resource.Resource, error) {
	if err := in.Validate(); err != nil {
		return resource.Resource{}, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	parentID := in.ParentResourceID
	if parentID == uuid.Nil {
		parentID = in.OrganizationID
	}

	if r.nameConflict(in.OrganizationID, in.Kind, in.Name, parentID, uuid.Nil) {
		return resource.Resource{}, resource.ErrNameConflict
	}

	now := time.Now().UTC()
	id := uuid.New()
	if in.ResourceID != nil {
		id = *in.ResourceID
		// Mirror the real Postgres repository's resource_id PRIMARY KEY
		// constraint: a caller-supplied ID that already exists must error,
		// not silently overwrite the prior resource, so tests built against
		// this fake see the same behavior a real collision would produce.
		if _, exists := r.items[id]; exists {
			return resource.Resource{}, resource.ErrResourceIDConflict
		}
	}
	res := resource.Resource{
		Metadata: resource.Metadata{
			ResourceID:       id,
			Kind:             in.Kind,
			OrganizationID:   in.OrganizationID,
			ParentResourceID: parentID,
			Name:             in.Name,
			Labels:           cloneMap(in.Labels),
			Annotations:      cloneMap(in.Annotations),
			ManagementMode:   in.ManagementMode,
			OwnerID:          in.OwnerID,
			CreatedBy:        in.CreatedBy,
			UpdatedBy:        in.CreatedBy,
			CreatedAt:        now,
			UpdatedAt:        now,
			ResourceVersion:  1,
		},
		Spec:   in.Spec,
		Status: in.InitialStatus,
	}
	r.items[res.Metadata.ResourceID] = cloneResource(res)
	return cloneResource(res), nil
}

func (r *Repository) Get(ctx context.Context, resourceID uuid.UUID) (resource.Resource, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	res, ok := r.items[resourceID]
	if !ok {
		return resource.Resource{}, resource.ErrNotFound
	}
	return cloneResource(res), nil
}

func (r *Repository) disambiguateVersionConflict(resourceID uuid.UUID, expectedVersion int64) (resource.Resource, error) {
	existing, ok := r.items[resourceID]
	if !ok {
		return resource.Resource{}, resource.ErrNotFound
	}
	return resource.Resource{}, &resource.ErrVersionConflict{
		ResourceID: resourceID,
		Expected:   expectedVersion,
		Actual:     existing.Metadata.ResourceVersion,
	}
}

func (r *Repository) Update(ctx context.Context, in resource.UpdateInput) (resource.Resource, error) {
	if err := in.Validate(); err != nil {
		return resource.Resource{}, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	existing, ok := r.items[in.ResourceID]
	if !ok || existing.Metadata.ResourceVersion != in.ExpectedVersion {
		return r.disambiguateVersionConflict(in.ResourceID, in.ExpectedVersion)
	}

	if in.Name != nil && r.nameConflict(existing.Metadata.OrganizationID, existing.Metadata.Kind, *in.Name, existing.Metadata.ParentResourceID, in.ResourceID) {
		return resource.Resource{}, resource.ErrNameConflict
	}

	updated := cloneResource(existing)
	if in.Name != nil {
		updated.Metadata.Name = *in.Name
	}
	if in.Labels != nil {
		updated.Metadata.Labels = cloneMap(in.Labels)
	}
	if in.Annotations != nil {
		updated.Metadata.Annotations = cloneMap(in.Annotations)
	}
	if in.OwnerID != nil {
		updated.Metadata.OwnerID = *in.OwnerID
	}
	if in.Spec != nil {
		updated.Spec = in.Spec
	}
	updated.Metadata.UpdatedBy = in.UpdatedBy
	updated.Metadata.UpdatedAt = time.Now().UTC()
	updated.Metadata.ResourceVersion++

	r.items[in.ResourceID] = cloneResource(updated)
	return cloneResource(updated), nil
}

func (r *Repository) UpdateStatus(ctx context.Context, resourceID uuid.UUID, expectedVersion int64, status resource.Status) (resource.Resource, error) {
	if err := status.Validate(); err != nil {
		return resource.Resource{}, err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	existing, ok := r.items[resourceID]
	if !ok || existing.Metadata.ResourceVersion != expectedVersion {
		return r.disambiguateVersionConflict(resourceID, expectedVersion)
	}

	updated := cloneResource(existing)
	updated.Status = status
	updated.Metadata.UpdatedAt = time.Now().UTC()
	updated.Metadata.ResourceVersion++

	r.items[resourceID] = cloneResource(updated)
	return cloneResource(updated), nil
}

func (r *Repository) SetManagementMode(ctx context.Context, resourceID uuid.UUID, expectedVersion int64, mode resource.ManagementMode) (resource.Resource, error) {
	if !mode.Valid() {
		return resource.Resource{}, resource.ErrInvalidInput
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	existing, ok := r.items[resourceID]
	if !ok || existing.Metadata.ResourceVersion != expectedVersion {
		return r.disambiguateVersionConflict(resourceID, expectedVersion)
	}

	updated := cloneResource(existing)
	updated.Metadata.ManagementMode = mode
	updated.Metadata.UpdatedAt = time.Now().UTC()
	updated.Metadata.ResourceVersion++

	r.items[resourceID] = cloneResource(updated)
	return cloneResource(updated), nil
}

func (r *Repository) Delete(ctx context.Context, resourceID uuid.UUID, expectedVersion int64) (resource.Resource, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	existing, ok := r.items[resourceID]
	if !ok || existing.Metadata.ResourceVersion != expectedVersion {
		return r.disambiguateVersionConflict(resourceID, expectedVersion)
	}

	updated := cloneResource(existing)
	updated.Status.Phase = resource.PhaseDeleted
	updated.Metadata.UpdatedAt = time.Now().UTC()
	updated.Metadata.ResourceVersion++

	r.items[resourceID] = cloneResource(updated)
	return cloneResource(updated), nil
}

// RunInTx implements resource.TxRunner for tests: no real transaction
// exists, so atomicity is simulated by snapshotting the map before fn runs
// and restoring it if fn returns an error — enough for
// resourcemanager.Manager's unit tests to assert "a failed step means
// nothing was written," without a real Postgres instance. The lock is
// released while fn runs (fn typically calls back into this same
// Repository's other methods, which would deadlock against a
// non-reentrant sync.Mutex otherwise) — this makes the simulation
// best-effort under concurrent access, not a real isolation guarantee;
// fine for the single-goroutine-per-test usage this fake is built for.
func (r *Repository) RunInTx(ctx context.Context, fn func(ctx context.Context, txRepo resource.Repository, exec resource.Executor) error) error {
	r.mu.Lock()
	snapshot := make(map[uuid.UUID]resource.Resource, len(r.items))
	for id, res := range r.items {
		snapshot[id] = cloneResource(res)
	}
	r.mu.Unlock()

	if err := fn(ctx, r, noopExecutor{}); err != nil {
		r.mu.Lock()
		r.items = snapshot
		r.mu.Unlock()
		return err
	}
	return nil
}

// noopExecutor discards every write — resourcetest's RunInTx has no real
// outbox table to enlist a write into; outboxtest.Writer (internal/outbox)
// is the fake that actually records enqueued events for assertions.
type noopExecutor struct{}

func (noopExecutor) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	return 0, nil
}

func (r *Repository) List(ctx context.Context, opts resource.ListOptions) (resource.ListResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var matched []resource.Resource
	for _, res := range r.items {
		if opts.OrganizationID != uuid.Nil && res.Metadata.OrganizationID != opts.OrganizationID {
			continue
		}
		if opts.Kind != "" && res.Metadata.Kind != opts.Kind {
			continue
		}
		if !opts.IncludeDeleted && res.Status.Phase == resource.PhaseDeleted {
			continue
		}
		if len(opts.LabelSelector) > 0 {
			match := true
			for k, v := range opts.LabelSelector {
				if res.Metadata.Labels[k] != v {
					match = false
					break
				}
			}
			if !match {
				continue
			}
		}
		matched = append(matched, cloneResource(res))
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Metadata.ResourceID.String() < matched[j].Metadata.ResourceID.String()
	})

	if opts.Cursor != "" {
		idx := 0
		for i, res := range matched {
			if res.Metadata.ResourceID.String() > opts.Cursor {
				idx = i
				break
			}
			idx = i + 1
		}
		matched = matched[idx:]
	}

	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = 50
	}

	var nextCursor string
	if len(matched) > pageSize {
		matched = matched[:pageSize]
		nextCursor = matched[len(matched)-1].Metadata.ResourceID.String()
	}

	return resource.ListResult{Items: matched, NextCursor: nextCursor}, nil
}
