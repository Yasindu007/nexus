package resourcemanager

import (
	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// RegisterAll registers every Resource Manager Platform Action: the three
// Tenancy-context Create actions this package owns (moved from vslice's
// temporary scaffolding — see vslice/doc.go; Database stays in vslice, see
// kind.go's doc comment), plus the generic UpdateResource/ArchiveResource/
// DetachResource/AdoptResource primitives. This, cpactions.RegisterAll, and
// vslice.RegisterAll are the only intended callers of action.Catalog.Register
// (action/catalog.go's doc comment).
func RegisterAll(reg *action.Catalog, mgr *Manager, repo resource.Repository, specs *SpecRegistry, resolver ProviderResolver) error {
	defs := []action.Definition{
		createOrganizationDefinition(mgr, repo),
		createProjectDefinition(mgr),
		createEnvironmentDefinition(mgr, repo),
		updateResourceDefinition(mgr, repo, specs),
		archiveResourceDefinition(mgr, repo),
		detachResourceDefinition(mgr, repo),
		adoptResourceDefinition(mgr, repo, resolver),
	}
	for _, def := range defs {
		if err := reg.Register(def); err != nil {
			return err
		}
	}
	return nil
}
