# NEXUS — Observability (Service Specification)

**Layer:** Services (fifth document — builds on `RESOURCE_MANAGER.md`,
`DEPLOYMENT_PROVIDER_CONTRACT.md`, `CONFIGURATION_SECRETS_SERVICE.md`)

Follows `SERVICE_SPEC_TEMPLATE.md`. Generic infrastructure (DDD, Section
2) — write-short applies.

---

## 1. Purpose

Aggregates logs, metrics, and traces from every managed Resource's
underlying infrastructure and correlates them with the Resource
lifecycle, so Deployment Engine, AI Platform, and Incident Engine share
one diagnostics interface instead of each querying infrastructure
directly.

## 2. Responsibilities

- Serve `GetLogs`/`GetMetrics`/`GetEvents` queries by delegating to the
  resolved Deployment Provider's `Logs()`/`Metrics()`/`Events()`
  (`DEPLOYMENT_PROVIDER_CONTRACT.md`, Section 1) for live data, and to
  the Log/Metrics/Trace Backend (System Architecture, Section 7.7) for
  historical retention.
- Correlate telemetry with deployment lifecycle by consuming
  `DeploymentStarted`/`Succeeded`/`Failed` — every query result is
  attributable to a specific `resourceId` and, where applicable, an
  `operationId` (D-021), never an anonymous blob.
- Provide streaming variants (`StreamLogs`, `StreamMetrics`) for live
  tailing, alongside point-in-time queries.
- **Scan sensitive telemetry — build logs, init container logs,
  migration output, exec session output — for secret material before
  persisting or serving it** — closing the leak surface
  `DEPLOYMENT_ENGINE.md` (Section 12) flagged but explicitly left
  unsolved. See Section 10.
- **Own and evaluate Alert Rules** (Glossary) — threshold conditions on
  metrics/telemetry that, when crossed, publish `AlertTriggered` for
  Incident Engine to consume (Section 6). This was named as this
  service's own deferred Future Extension; promoted now that a real
  need exists.

## 3. Non-responsibilities

| Owns | Never owns |
|---|---|
| Telemetry aggregation and correlation | Resource envelope/status (Resource Manager) |
| Retention policy execution | Telemetry *generation* — the Provider produces it, Observability only consumes (`DEPLOYMENT_PROVIDER_CONTRACT.md`) |
| Sensitive Data Inspection scanning (Section 10) | Knowledge of any actual sensitive value (Section 10 — by construction, not by discipline) |
| Streaming query interfaces | Alerting thresholds, anomaly correlation, or Incident creation — Incident Engine's job once specified |

## 4. Owned Resources

None beyond `Alert Rule` (Glossary) — a read/aggregation layer for
telemetry, but a real Resource owner for alerting. `spec`: target
Resource/kind, metric, threshold, comparator, duration, and
**`severity`** (Low/Medium/High/Critical — the same vocabulary Incident
uses for `priority`, deliberately, since a Critical Alert Rule and a P1
Incident are the same concept at two different points in the pipeline).
`status`: currently firing (true/false) — not a `phase`, an observed
evaluation result (Section 2.3's precedent for kind-specific `status`
shapes applies here too).

## 5. Owned Platform Actions

| Action | Risk tier | Long-running? |
|---|---|---|
| `CreateAlertRule` | Low | No |
| `DeleteAlertRule` | Low | No |

(Section 2's correction to the Blueprint — `GetLogs`/`GetMetrics`/
`GetEvents` are Queries, not Actions — still applies; these two are the
first genuine mutating Actions this service owns.)

## 6. Published / Consumed Events

**Publishes:** `AlertTriggered` (Section 2) when an Alert Rule crosses
its threshold — plus the automatic `AlertRuleCreated`/`Deleted`
lifecycle events (Core Resource Model, Section 5.2).

**Consumes:** `DeploymentStarted`/`Succeeded`/`Failed` (Blueprint,
Section 2), to correlate telemetry with the deployment lifecycle it
occurred during.

## 7. Public Queries

`GetLogs(resourceId, options)`, `GetMetrics(resourceId, options)`,
`GetEvents(resourceId, options)`, `StreamLogs(resourceId)`,
`StreamMetrics(resourceId)` — all read-only (API Standards, Section 0).

## 8. Persistence

Log/Metrics/Trace Backend contract (System Architecture, Section 7.7) —
already flagged there as deferred to the Technology tier despite being
directionally named early on; unaffected by anything here.

## 9. Reconciliation

**N/A.** No `spec`, no desired state — a telemetry pipeline, not a
reconciled Resource.

## 10. The Sensitive Data Inspection boundary

