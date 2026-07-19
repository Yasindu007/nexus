// Package resource implements NEXUS's generic Resource envelope and its
// persistence boundary (Core Resource Model §2). It is kind-agnostic by
// design: it knows nothing about Organization, Application, Database, or any
// other specific kind — that knowledge belongs to Resource Manager (Step 5).
package resource

// Kind identifies the type of a Resource (Organization, Project, Application,
// ...). It intentionally stays an open string type rather than a closed enum:
// the set of kinds (Core Resource Model §3) is expected to grow, and this
// package has no business knowing the full registry.
type Kind string

// ManagementMode records how much of the platform's lifecycle automation
// applies to a Resource (D-011). Unlike Kind, this set is fixed by D-011 for
// every kind, so it's a closed type.
type ManagementMode string

const (
	ManagementModePlatformManaged ManagementMode = "platform-managed"
	ManagementModeExpertManaged   ManagementMode = "expert-managed"
	ManagementModeObservedOnly    ManagementMode = "observed-only"
)

// Valid reports whether m is one of the three values D-011 defines.
func (m ManagementMode) Valid() bool {
	switch m {
	case ManagementModePlatformManaged, ManagementModeExpertManaged, ManagementModeObservedOnly:
		return true
	}
	return false
}

// Phase is the coarse lifecycle phase of a Resource's status (Core Resource
// Model §2.3). It stays an open string type because a kind may define its own
// vocabulary instead of the default one — Operation is the documented example
// (§3.1: Pending/Running/Succeeded/Failed/Cancelled/TimedOut).
type Phase string

const (
	PhaseActive    Phase = "active"
	PhaseSuspended Phase = "suspended"
	PhaseArchived  Phase = "archived"
	PhaseDeleted   Phase = "deleted"
)

// DriftStatus records whether a Resource's live infrastructure matches
// NEXUS's desired-state model (D-001). Unlike Phase, this set is closed and
// applies uniformly to every kind (§2.3).
type DriftStatus string

const (
	DriftStatusInSync  DriftStatus = "in-sync"
	DriftStatusDrifted DriftStatus = "drifted"
	DriftStatusUnknown DriftStatus = "unknown"
)

// Valid reports whether d is one of the three values §2.3 defines.
func (d DriftStatus) Valid() bool {
	switch d {
	case DriftStatusInSync, DriftStatusDrifted, DriftStatusUnknown:
		return true
	}
	return false
}
