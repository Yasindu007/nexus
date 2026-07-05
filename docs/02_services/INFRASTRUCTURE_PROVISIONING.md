# NEXUS — Infrastructure Provisioning (Service Specification)

**Layer:** Services (builds on `INFRASTRUCTURE_PROVISIONING_PROVIDER_CONTRACT.md`,
`RESOURCE_MANAGER.md`, D-022)

Follows `SERVICE_SPEC_TEMPLATE.md`.

---

## 1. Purpose

Owns `Cluster` and `Virtual Machine` — provisions and deprovisions
compute substrate via the Infrastructure Provisioning Provider Contract,
so Deployment Engine (and everything above it) never has to know
whether that substrate was already there or NEXUS just created it.

## 2. Responsibilities

- Provision, resize, and deprovision Clusters and Virtual Machines
  through the resolved Infrastructure Provisioning Provider.
- Implement the `ClusterReconciler`/`VirtualMachineReconciler` against
  `RESOURCE_MANAGER.md`'s Reconciliation Contract.
- Resolve Placement Policy (D-015) to select which Infrastructure
  Provisioning Provider handles a given request.

## 3. Non-responsibilities

| Owns | Never owns |
|---|---|
| Cluster and Virtual Machine provisioning/lifecycle | What gets deployed onto a Cluster once it exists — Deployment Engine's job, untouched by this service |
| Reconciliation of node count / VM health | The Deployment Provider Contract or its implementations |
| Selecting *which* provisioning Provider, via Placement Policy | Deciding placement policy itself (D-015 remains its own concern) |
| — | Provisioning credentials' storage (Configuration & Secrets Service) |

## 4. Owned Resources

**Cluster** — `spec`: node count, region/location, Kubernetes version
(where applicable). `status`: observed node count, health,
`driftStatus` (meaningful — a node dying is drift).

**Virtual Machine** — `spec`: size/SKU, OS image, region. `status`:
observed power state, IP, `driftStatus`.

## 5. Owned Platform Actions

| Action | Risk tier | Long-running? |
|---|---|---|
| `ProvisionCluster` | High | Yes |
| `ResizeCluster` | Medium | Yes |
| `DeprovisionCluster` | High | Yes |
| `ProvisionVirtualMachine` | Medium | Yes |
| `ResizeVirtualMachine` | Medium | Yes |
| `DeprovisionVirtualMachine` | Medium | Yes |

Risk tiers set higher than most Deployment Engine Actions deliberately
— provisioning and deprovisioning compute is costly, sometimes
physically occupying (bare-metal), and a mistaken `Deprovision` is far
harder to undo than a mistaken `Restart`.

## 6. Published / Consumed Events

**Publishes:** the automatic `ClusterCreated`/`Updated`/`Deleted` and
`VirtualMachineCreated`/`Updated`/`Deleted` lifecycle events (Core
Resource Model, Section 5.2).

**Consumes:** nothing required — provisioning is triggered by direct
Action invocation (typically from Placement Policy resolution during an
Environment's first deploy, or an explicit administrative action), not
by subscribing to other services' events.

## 7. Public Queries

`GetCluster`, `ListClusters`, `GetVirtualMachine`, `ListVirtualMachines`.

## 8. Persistence

Relational OLTP Database contract (System Architecture, Section 7.2) —
standard, same as every other reconcilable kind's envelope storage.

## 9. Reconciliation

Implements the Reconciliation Contract (`RESOURCE_MANAGER.md`, Section
9) via the Infrastructure Provisioning Provider Contract's `Observe()`
— a dead node or an externally-resized VM is drift, detected the same
way Application/Database drift is detected, just one layer further
down the stack.

## 10. External Dependencies

Infrastructure Provisioning Provider implementations (cloud APIs,
Proxmox, bare-metal bootstrap tooling), Resource Manager, Configuration
& Secrets Service (provisioning credentials), Placement Policy.

## 11. Failure Modes

| Failure | Behavior |
|---|---|
| Provider quota/API failure | `ProvisionCluster`'s Operation reaches `Failed` with a diagnosable reason — never silently retries indefinitely against a quota that will never clear. |
| Partial cluster provisioning (some nodes up, some not) | `status.conditions` reflects `Degraded`, never silently reported as `Active`. |
| Deprovision requested on a Cluster with active workloads still scheduled | Rejected by default — deprovisioning underneath running Applications is not a silent operation; requires either the Applications being moved/deleted first, or an explicit forced-deprovision confirmation. |

## 12. Security

Provisioning credentials are the highest-value secret material in the
platform — compromise here means an attacker can create or destroy real
infrastructure, not just read a database. These go through Configuration
& Secrets Service's ordinary non-disclosure guarantee, but the risk
tiers in Section 5 exist specifically because RBAC for *invoking* these
Actions matters more here than almost anywhere else in NEXUS.

## 13. Performance

Provisioning is inherently slow (minutes, not seconds, for a real cloud
API or bare-metal bootstrap) — this is exactly why every Action here is
long-running (D-021) rather than an exception to that pattern.

## 14. Service Invariants

1. A `DeprovisionCluster`/`DeprovisionVirtualMachine` never executes
   against a target with active dependents without explicit forced
   confirmation.
2. Provisioning credentials are never logged, cached outside
   Configuration & Secrets Service, or embedded in any Cluster/VM
   Resource's own `spec`.
3. A partially-provisioned Cluster is reported as `Degraded`, never
   silently as `Active`.

## 15. Future Extensions

Auto-scaling (resize triggered by observed load rather than an explicit
Action) — plausible, not designed now. Multi-region/multi-provider
Cluster federation — no validated need yet.

---
