# NEXUS — Deployment Engine (Service Specification)

**Layer:** Services (third document — builds on `RESOURCE_MANAGER.md`,
`CONFIGURATION_SECRETS_SERVICE.md`, `DEPLOYMENT_PROVIDER_CONTRACT.md`,
and `API_STANDARDS.md`)

Follows `SERVICE_SPEC_TEMPLATE.md`. Per the write-short rule: this
document should not need to invent anything — if it does, that's a
signal something upstream is still missing, not a reason to improvise
here.

---

## 1. Purpose

Deployment Engine is the domain service (DDD, Section 3.3) that
implements reconciliation for Application and Database — it's the
concrete `ApplicationReconciler` and `DatabaseReconciler` that
`RESOURCE_MANAGER.md`'s Reconciliation Contract calls into. It owns no
aggregate of its own (DDD's finding, restated because it's the whole
reason this is a domain service and not a bounded context).

## 2. Responsibilities

- Implement `ApplicationReconciler` and `DatabaseReconciler` against the
  Reconciliation Contract (`RESOURCE_MANAGER.md`, Section 9).
- Ingest a source (Git/OCI/Helm/YAML, D-011); for Git sources, build a
  container image and push it to the OCI Registry (System Architecture,
  Section 7.6) before any deploy is attempted.
- Request resolved configuration from Configuration & Secrets Service
  at deploy/reconcile time and pass it to the Deployment Provider's
  `Deploy()` call (`DEPLOYMENT_PROVIDER_CONTRACT.md`, Section 1) —
  Deployment Engine never stores or caches resolved secret values itself
  beyond the immediate call.
- Resolve Placement Policy (D-015) to select which Deployment Provider
  instance handles a given Application/Database.
- Translate Provider-level infrastructure events (Deployment Provider
  Contract, Section 3) into `status.conditions` and NEXUS domain events
  — this is where that translation actually happens.

## 3. Non-responsibilities

| Owns | Never owns |
|---|---|
| Reconciliation execution (`Apply()`/`Verify()`) for Application/Database | The Application/Database Resource envelope itself (Resource Manager) |
| The build pipeline (source → image) | Configuration/secret storage (Configuration & Secrets Service) |
| Provider selection via Placement Policy | RBAC/AI-policy decisions (Platform Control Plane) |
| Translating infrastructure events into conditions | The Deployment Provider's own implementation (a Capability Provider, D-013 — Deployment Engine calls it, doesn't implement it) |
| `DeployApplication`/`ScaleApplication`/etc. Action definitions | Resource Graph edges, Observability telemetry storage, Marketplace's orchestration (Marketplace calls these same Actions like any other caller — no special path) |

## 4. Owned Resources

None directly — acts on Application and Database, both owned by
Resource Manager (Tenancy/Workloads). This is the concrete instance of
DDD's finding that Deployment is a domain service, not a bounded
context: no aggregate, no envelope of its own.

## 5. Owned Platform Actions

| Action | Risk tier | Long-running? |
|---|---|---|
| `DeployApplication` | Medium (Production: higher per environment-scoped policy, D-012) | Yes |
| `ScaleApplication` | Medium | No (typically fast; may be long-running for large scale deltas) |
| `RestartApplication` | Medium | No |
| `RollbackDeployment` | Medium–High | Yes |
| `CreateDatabase` | Medium | Yes |

All already named in the Vertical Slice/Blueprint — restated here with
risk tiers, not redefined.

## 6. Published / Consumed Events

Restates Blueprint, Section 2 without repeating the detail: publishes
`DeploymentStarted`/`Succeeded`/`Failed`, `ScalingStarted`; consumes
`ConfigPackUpdated`/`SecretRotated` to know when a running Application's
injected configuration needs refreshing.

## 7. Public Queries

None of its own. Resource status is read through Resource Manager's
`GetResource`; logs/metrics are read through Observability, which
itself calls the Deployment Provider's `Logs()`/`Metrics()` — Deployment
Engine doesn't duplicate a query surface for either.

## 8. Persistence

None of its own — owns no aggregate (Section 4). Build artifacts land in
Object Storage (System Architecture, Section 7.5); images in the OCI
Registry (7.6) — both already-specified capability contracts, not new
ones.

## 9. Reconciliation — this service *is* the implementer

Concretely, for `ApplicationReconciler`:

- **`Observe()`** — call the Deployment Provider's `Observe(target)`.
- **`Diff()`** — compare observed image/version/replica count/config
  reference against `spec`.
- **`Plan()`** — determine what changed: redeploy, scale, or refresh
  injected configuration (triggered by a consumed `ConfigPackUpdated`/
  `SecretRotated` event, Section 6).
- **`Apply()`** — resolve configuration (Section 2), then call the
  Provider's `Deploy()`/`Scale()`/`Restart()` as needed.
- **`Verify()`** — re-`Observe()` to confirm the change took effect.
- **`UpdateStatus()`** — produce `status.conditions` (`Ready`,
  `Scaling`, `Updating`, `Reconciling`, `BuildFailed`) — this is the
  concrete case of Resource Manager's "Reconciler produces, Resource
  Manager stores" Conditions-ownership rule.

`DatabaseReconciler` follows the identical shape without the build step.

## 10. External Dependencies

Resource Manager (orchestrates the loop calling into this service),
Deployment Provider implementations, Configuration & Secrets Service,
OCI Registry, Object Storage, Placement Policy resolution.

## 11. Failure Modes

| Failure | Behavior |
|---|---|
| Build fails (bad source, failed detection) | `DeploymentFailed`; `status.conditions` includes `BuildFailed` with a diagnosable reason — this is exactly what the Vertical Slice's Step 10 AI diagnosis needs to cite. |
| Provider unreachable during `Apply()` | Retry with backoff per the Reconciliation Contract; `status.conditions` reflects `Reconciling`. |
| Configuration & Secrets Service unavailable at deploy time | `DeployApplication` fails validation outright — never deploys with missing or stale configuration (consistent with that service's own Section 11). |
| `RollbackDeployment` with no prior verified successful state | Rejected with a clear reason — never a silent no-op. |

## 12. Security

Build logs are a real risk surface worth naming explicitly: if a build
process echoes an injected secret value into its own log output, that
silently violates Configuration & Secrets Service's structural
non-disclosure guarantee (that document, Section 12) even though
Deployment Engine itself owns no secret material. Build log capture must
be treated as a potential leak point, not an inert diagnostic artifact.

## 13. Performance

The build step is the expected bottleneck for the Vertical Slice's
performance target — already explicitly excluded from that target
("excluding application build time," Vertical Slice, Section 6). Worth
restating here so it isn't accidentally included when someone
implements Section 13's equivalent measurement later.

## 14. Service Invariants

1. Deployment Engine never persists a Resource envelope itself — all
   envelope writes go through Resource Manager.
2. An image is never deployed before it's durably pushed to the OCI
   Registry — no deploying from a local or ephemeral build cache.
3. Configuration/secret resolution happens fresh at every deploy or
   reconcile cycle, never cached across cycles in a way that could serve
   a credential past its rotation.
4. `RollbackDeployment` always targets a previously *verified* successful
   deployment state — never an arbitrary or unverified `spec`.

## 15. Future Extensions

Multi-stage/custom build pipelines, blue-green or canary deployment
strategies — plausible, not designed now, no validated role in the
Vertical Slice yet.

---
