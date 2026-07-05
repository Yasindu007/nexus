# NEXUS — Deployment Provider Contract

**Layer:** Design (a small, focused contract — not a service. Builds on
D-004, D-009, and Resource Manager's Reconciliation Contract)

> Purpose, in one line: Deployment Engine should know Providers, not
> Kubernetes. This formalizes the interface every Deployment Provider
> (D-004) implements, so that adding a Docker, Nomad, or cloud-VM
> Provider later never requires changing Deployment Engine itself.

---

## 1. The interface

```
interface DeploymentProvider {
  Deploy(spec)              // realize a new desired state
  Scale(target, replicas)
  Restart(target)
  Delete(target)
  Observe(target)           // -> observed state; backs Reconciler.Observe()
  Logs(target, options)     // -> log stream; backs Observability's GetLogs
  Metrics(target)           // -> metric stream; backs Observability's GetMetrics
  Events(target)            // -> infrastructure event stream (see Section 3)
  Exec(target, command)     // escape-hatch capability, see Section 4
  PortForward(target, port) // escape-hatch capability, see Section 4
}
```

## 2. Relationship to the Reconciliation Contract

`RESOURCE_MANAGER.md`'s Reconciliation Contract (`Observe → Diff → Plan
→ Apply → Verify → UpdateStatus`) is implemented by a kind-specific
Reconciler (e.g. `ApplicationReconciler`). That Reconciler's `Observe()`
and `Apply()` steps are exactly where this contract gets called — the
Reconciler is the orchestration-aware caller; the Provider is the dumb
infrastructure executor with no knowledge of `spec`/`status` or Resource
identity at all, only of the target it was told to act on. This is the
precise delegation boundary Resource Manager's Non-responsibilities
table (Section 3 of that document) pointed to without formalizing it.

## 3. Events, disambiguated

`Events(target)` returns **infrastructure-level** events (e.g. a
Kubernetes Pod's scheduling events) — these are not the same thing as
NEXUS's own domain events (D-008). If an infrastructure event is worth
surfacing further, the calling Reconciler translates it into a NEXUS
domain event or a `status.condition` (Core Resource Model, Section
5.1) — this contract's `Events()` never gets published directly onto
the Integration Event bus.

## 4. The escape hatch, precisely scoped

`Exec()` and `PortForward()` exist because Expert-Managed resources
(D-011) need them — this is literally what "expert" access means in
practice. They're Provider-level capabilities regardless of management
mode, but exposure is a *higher-layer* decision: Deployment Engine may
choose not to expose `Exec`/`PortForward` through any Platform Action
for a Platform-Managed resource at all, while making them available for
Expert-Managed ones. This contract doesn't decide that policy — it just
ensures the capability exists uniformly across every Provider so the
policy can be enforced consistently wherever it's decided.

## 5. Placement, not decided here

*Which* concrete Provider instance handles a given call is resolved by
Placement Policy (D-015) — this contract defines what every resolved
Provider must implement, not which one gets chosen.

## 6. Retry and idempotency

Every method must be safely retriable (System Architecture's idempotency
requirement, Section 2) — a Reconciler may call `Deploy()` again after a
timeout without knowing whether the first call actually succeeded, and
the Provider must handle that without double-provisioning.

## 7. What this contract deliberately does not do

- Does not specify how a Kubernetes Provider implements `Deploy()`
  (`kubectl apply` vs. a client SDK) — Technology tier.
- Does not define the wire format between Deployment Engine and a
  Provider (in-process call vs. gRPC to a separate process) —
  Technology/Implementation tier.
- Does not enumerate every future Provider (Docker, Nomad, Azure, AWS,
  local) — each is simply an implementation of this same interface,
  added without touching Deployment Engine, which is the entire point.

## 8. Future candidate, deliberately not added: Interactive Access Provider

`Exec()`/`PortForward()` on *this* contract cover interactive access for
anything already deployed through a Deployment Provider — sufficient for
v0.1. A genuinely separate need will emerge once NEXUS manages targets
that aren't deployed through a Deployment Provider at all (a VM, bare
metal, an Observed-Only imported Resource, D-011) — interactive access
to those isn't a deployment concern, it's its own cross-cutting
capability, the same category as Notification or Identity (D-013).

Sketched, not designed: a future `Interactive Access Provider` Capability
Provider kind:

```
interface InteractiveAccessProvider {
  OpenInteractiveSession(target)
  CloseSession(session)
  ResizeTerminal(session)
  ExecuteCommand(session, command)
  UploadFile(session, file)
  DownloadFile(session, path)
  StreamStdout(session)
  StreamStderr(session)
}
```

Deliberately generic rather than shell-shaped, because D-002's Interface
Parity applies here too: Dashboard, CLI, and an AI Agent should all be
able to call `ExecuteCommand()` and read `StreamStdout()` through the
exact same interface — an AI diagnosing a failure by running `cat
/etc/os-release` inside a container uses the same calls a human's
terminal session would, not a separate AI-shaped variant. Implementations
(Kubernetes Exec, SSH, cloud-vendor session brokers) are all pluggable
underneath one `OpenTerminal`-style Platform Action. Explicitly **not**
modeled as an extension of *this* contract, since conflating "how to
deploy" with "how to get an interactive session" would blur two
different capabilities that happen to overlap only in the Kubernetes
case. Named here so it isn't forgotten, same treatment as every other
deferred candidate in this repository — no ownership boundary validated
yet, no role in the Vertical Slice, not built.

---
