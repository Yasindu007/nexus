package resourcemanager

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// SpecSchema validates a Resource kind's Spec payload structurally — enough
// to catch a malformed diff before it's persisted, not full business-rule
// validation (that belongs to each kind's own named Action, e.g.
// ScaleApplication's domain checks, before it calls Manager.UpdateResource).
type SpecSchema interface {
	// Validate returns a resource.ErrInvalidInput-wrapped error if raw
	// fails this kind's structural rules.
	Validate(ctx context.Context, raw json.RawMessage) error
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

// Validate runs kind's registered SpecSchema against raw, or succeeds
// trivially if kind has none registered.
func (r *SpecRegistry) Validate(ctx context.Context, kind resource.Kind, raw json.RawMessage) error {
	s, ok := r.schemas[kind]
	if !ok {
		return nil
	}
	return s.Validate(ctx, raw)
}

// environmentSpecSchema validates Environment's Spec structurally:
// ProjectID must be a well-formed, non-nil UUID. Whether that Project
// actually exists and belongs to the same Organization is
// CreateEnvironment's own job — a stateless schema has no repo.Get to
// check existence with.
type environmentSpecSchema struct{}

func (environmentSpecSchema) Validate(_ context.Context, raw json.RawMessage) error {
	var spec struct {
		ProjectID uuid.UUID `json:"projectId"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return fmt.Errorf("%w: spec: %v", resource.ErrInvalidInput, err)
	}
	if spec.ProjectID == uuid.Nil {
		return fmt.Errorf("%w: spec.projectId is required", resource.ErrInvalidInput)
	}
	return nil
}

// databaseSpecSchema validates Database's Spec structurally: Engine must be
// non-empty.
type databaseSpecSchema struct{}

func (databaseSpecSchema) Validate(_ context.Context, raw json.RawMessage) error {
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
// Manager currently has a structural schema for (Environment, Database).
// Organization and Project are deliberately unregistered — see SpecRegistry's
// own doc comment.
func NewDefaultSpecRegistry() *SpecRegistry {
	r := NewSpecRegistry()
	r.Register(EnvironmentKind, environmentSpecSchema{})
	r.Register(DatabaseKind, databaseSpecSchema{})
	return r
}
