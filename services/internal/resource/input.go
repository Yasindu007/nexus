package resource

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
)

// CreateInput is the caller-supplied shape for creating a Resource. It
// structurally omits every system-only and platform-generated field from
// Metadata (ResourceID, CreatedAt/UpdatedAt, ResourceVersion) — there is no
// field a caller could set here to violate §2.1's "system-only" rule, because
// the field doesn't exist on this type.
type CreateInput struct {
	Kind Kind

	// ResourceID lets a caller pre-generate the identity a Resource will be
	// created with — nil means "generate one," the default for every kind. A
	// non-nil pointer must not point at uuid.Nil (Validate rejects it): that
	// value is reserved elsewhere as the "no target" sentinel. This exists
	// solely for self-referential kinds where §2.1 requires OrganizationID
	// to equal the Resource's own ResourceID (e.g. Organization) — the
	// caller can't know a Repository-generated ID before Create returns, so
	// it must supply one instead. Every other kind should leave this nil.
	ResourceID     *uuid.UUID
	OrganizationID uuid.UUID
	// ParentResourceID sets Metadata.ParentResourceID (D-024) explicitly —
	// uuid.Nil (the zero value, the default for every existing caller) means
	// "no finer-grained parent than the Organization," and Create defaults
	// it to OrganizationID. Only a caller that actually has a finer parent
	// (e.g. resourcemanager.CreateEnvironment, scoped to its Project) needs
	// to set this.
	ParentResourceID uuid.UUID
	Name             string
	Labels           map[string]string
	Annotations      map[string]string
	ManagementMode   ManagementMode
	OwnerID          uuid.UUID

	// CreatedBy is the acting identity, recorded as both Metadata.CreatedBy and
	// Metadata.UpdatedBy.
	CreatedBy uuid.UUID

	Spec json.RawMessage

	// InitialStatus lets a caller seed status (e.g. DriftStatus: unknown) at
	// creation. Later status writes must go through UpdateStatus, not Create.
	InitialStatus Status
}

// Validate checks in against the envelope's own structural rules (§2.1, §8):
// Kind and Name must be non-empty, OrganizationID/OwnerID/CreatedBy must be
// set (a zero-value uuid.Nil satisfies the DB's NOT NULL constraint without
// being a meaningful accountability reference, so it's rejected here
// instead), ManagementMode — if provided — must be one of D-011's three
// values, and InitialStatus must pass Status.Validate. This is the generic
// envelope's validation only; per-kind spec schema validation belongs to
// Resource Manager (Step 5).
func (in CreateInput) Validate() error {
	if in.Kind == "" {
		return fmt.Errorf("%w: kind is required", ErrInvalidInput)
	}
	if in.ResourceID != nil && *in.ResourceID == uuid.Nil {
		// A non-nil pointer to uuid.Nil is a caller mistake, not "generate
		// one for me" (that's what a nil pointer means) — persisting it
		// verbatim would collide with the platform's "no target" sentinel
		// used elsewhere (e.g. dispatcher.InvokeRequest.TargetResourceID),
		// breaking target/idempotency-key scoping for that resource
		// (code-review finding).
		return fmt.Errorf("%w: resourceId must not be uuid.Nil", ErrInvalidInput)
	}
	if in.OrganizationID == uuid.Nil {
		return fmt.Errorf("%w: organizationId is required", ErrInvalidInput)
	}
	if in.Name == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if in.OwnerID == uuid.Nil {
		return fmt.Errorf("%w: ownerId is required", ErrInvalidInput)
	}
	if in.CreatedBy == uuid.Nil {
		return fmt.Errorf("%w: createdBy is required", ErrInvalidInput)
	}
	if !in.ManagementMode.Valid() {
		return fmt.Errorf("%w: invalid managementMode %q", ErrInvalidInput, in.ManagementMode)
	}
	if err := in.InitialStatus.Validate(); err != nil {
		return err
	}
	return nil
}

// UpdateInput is the caller-supplied shape for updating a Resource's mutable
// metadata and spec. ResourceID identifies which Resource to update; Kind and
// OrganizationID are deliberately absent as mutable fields (§8: immutable
// after creation) — there is no way to write code against this type that
// changes them. ManagementMode is deliberately absent too: §2.1 restricts its
// mutation to the "detach"/"adopt" Platform Actions, never a side effect of
// an ordinary metadata update, so it has its own method
// (Repository.SetManagementMode) instead of a field here. ExpectedVersion is
// the optimistic-concurrency token (API Standards §4); the Repository
// performs an atomic compare-and-swap against it.
//
// Pointer fields, and the Labels/Annotations maps, are left nil to mean
// "don't change this field" — a nil map leaves the stored value untouched,
// while a non-nil (even empty) map replaces it. This distinguishes "not
// provided" from "explicitly cleared."
type UpdateInput struct {
	ResourceID      uuid.UUID
	ExpectedVersion int64

	Name        *string
	Labels      map[string]string
	Annotations map[string]string
	OwnerID     *uuid.UUID

	Spec json.RawMessage

	UpdatedBy uuid.UUID
}

// Validate checks in against the envelope's own structural rule: ResourceID
// must be set.
func (in UpdateInput) Validate() error {
	if in.ResourceID == uuid.Nil {
		return fmt.Errorf("%w: resourceId is required", ErrInvalidInput)
	}
	return nil
}
