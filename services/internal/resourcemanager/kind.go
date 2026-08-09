package resourcemanager

import "github.com/nexus-cloud-platform/nexus/internal/resource"

// Resource Manager directly owns these four kinds' Create Actions (the
// Tenancy context, RESOURCE_MANAGER.md §3) — their kind constants live
// here, the same package that owns the handlers that create them.
const (
	OrganizationKind resource.Kind = "Organization"
	ProjectKind      resource.Kind = "Project"
	EnvironmentKind  resource.Kind = "Environment"
	DatabaseKind     resource.Kind = "Database"
)

// updatableKinds lists every Resource kind the generic UpdateResource/
// ArchiveResource/DetachResource primitives can target today. Manually
// maintained — Kind stays an open string type with no central kind
// registry (Core Resource Model §1) — rather than derived from
// action.Catalog, since Catalog isn't populated until after these very
// Definitions are built. Application/ConfigurationPack/Secret are vslice's
// temporary kinds (internal/vslice/doc.go); their string literals are used
// directly rather than importing vslice, which would invert the intended
// dependency direction (vslice is scaffolding this package is in the
// process of outliving, not something it should depend on). Excludes
// operation.Kind: Operations have their own lifecycle/mutation path
// (CancelOperation, cpactions), not Resource Manager's concern.
var updatableKinds = []resource.Kind{
	OrganizationKind, ProjectKind, EnvironmentKind, DatabaseKind,
	resource.Kind("Application"), resource.Kind("ConfigurationPack"), resource.Kind("Secret"),
}
