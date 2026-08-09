package resourcemanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// SpecSchema validates a Resource kind's Spec payload structurally — enough
// to catch a malformed diff before it's persisted, not full business-rule
// validation (that belongs to each kind's own named Action, e.g.
// ScaleApplication's domain checks, before it calls Manager.UpdateResource).
// current is the Resource being validated as it exists today (before the
// diff is applied) — schemas that need to check a reference against the
// Resource's own immutable fields (e.g. its OrganizationID) use this rather
// than re-deriving it, since UpdateResource is the only caller and it
// already has the current Resource in hand.
type SpecSchema interface {
	// Validate returns a resource.ErrInvalidInput-wrapped error if raw
	// fails this kind's structural rules.
	Validate(ctx context.Context, current resource.Resource, raw json.RawMessage) error
}

// SpecRegistry maps a Kind to its SpecSchema. The generic UpdateResource
// primitive uses this to validate an arbitrary kind's Spec diff without
// knowing every kind's Go type at compile time — the plumbing gap
// resource.Resource's DecodeSpec doc comment and resource.CreateInput's
// Validate doc comment both name as Resource Manager's job.
//
// A kind with no registered SpecSchema is not an error: Validate is a
// no-op for it (Organization and Project have no Spec fields worth
// validating structurally today; a kind simply not yet given a schema
// falls back to "accept whatever the caller sent," the same behavior
// every kind had before this registry existed).
type SpecRegistry struct {
	schemas map[resource.Kind]SpecSchema
}

// NewSpecRegistry returns an empty SpecRegistry.
func NewSpecRegistry() *SpecRegistry {
	return &SpecRegistry{schemas: make(map[resource.Kind]SpecSchema)}
}

// Register associates kind with s. A second Register call for the same
// kind replaces the first — RegisterAll's own call site is the only
// intended caller, run once at startup, so silently replacing (rather than
// erroring like action.Catalog.Register) is deliberate: there's no
// multi-registrant race to guard against here.
func (r *SpecRegistry) Register(kind resource.Kind, s SpecSchema) {
	r.schemas[kind] = s
}

// Validate runs current.Metadata.Kind's registered SpecSchema against raw,
// or succeeds trivially if that kind has none registered.
func (r *SpecRegistry) Validate(ctx context.Context, current resource.Resource, raw json.RawMessage) error {
	s, ok := r.schemas[current.Metadata.Kind]
	if !ok {
		return nil
	}
	return s.Validate(ctx, current, raw)
}

// environmentSpecSchema validates Environment's Spec: ProjectID must be a
// well-formed, non-nil UUID referring to an existing Project in the same
// Organization as the Environment being validated (current.Metadata.
// OrganizationID) — the same cross-org check CreateEnvironment performs at
// creation time, re-run here so UpdateResource can't be used to silently
// repoint an existing Environment's projectId at a different Organization's
// Project (security-review finding: SpecSchema previously only checked
// ProjectID was a non-nil UUID, leaving this exact bypass open).
type environmentSpecSchema struct {
	repo resource.Repository
}

func (s environmentSpecSchema) Validate(ctx context.Context, current resource.Resource, raw json.RawMessage) error {
	var spec struct {
		ProjectID uuid.UUID `json:"projectId"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("%w: spec: %v", resource.ErrInvalidInput, err)
	}
	if spec.ProjectID == uuid.Nil {
		return fmt.Errorf("%w: spec.projectId is required", resource.ErrInvalidInput)
	}

	project, err := s.repo.Get(ctx, spec.ProjectID)
	if err != nil {
		if errors.Is(err, resource.ErrNotFound) {
			return fmt.Errorf("%w: spec.projectId does not exist", resource.ErrInvalidInput)
		}
		return err
	}
	if project.Metadata.Kind != ProjectKind {
		return fmt.Errorf("%w: spec.projectId does not refer to a Project", resource.ErrInvalidInput)
	}
	if project.Metadata.OrganizationID != current.Metadata.OrganizationID {
		return fmt.Errorf("%w: spec.projectId does not belong to this organization", resource.ErrInvalidInput)
	}
	return nil
}

// databaseSpecSchema validates Database's Spec structurally: Engine must be
// non-empty.
type databaseSpecSchema struct{}

func (databaseSpecSchema) Validate(_ context.Context, _ resource.Resource, raw json.RawMessage) error {
	var spec struct {
		Engine string `json:"engine"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("%w: spec: %v", resource.ErrInvalidInput, err)
	}
	if spec.Engine == "" {
		return fmt.Errorf("%w: spec.engine is required", resource.ErrInvalidInput)
	}
	return nil
}

// NewDefaultSpecRegistry returns a SpecRegistry with every kind Resource
// Manager currently has a schema for (Environment, Database). Database is
// registered by its literal Kind string, not a resourcemanager.Kind
// constant — Database isn't a kind this package owns (see kind.go's own
// doc comment), but the generic UpdateResource primitive still applies to
// it (RESOURCE_MANAGER.md §8: Resource Manager is the physical envelope
// implementer for every kind regardless of logical ownership), so its Spec
// still gets structural validation on that path. Organization and Project
// are deliberately unregistered — see SpecRegistry's own doc comment. repo
// is used by environmentSpecSchema's existence/same-org check.
func NewDefaultSpecRegistry(repo resource.Repository) *SpecRegistry {
	r := NewSpecRegistry()
	r.Register(EnvironmentKind, environmentSpecSchema{repo: repo})
	r.Register(resource.Kind("Database"), databaseSpecSchema{})
	return r
}
