package action

import (
	"errors"
	"fmt"
	"sort"
	"sync"
)

// ErrAlreadyRegistered indicates a second Definition tried to register the
// same ActionType.
var ErrAlreadyRegistered = errors.New("action: already registered")

// ErrUnknownAction indicates no Definition is registered for an actionType.
// Control Plane Spec §2.1: "The Control Plane rejects any invocation of an
// unregistered actionType — there is no dynamic/ad hoc action invocation
// path."
var ErrUnknownAction = errors.New("action: unknown action type")

// Registry is the in-process catalog of registered Action Definitions.
//
// This is deliberately not persisted: a real, versioned Action Catalog is
// Step 3's job (Control Plane Spec §2.2's "Future candidate, not built now"
// — "Not needed yet; ListActions/DescribeAction cover what's required
// today"). Since no other services exist yet to self-register remotely,
// population happens entirely at process startup in cmd/controlplane/main.go
// via cpactions.RegisterAll and vslice.RegisterAll — those two calls are the
// only intended callers of Register, kept that way deliberately (no init()
// self-registration) so the set of invocable actions stays a closed,
// auditable list rather than a side effect of which packages happen to be
// imported.
type Registry struct {
	mu   sync.RWMutex
	defs map[string]Definition
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{defs: make(map[string]Definition)}
}

// Register adds a Definition to the registry. Returns ErrAlreadyRegistered if
// def.ActionType is already registered.
func (r *Registry) Register(def Definition) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.defs[def.ActionType]; exists {
		return fmt.Errorf("%w: %s", ErrAlreadyRegistered, def.ActionType)
	}
	r.defs[def.ActionType] = def
	return nil
}

// Get looks up a Definition by actionType. The ok return distinguishes "not
// registered" from a zero-value Definition.
func (r *Registry) Get(actionType string) (Definition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	def, ok := r.defs[actionType]
	return def, ok
}

// List returns every registered Definition, sorted by ActionType — this
// backs the ListActions control-plane-native action (Control Plane Spec
// §2.2).
func (r *Registry) List() []Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Definition, 0, len(r.defs))
	for _, def := range r.defs {
		out = append(out, def)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ActionType < out[j].ActionType })
	return out
}
