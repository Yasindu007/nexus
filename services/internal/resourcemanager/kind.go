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
