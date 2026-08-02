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

// Catalog is the in-process catalog of registered Action Definitions
// (renamed from "Registry" per ARCHITECTURE_VERSION.md's Step 3 naming note:
// its role is discovery and metadata lookup, not just registration).
//
// This remains deliberately not persisted. Control Plane Spec §2.2 names a
// future "Action Registry" subsystem as a "future candidate, not built
// now" that would "formaliz[e] registration/discovery as explicit metadata
// management" — it does not itself specify persistence, versioning, or
// remote self-registration; those are just plausible shapes such a
// subsystem might eventually take. As of Step 3, every registered service
// (cmd/controlplane) still runs as a single process, so there is no second
// deployable that would need to self-register into a shared catalog
// remotely yet; this is an observation about the current repository, not a
// documented topology commitment, and should be revisited if/when a later
// step introduces its own deployable. Action Definition versioning (API
// Standards §8, Control Plane Spec §5) is already handled today by giving
// an incompatible version its own actionType string (e.g.
// "DeployApplication.v2") — an ordinary map key, not a second lookup axis.
// Population happens entirely at process startup in
// cmd/controlplane/main.go via cpactions.RegisterAll and vslice.RegisterAll
// — those two calls are the only intended callers of Register, kept that
// way deliberately (no init() self-registration) so the set of invocable
// actions stays a closed, auditable list rather than a side effect of which
// packages happen to be imported.
type Catalog struct {
	mu   sync.RWMutex
	defs map[string]Definition
}

// NewCatalog returns an empty Catalog.
func NewCatalog() *Catalog {
	return &Catalog{defs: make(map[string]Definition)}
}

// Register adds a Definition to the catalog. Returns ErrAlreadyRegistered if
// def.ActionType is already registered.
func (r *Catalog) Register(def Definition) error {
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
func (r *Catalog) Get(actionType string) (Definition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	def, ok := r.defs[actionType]
	return def, ok
}

// List returns every registered Definition, sorted by ActionType — this
// backs the ListActions control-plane-native action (Control Plane Spec
// §2.2).
func (r *Catalog) List() []Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Definition, 0, len(r.defs))
	for _, def := range r.defs {
		out = append(out, def)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ActionType < out[j].ActionType })
	return out
}
