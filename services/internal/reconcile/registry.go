package reconcile

import "github.com/nexus-cloud-platform/nexus/internal/resource"

// Registry maps a Kind to its Reconciler. A kind with no registered
// Reconciler is simply never reconciled by Loop — not an error, since most
// kinds (Organization, Project, Environment, Secret, ...) have no live
// infrastructure to reconcile against at all.
type Registry struct {
	reconcilers map[resource.Kind]Reconciler
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{reconcilers: make(map[resource.Kind]Reconciler)}
}

// Register associates kind with rec. A second Register call for the same
// kind replaces the first — mirrors resourcemanager.SpecRegistry.Register's
// own reasoning: RegisterAll's call site is the only intended caller, run
// once at startup.
func (r *Registry) Register(kind resource.Kind, rec Reconciler) {
	r.reconcilers[kind] = rec
}

// Get looks up the Reconciler registered for kind.
func (r *Registry) Get(kind resource.Kind) (Reconciler, bool) {
	rec, ok := r.reconcilers[kind]
	return rec, ok
}

// Kinds returns every kind with a registered Reconciler, order unspecified.
func (r *Registry) Kinds() []resource.Kind {
	kinds := make([]resource.Kind, 0, len(r.reconcilers))
	for kind := range r.reconcilers {
		kinds = append(kinds, kind)
	}
	return kinds
}
