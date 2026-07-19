package vslice

import (
	"github.com/nexus-cloud-platform/nexus/internal/action"
	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// RegisterAll registers every Vertical Slice domain action (see doc.go for
// which future step supersedes each). This and cpactions.RegisterAll are the
// only intended callers of action.Registry.Register (action/registry.go's
// doc comment).
func RegisterAll(reg *action.Registry, repo resource.Repository) error {
	defs := []action.Definition{
		createOrganizationDefinition(repo),
		createProjectDefinition(repo),
		createEnvironmentDefinition(repo),
		deployApplicationDefinition(repo),
		createDatabaseDefinition(repo),
		createConfigurationPackDefinition(repo),
		createSecretDefinition(repo),
		getApplicationStatusDefinition(repo),
	}
	for _, def := range defs {
		if err := reg.Register(def); err != nil {
			return err
		}
	}
	return nil
}
