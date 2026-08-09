// Package vslice contains temporary, direct-to-resource.Repository handlers
// for the Vertical Slice Milestone's domain Platform Actions. None is owned
// by its eventual real service yet (Deployment Engine, Configuration &
// Secrets Service — see ARCHITECTURE_VERSION.md's build order); each
// exists only so the Control Plane can be built and exercised end-to-end
// before those services exist. No handler here performs reconciliation,
// real provisioning, or owning-service-specific validation beyond the
// generic envelope's own rules.
//
// CreateOrganization, CreateProject, and CreateEnvironment have already
// moved to internal/resourcemanager (Step 5, Resource Manager) — the table
// below only covers what's still here. CreateDatabase was briefly moved to
// internal/resourcemanager too during Step 5, then moved back here: a
// /code-review finding caught that RESOURCE_MANAGER.md never actually
// claims Database — §2 lists only Organization/Team/Project/Environment as
// Resource Manager's directly-owned aggregates, §5's action table has no
// CreateDatabase row, and §9 explicitly assigns DatabaseReconciler to
// "Workloads... implemented by the Deployment Engine domain service." So
// CreateDatabase stays here, next to DeployApplication, until that context
// exists.
//
//	action         superseded by
//	DeployApplication        Deployment Engine (Step 8) + Kubernetes Provider (Step 9)
//	CreateDatabase           Deployment Engine (Step 8) — RESOURCE_MANAGER.md
//	                         §9 assigns DatabaseReconciler to the Workloads
//	                         context, implemented there, not Resource Manager
//	CreateConfigurationPack  Configuration & Secrets Service (Step 7)
//	CreateSecret             Configuration & Secrets Service (Step 7) — not
//	                         production-safe for real secret values; flagged
//	                         for the mandatory security-review pass
//	GetApplicationStatus     permanent thin pass-through (data gets richer
//	                         once Resource Manager exists; the handler itself
//	                         doesn't change)
//
// GetResourceGraph is deliberately NOT registered here: no dependency/
// relationship-edge data model exists anywhere in Step 1's envelope, and
// there is no 501-style error code in API_STANDARDS.md to invent for "not
// implemented." Leaving it unregistered means it correctly 404s as
// ACTION_NOT_FOUND per Control Plane Spec §2.1's own rule. Deferred to
// Resource Graph (Step 6).
package vslice

import "encoding/json"

// validatable is any input struct with a resource.CreateInput-style
// Validate() error method.
type validatable interface {
	Validate() error
}

// jsonValidator adapts a validatable input type into an action.InputValidator
// by unmarshaling raw JSON into T and calling T's own Validate(). This
// mirrors resource.CreateInput/UpdateInput's own struct-plus-Validate()
// convention rather than introducing a separate JSON Schema mechanism, which
// isn't needed for the Vertical Slice's ~9 actions.
type jsonValidator[T validatable] struct{}

func (jsonValidator[T]) Validate(raw json.RawMessage) error {
	var in T
	if err := json.Unmarshal(raw, &in); err != nil {
		return err
	}
	return in.Validate()
}
