package resource

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Metadata is the identity, tenancy, ownership, and audit-trail portion of the
// base Resource envelope (Core Resource Model §2.1). Every field here is
// present for every kind — the envelope is additive-only per kind, never
// subtractive (§1).
type Metadata struct {
	// ResourceID is platform-generated and immutable — never derived from Name.
	ResourceID uuid.UUID
	// Kind is fixed at creation.
	Kind Kind
	// OrganizationID scopes the Resource to a tenant (D-003, D-016). For an
	// Organization Resource itself, OrganizationID equals ResourceID (§2.1).
	OrganizationID uuid.UUID
	// ParentResourceID is the Resource's immediate containing parent (D-024)
	// — e.g. an Environment's ParentResourceID is its Project's ResourceID.
	// Defaults to OrganizationID for Resources with no finer-grained parent
	// (CreateInput.ParentResourceID's zero value means exactly this — see
	// its own doc comment). Narrower than Resource Graph traversal (D-018):
	// a single containment reference for envelope-level concerns (Name
	// uniqueness below, RBAC's scope-walk), not a general relationship
	// model.
	ParentResourceID uuid.UUID

	// Name is unique within the Resource's immediate parent scope only — never
	// an identifier (§2.1, §8).
	Name string
	// Labels are user-searchable key/value pairs.
	Labels map[string]string
	// Annotations are system metadata, not searched.
	Annotations map[string]string

	// ManagementMode governs how much platform lifecycle automation applies
	// (D-011). Mutation is restricted to the "detach"/"adopt" Platform Actions
	// — never a side effect of an ordinary update — enforced by
	// Repository.SetManagementMode being the only write path for this field.
	ManagementMode ManagementMode
	// OwnerID is an accountability reference (User or Team), distinct from
	// tenancy.
	OwnerID uuid.UUID

	// CreatedBy/UpdatedBy/CreatedAt/UpdatedAt/ResourceVersion are system-only:
	// never supplied directly by a caller. CreatedBy/CreatedAt are set once at
	// Create. UpdatedBy/UpdatedAt are set by Repository.Update, the one write
	// path with a human/AI actor (D-019) — UpdateStatus, SetManagementMode,
	// and Delete are system- or policy-driven paths with no actor argument,
	// so they advance UpdatedAt but deliberately leave UpdatedBy unchanged.
	CreatedBy uuid.UUID
	UpdatedBy uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
	// ResourceVersion is the optimistic-concurrency token, incremented on every
	// mutation (§2.1; API Standards §4).
	ResourceVersion int64
}

// Status is the system-written portion of the envelope (§2.3) — never set
// directly by a user or AI Action, only by the reconciliation loop (Resource
// Manager, Step 5) via Repository.UpdateStatus.
type Status struct {
	// Phase is the coarse lifecycle phase. Most kinds use the default
	// vocabulary (PhaseActive, ...); a kind may define its own instead
	// (Operation, §3.1) — stored the same way, interpreted by the kind's own
	// owner, not this package.
	Phase Phase
	// DriftStatus applies uniformly to every kind (§2.3, D-001).
	DriftStatus DriftStatus
	// Conditions is the generic condition array (§5.1).
	Conditions []Condition
	// StatusExtra holds kind-specific status data (e.g. Operation's
	// progressPercent/result) that this package stores opaquely and never
	// interprets, per §1's additive-only rule.
	StatusExtra json.RawMessage
}

// Validate checks Status against the envelope's own structural rules (§2.3):
// Phase must be set to some value — a kind may define its own vocabulary
// (§3.1), so no specific value is required, only presence — and DriftStatus
// and every Condition's Status must be one of their respective closed sets.
// Callers that persist Status (Create's InitialStatus, UpdateStatus) must
// call this before writing, since nothing downstream re-validates it.
func (s Status) Validate() error {
	if s.Phase == "" {
		return fmt.Errorf("%w: phase is required", ErrInvalidInput)
	}
	if !s.DriftStatus.Valid() {
		return fmt.Errorf("%w: invalid driftStatus %q", ErrInvalidInput, s.DriftStatus)
	}
	for _, c := range s.Conditions {
		if !c.Status.Valid() {
			return fmt.Errorf("%w: invalid condition status %q", ErrInvalidInput, c.Status)
		}
	}
	return nil
}

// Resource is the full base envelope: metadata, kind-specific desired state,
// and system-observed status (Core Resource Model §2). Spec is deliberately
// json.RawMessage, not a generic type parameter — the Repository must persist
// any kind through one implementation without a compile-time type per kind;
// typed access for callers that already know their kind is DecodeSpec, not a
// change to this type.
type Resource struct {
	Metadata Metadata
	Spec     json.RawMessage
	Status   Status
}

// DecodeSpec unmarshals a Resource's Spec into a caller-supplied type. It's a
// convenience for call sites that already know which kind (and therefore
// which Go type) they're working with — full per-kind schema validation
// belongs to Resource Manager (Step 5), not this package.
func DecodeSpec[T any](r Resource) (T, error) {
	var v T
	if len(r.Spec) == 0 {
		return v, nil
	}
	err := json.Unmarshal(r.Spec, &v)
	return v, err
}
