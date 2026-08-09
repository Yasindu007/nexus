package resourcemanager

import "github.com/nexus-cloud-platform/nexus/internal/resource"

// Resource Manager directly owns these three kinds' Create Actions (the
// Tenancy context, RESOURCE_MANAGER.md §2/§3) — their kind constants live
// here, the same package that owns the handlers that create them. Database
// deliberately isn't here: RESOURCE_MANAGER.md §9 explicitly assigns
// DatabaseReconciler to "Workloads... implemented by the Deployment Engine
// domain service," and §5's action table has no CreateDatabase row —
// Database stays in vslice's temporary scaffolding (see vslice/doc.go)
// until that context exists, a code-review finding on this package's first
// attempt to own it.
const (
	OrganizationKind resource.Kind = "Organization"
	ProjectKind      resource.Kind = "Project"
	EnvironmentKind  resource.Kind = "Environment"
)

// updatableKinds lists every Resource kind the generic UpdateResource/
// ArchiveResource/DetachResource primitives can target today. Manually
// maintained — Kind stays an open string type with no central kind
// registry (Core Resource Model §1) — rather than derived from
// action.Catalog, since Catalog isn't populated until after these very
// Definitions are built. Application/ConfigurationPack/Secret/Database are
// vslice's temporary kinds (internal/vslice/doc.go); their string literals
// are used directly rather than importing vslice, which would invert the
// intended dependency direction (vslice is scaffolding this package is in
// the process of outliving, not something it should depend on). These
// generic envelope-level primitives still apply to Database even though
// Resource Manager doesn't logically own it — Resource Manager remains the
// one physical implementer for every kind's Resource envelope regardless
// of logical ownership (RESOURCE_MANAGER.md §8). Excludes operation.Kind:
// Operations have their own lifecycle/mutation path (CancelOperation,
// cpactions), not Resource Manager's concern.
var updatableKinds = []resource.Kind{
	OrganizationKind, ProjectKind, EnvironmentKind,
	resource.Kind("Application"), resource.Kind("ConfigurationPack"), resource.Kind("Secret"), resource.Kind("Database"),
}
