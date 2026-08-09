package resourcemanager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/nexus-cloud-platform/nexus/internal/resource"
)

// Provider reads a Resource's live infrastructure state — the seam
// AdoptResource needs to import desired state from something NEXUS doesn't
// yet control (RESOURCE_MANAGER.md §9). Real implementations arrive with
// the Kubernetes Deployment Provider (Step 9); nothing in this package
// depends on a concrete one.
type Provider interface {
	ReadLiveState(ctx context.Context, res resource.Resource) (json.RawMessage, error)
}

// ProviderResolver resolves which Provider actually owns a Resource's
// target infrastructure, given a caller-supplied targetRef. targetRef's
// shape (cluster/namespace/resource-name, or otherwise) is a Step 9
// concern — opaque to this package.
type ProviderResolver interface {
	Resolve(ctx context.Context, res resource.Resource, targetRef string) (Provider, error)
}

// ErrNoProviderAvailable is returned by noProviderResolver — Step 5's only
// registered ProviderResolver, since no real Deployment/Capability
// Provider exists until Step 9. RESOURCE_MANAGER.md §9: "If live state
// can't be read, the Action fails outright rather than adopting blind
// against an assumption" — this makes that specified failure path real and
// truthful today, rather than faking a successful adopt.
var ErrNoProviderAvailable = errors.New("resourcemanager: no provider available")

// noProviderResolver always fails. Step 9 supplies a real ProviderResolver;
// AdoptResource's Handler body doesn't change when that happens — same
// precedent as vslice.DeployApplication's documented "a later step
// replaces only this function's body."
type noProviderResolver struct{}

func (noProviderResolver) Resolve(_ context.Context, res resource.Resource, _ string) (Provider, error) {
	return nil, fmt.Errorf("%w: kind %s", ErrNoProviderAvailable, res.Metadata.Kind)
}

// NewNoProviderResolver returns Step 5's only ProviderResolver.
func NewNoProviderResolver() ProviderResolver { return noProviderResolver{} }
