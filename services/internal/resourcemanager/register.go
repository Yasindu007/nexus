package resourcemanager

import (
	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// RegisterAll registers every Resource Manager Platform Action: the four
// Tenancy-context Create actions this package owns (moved from vslice's
// temporary scaffolding — see vslice/doc.go), plus the generic
// UpdateResource/ArchiveResource/DetachResource/AdoptResource primitives.
// This, cpactions.RegisterAll, and vslice.RegisterAll are the only intended
// callers of action.Catalog.Register (action/catalog.go's doc comment).
func RegisterAll(reg *action.Catalog, mgr *Manager, repo resource.Repository, specs *SpecRegistry, resolver ProviderResolver) error {
	defs := []action.Definition{
		createOrganizationDefinition(mgr, repo),
		createProjectDefinition(mgr),
		createEnvironmentDefinition(mgr, repo),
		createDatabaseDefinition(mgr),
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