Deployment Engine's own spec named a risk without solving it: a build
process can echo a secret value into its own log output. But build logs
are just one example of a broader category — **sensitive telemetry**:
output whose origin makes it plausible for secret material to leak into
it unintentionally. Init container logs, database migration output,
shell/exec session output (`DEPLOYMENT_PROVIDER_CONTRACT.md`'s escape
hatch), and CI job output all carry the same risk through the same
mechanism. Observability treats this as one category with one solution,
not a special case per producer — Deployment Engine is simply the first
of several plausible producers of sensitive telemetry, not a hardcoded
special relationship.

The naive fix — Observability scans telemetry content against known
secret values — would require Observability to *hold* those values,
directly contradicting Configuration & Secrets Service's structural
non-disclosure guarantee (that document, Section 12). Instead:

Configuration & Secrets Service exposes an **internal-only Sensitive
Data Inspection** capability (that document, Section 7) — not part of
the public API Standards surface, never RBAC-exposed to any caller —
that takes candidate telemetry text and returns it redacted, without
ever handing the raw sensitive value to the caller. Observability calls
this on any telemetry classified as sensitive before persisting or
serving it. The value never crosses the trust boundary; only a
yes/no-plus-redacted-text result does.

This keeps the non-disclosure guarantee intact *and* solves the
practical leak surface, rather than choosing one over the other.

## 10a. Direct notification path for Critical severity — bypassing correlation delay, not correlation itself

`AlertTriggered` has two independent consumers, not one replacing the
other:

```
AlertTriggered
   ├──→ Incident Engine (always) — correlates, dedupes, opens/updates
   │     an Incident through its normal lifecycle. Unaffected by this
   │     addition.
   └──→ Notification Service (Critical severity only) — pages
         immediately, in parallel, without waiting for correlation to
         decide whether a ticket is warranted.
```

**Why both, not either/or:** Incident Engine's correlation and
deduplication (`INCIDENT_ENGINE.md`, Section 12) exists to prevent
alert-storm noise from becoming ten separate tickets for one underlying
failure — that's still exactly the right behavior for ticket-tracking,
and nothing here changes it. But correlation takes a moment, and for a
`Critical`/P1-severity signal, the moment you'd wait for that is exactly
the moment you'd want to already be paged. This isn't a faster ticket —
it's an instant page that runs *alongside* the normal, still-correlated
ticket. Both fire from the same `AlertTriggered` event; neither depends
on the other's outcome.

**Scope, deliberately narrow:** only `severity: Critical` Alert Rules
get the direct path. `High`/`Medium`/`Low` go through Incident Engine's
correlation only, same as `DeploymentFailed` and drift signals already
do — this isn't a general "skip correlation" escape hatch, it's specific
to the one case where correlation latency itself is the problem.

## 11. External Dependencies

Deployment Provider(s) (live telemetry source), Resource Manager
(lifecycle events for correlation), Configuration & Secrets Service's
internal Sensitive Data Inspection capability (Section 10).

## 12. Failure Modes

| Failure | Behavior |
|---|---|
| Provider telemetry unreachable | Returns partial/stale data with an explicit "as of" timestamp — never silently presents stale data as current, never silently returns empty as if no logs exist. |
| Sensitive Data Inspection unavailable | **Fails closed** — refuses to persist or serve un-scanned sensitive telemetry rather than risk serving unredacted content. This is the security-critical path; availability loses to the non-disclosure guarantee here, deliberately. |

## 13. Security

Ordinary RBAC gates read access — a caller only sees logs/metrics for a
Resource they're authorized to read (Core Resource Model, Section 7).
Sensitive Data Inspection (Section 10) is a stricter, structural
guarantee layered on top of RBAC, not a substitute for it.

## 14. Performance

Streaming interfaces are long-lived connections — a distinct scaling
concern from point-in-time queries, which scale via the backend's own
read replicas (Technology tier).

## 15. Service Invariants

1. Observability never knowingly receives or stores a raw sensitive
   value — enforced structurally by the Sensitive Data Inspection
   boundary (Section 10), not by discipline alone.
2. A telemetry query never triggers a mutating Platform Action (API
   Standards, Section 0) — Observability has none to trigger.
3. Sensitive Data Inspection failure fails closed, never open.
4. All telemetry is attributable to a `resourceId` and, where
   applicable, an `operationId` — never anonymous.
5. **Historical telemetry is immutable.** Sensitive Data Inspection may
   replace a value with a redaction placeholder at ingest time, but
   telemetry is never edited, deleted, rewritten, or "normalized" after
   persistence for any other reason — including narrowing failures out
   of the record, compressing history, or backfilling corrections.
   Append-only history (with narrowly-scoped, ingest-time sanitization
   as the sole exception) is what makes Observability's record
   trustworthy for later diagnosis and audit.

## 16. Future Extensions

Distributed tracing correlation across multi-service request flows
(beyond a single Application's deploy flow) — plausible, not designed
now. Anomaly detection (beyond simple threshold Alert Rules) — no
validated need yet.

---