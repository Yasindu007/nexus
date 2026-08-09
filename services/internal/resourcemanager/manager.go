// Package resourcemanager implements Resource Manager (Step 5,
// docs/02_services/RESOURCE_MANAGER.md): the real, permanent owner of
// Organization/Project/Environment/Database, the generic UpdateResource/
// ArchiveResource/DetachResource/AdoptResource primitives, per-kind spec
// validation, and the reconciliation loop's kind registry. Layers
// kind-aware behavior on top of internal/resource's kind-agnostic envelope
// and persistence boundary — this package is the one place in the codebase
// that's allowed to know what an Organization/Project/Environment/Database
// actually is.
//
// Open question: UpdateResource and ArchiveResource are, per
// RESOURCE_MANAGER.md §5, "not meant to be called directly by end users —
// they're the primitives a context's own named Action (ScaleApplication,
// say) invokes internally after its own domain validation." As of Step 5
// there is no such internal caller yet (Deployment Engine, Step 8+, is
// expected to be the first), and no second, gated "internal-only action"
// invocation path exists in action.Catalog/dispatcher.Dispatcher — building
// one now would be speculative machinery for a caller that doesn't exist
// (CLAUDE.md). Both are registered as ordinary Platform Actions today, so
// nothing currently stops an external caller from invoking either directly
// through the generic HTTP route, contrary to their documented intent —
// enforced only by documentation and RBAC convention, not the runtime.
// Revisit via decision-log-entry once a real internal caller exists and the
// right shape for gating direct invocation is actually known.
package resourcemanager

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/outbox"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// TxRepository is a resource.Repository that also supports resource.TxRunner
// — what Manager needs to satisfy RESOURCE_MANAGER.md §8's atomicity
// requirement (a Resource write and its lifecycle event must commit
// together). Both resource/postgres.Repository and
// resource/resourcetest.Repository already satisfy this.
type TxRepository interface {
	resource.Repository
	resource.TxRunner
}

// Manager wraps a TxRepository with outbox-backed lifecycle-event emission,
// making RESOURCE_MANAGER.md §8's atomicity requirement ("writing the
// Resource row and publishing its lifecycle event must be atomic") real for
// every mutation routed through it — Runtime Invariant 4 ("every mutation
// emits at least one event") becomes actually true here, not aspirational.
//
// Scope boundary: this guarantee only covers Manager's own callers
// (resourcemanager's own Action handlers). vslice's remaining handlers
// (DeployApplication, CreateConfigurationPack, CreateSecret) still emit
// nothing — a known, separately-tracked gap (IMPLEMENTATION_NOTES.md), not
// something Manager owes on their behalf.
type Manager struct {
	repo   TxRepository
	outbox outbox.Writer
}

// NewManager returns a Manager backed by repo and outboxWriter.
func NewManager(repo TxRepository, outboxWriter outbox.Writer) *Manager {
	return &Manager{repo: repo, outbox: outboxWriter}
}

// CreateResource creates a Resource and atomically enqueues eventType
// (D-008's past-tense convention, e.g. "ProjectCreated") alongside it.
func (m *Manager) CreateResource(ctx context.Context, in resource.CreateInput, eventType string) (resource.Resource, error) {
	var created resource.Resource
	err := m.repo.RunInTx(ctx, func(ctx context.Context, txRepo resource.Repository, exec resource.Executor) error {
		var err error
		created, err = txRepo.Create(ctx, in)
		if err != nil {
			return err
		}
		return m.enqueue(ctx, exec, eventType, created)
	})
	if err != nil {
		return resource.Resource{}, err
	}
	return created, nil
}

// UpdateResource updates a Resource's mutable metadata/spec and atomically
// enqueues eventType alongside it. This is the generic primitive
// RESOURCE_MANAGER.md §5 describes as "not meant to be called directly by
// end users" — a context's own named Action (ScaleApplication, say) is
// expected to call this internally after its own domain validation, not
// register it as a caller-facing Action itself.
func (m *Manager) UpdateResource(ctx context.Context, in resource.UpdateInput, eventType string) (resource.Resource, error) {
	var updated resource.Resource
	err := m.repo.RunInTx(ctx, func(ctx context.Context, txRepo resource.Repository, exec resource.Executor) error {
		var err error
		updated, err = txRepo.Update(ctx, in)
		if err != nil {
			return err
		}
		return m.enqueue(ctx, exec, eventType, updated)
	})
	if err != nil {
		return resource.Resource{}, err
	}
	return updated, nil
}

// ArchiveResource transitions a Resource's Status.Phase to PhaseArchived —
// distinct from Repository.Delete's soft-delete-to-PhaseDeleted — preserving
// its current DriftStatus/Conditions/StatusExtra, and atomically enqueues
// eventType alongside it.
func (m *Manager) ArchiveResource(ctx context.Context, resourceID uuid.UUID, expectedVersion int64, eventType string) (resource.Resource, error) {
	var archived resource.Resource
	err := m.repo.RunInTx(ctx, func(ctx context.Context, txRepo resource.Repository, exec resource.Executor) error {
		current, err := txRepo.Get(ctx, resourceID)
		if err != nil {
			return err
		}
		newStatus := current.Status
		newStatus.Phase = resource.PhaseArchived

		archived, err = txRepo.UpdateStatus(ctx, resourceID, expectedVersion, newStatus)
		if err != nil {
			return err
		}
		return m.enqueue(ctx, exec, eventType, archived)
	})
	if err != nil {
		return resource.Resource{}, err
	}
	return archived, nil
}

// SetManagementMode changes a Resource's ManagementMode (D-011) and
// atomically enqueues eventType alongside it. The DetachResource/
// AdoptResource Actions are the only intended callers — §2.1 restricts this
// field's mutation to those two Actions, never a side effect of an ordinary
// UpdateResource call.
func (m *Manager) SetManagementMode(ctx context.Context, resourceID uuid.UUID, expectedVersion int64, mode resource.ManagementMode, eventType string) (resource.Resource, error) {
	var updated resource.Resource
	err := m.repo.RunInTx(ctx, func(ctx context.Context, txRepo resource.Repository, exec resource.Executor) error {
		var err error
		updated, err = txRepo.SetManagementMode(ctx, resourceID, expectedVersion, mode)
		if err != nil {
			return err
		}
		return m.enqueue(ctx, exec, eventType, updated)
	})
	if err != nil {
		return resource.Resource{}, err
	}
	return updated, nil
}

// lifecycleEventPayload is the automatic lifecycle event body (Core
// Resource Model §5.2): enough for a subscriber (Resource Graph, Step 6, is
// the first real one) to know which Resource changed and where it sits in
// the tenancy/containment hierarchy, without re-fetching it. Kind-specific
// Platform Actions that want to publish richer payloads do so with their
// own event types, independent of this floor every kind gets for free.
type lifecycleEventPayload struct {
	ResourceID       uuid.UUID     `json:"resourceId"`
	Kind             resource.Kind `json:"kind"`
	OrganizationID   uuid.UUID     `json:"organizationId"`
	ParentResourceID uuid.UUID     `json:"parentResourceId"`
	Name             string        `json:"name"`
}

func (m *Manager) enqueue(ctx context.Context, exec resource.Executor, eventType string, res resource.Resource) error {
	payload, err := json.Marshal(lifecycleEventPayload{
		ResourceID:       res.Metadata.ResourceID,
		Kind:             res.Metadata.Kind,
		OrganizationID:   res.Metadata.OrganizationID,
		ParentResourceID: res.Metadata.ParentResourceID,
		Name:             res.Metadata.Name,
	})
	if err != nil {
		return fmt.Errorf("marshal lifecycle event payload: %w", err)
	}
	return m.outbox.Enqueue(ctx, exec, outbox.Event{
		Type:        eventType,
		AggregateID: res.Metadata.ResourceID,
		Payload:     payload,
		OccurredAt:  time.Now().UTC(),
	})
}
