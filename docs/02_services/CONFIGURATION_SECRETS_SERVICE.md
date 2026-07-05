# NEXUS — Configuration & Secrets Service (Service Specification)

**Layer:** Services (second document — builds on `RESOURCE_MANAGER.md`
and the full Design tier)

Follows `SERVICE_SPEC_TEMPLATE.md`. Per that template's write-short rule:
resource lifecycle, the reconciliation framework, Action execution, API
conventions, and event publishing mechanics are **not** re-explained
here — see `RESOURCE_MANAGER.md` and `CONTROL_PLANE_SPEC.md`. This
document covers only what's unique to Configuration & Secrets.

---

## 1. Purpose

Owns configuration and secret material platform-wide (D-007, D-020),
exposing it to Applications purely by reference — this is the service
that makes "users should never think in terms of Kubernetes Secrets"
(D-020's rationale) actually true.

## 2. Responsibilities

- Own Configuration Pack, Configuration Profile, Secret, Certificate.
- Resolve references at deployment time — an Application's `spec` holds
  a `configPackId`/`secretId` reference, never a raw value; this service
  resolves it into an actual injected value only when Deployment Engine
  needs it (Section 5).
- Rotate Secrets and renew Certificates without requiring the consuming
  Application to change its own `spec`.
- Enforce that raw secret values never leave this service's boundary —
  runtime invariant #7 (System Architecture, Section 8) is this
  service's responsibility to uphold, not just a platform aspiration.

## 3. Non-responsibilities

| Owns | Never owns |
|---|---|
| Configuration Pack / Profile / Secret / Certificate content | The Application's own `spec` (only referenced by it) |
| Rotation and renewal scheduling | Actual injection into a running workload (Deployment Engine's job — this service resolves the value, Deployment Engine places it) |
| Reference resolution | Deployment/actuation of any infrastructure |
| Encryption-at-rest, versioning (via the Secret Backend Provider) | The Secret Backend Provider's own implementation — that's a Provider (D-004/D-013 pattern), pluggable and swappable underneath this service |

## 4. Owned Resources — kind-specific detail beyond the base envelope

- **Configuration Pack** — `spec`: named bundle of key-value references
  and settings (e.g. connection info, monitoring hooks, backup policy);
  itself holds references to Secrets, never raw values (D-020's
  "Production PostgreSQL" example). Non-reconcilable (Core Resource
  Model, Section 3 table) — pure CRUD, no drift concept.
- **Configuration Profile** — `spec`: a preset mapping an Environment to
  one or more Configuration Packs. Non-reconcilable.
- **Secret** — `spec`: metadata only (name, rotation policy); the raw
  value itself is never stored in the Resource envelope — it lives
  exclusively in the Secret Backend Provider (System Architecture,
  Section 3), referenced but not embedded. `status`: rotation state,
  `driftStatus: unknown` (never reconciled against infrastructure —
  Core Resource Model, Section 3.1 precedent).
- **Certificate** — `spec`: domain(s), issuer preference. `status`:
  `driftStatus` is meaningful here (unlike Secret) — a Certificate can
  genuinely drift from its expected state by silently expiring; this is
  the reconcilable exception in this service's Resource set (Core
  Resource Model, Section 3 table already flagged this).

## 5. Owned Platform Actions

| Action | Input | Risk tier | Long-running? |
|---|---|---|---|
| `CreateSecret` | organizationId, name, value, rotation policy | Medium | No |
| `RotateSecret` | secretId | Medium | No |
| `CreateConfigurationPack` | organizationId, name, references | Low | No |
| `ApplyConfigurationProfile` | environmentId, profileId | Low | No |
| `IssueCertificate` | domain(s), issuer preference | Medium | Yes — issuance/ACME challenge can take real time |
| `RenewCertificate` | certificateId | Medium | Yes |

Note: `CreateSecret`'s input includes the raw `value` — this is the one
Action in the entire platform whose input must never appear in a log
line or audit record verbatim (Control Plane Spec, Section 6's audit
linkage records that the Action happened, never the payload for this
specific Action type).

## 6. Published / Consumed Events

**Publishes:** `SecretCreated`, `SecretRotated`, `ConfigPackCreated`,
`ConfigPackUpdated`, `CertificateIssued`, `CertificateRenewed` — plus the
automatic per-kind lifecycle events (Core Resource Model, Section 5.2).
None of these ever carry a raw secret value in the payload — only the
fact that a change occurred (consistent with DDD Section 7's Domain vs.
Integration Event distinction: even the richer internal event never
holds the raw value, since it must never exist outside this service's
boundary at all).

**Consumes:** `ApplicationCreated`, `ApplicationDeleted` (Blueprint,
Section 2) — to know when configuration bindings need to be created or
cleaned up.

## 7. Public Queries

`GetConfigurationPack`, `ListConfigurationPacks`, `GetCertificateStatus`
— standard Resource Manager-backed queries (Section 7 of that document)
for everything except raw secret values, which have **no** query
endpoint at all. A Secret's value is never returned by a read — it's
only ever resolved internally for injection (Section 5's `spec`
description). This is a deliberate asymmetry: every other Resource kind
in the platform is fully readable by an authorized caller; Secret's
value specifically is not, by design, regardless of RBAC grant.

**Internal-only capability, not part of the public API surface: Sensitive
Data Inspection.** Given candidate text, returns it with any currently
active sensitive value redacted, without ever returning the raw value
itself to the caller. Named generically on purpose — today it only
detects Secret/Certificate material, but the interface doesn't assume
that's the only category it will ever need to catch (API keys, tokens,
customer PII are plausible future additions without changing the
interface). Not RBAC-exposed to any external caller; consumed
specifically by `OBSERVABILITY.md` (Section 10 of that document) to
scan telemetry for accidentally-leaked sensitive material without
Observability ever holding the value being checked against.

## 8. Persistence

Split across two different capability contracts (System Architecture,
Section 3 — the only bounded context with this split, flagged there
when it was first decided):
- Configuration Pack, Configuration Profile → Relational OLTP Database
  (7.2), same as most other contexts.
- Secret, Certificate → Secret Backend Provider (7.4) specifically —
  encryption-at-rest and rotation semantics the relational store doesn't
  provide.

## 9. Reconciliation

**N/A for Configuration Pack, Configuration Profile, Secret** — pure
CRUD. **Applies to Certificate** — implements the Reconciliation
Contract (`RESOURCE_MANAGER.md`, Section 9): `Observe()` checks expiry
against the issuer, `Diff()`/`Plan()`/`Apply()` trigger renewal ahead of
expiry, `UpdateStatus()` reports `driftStatus: drifted` if a Certificate
is found expired or about to expire without a successful renewal
in-flight.

## 10. External Dependencies

Secret Backend Provider (encryption, versioning, rotation — D-020),
Certificate-issuing Capability Provider (e.g. an ACME/Let's Encrypt
implementation, D-013), Resource Manager (envelope for the two
non-secret kinds).

## 11. Failure Modes

| Failure | Behavior |
|---|---|
| Secret Backend Provider unreachable | `RotateSecret`/`CreateSecret` fail synchronously — never silently fall back to storing a value elsewhere. |
| Certificate renewal fails near expiry | `status.conditions` surfaces `RenewalFailing`; this is exactly the kind of thing the Incident Engine (once specified) should correlate into an Incident before actual expiry. |
| Reference to a deleted Secret/Pack | Deployment Engine's own `DeployApplication` fails validation at deploy time (Section 5) — never deploys with a silently-missing configuration reference. |

## 12. Security

The one service in the platform where "never owns" (Section 3) matters
most in the reverse direction too: nothing outside this service's
boundary — not an API response, not an event payload, not a log line,
not even this platform's own Audit Log — may ever contain a raw secret
value. This is stricter than ordinary RBAC-gated read access; it's a
structural guarantee, not a permission.

**Watch-item, not yet a Decision:** this guarantee is architectural
enough that it could eventually justify its own Foundation entry (a
"Secret Non-Disclosure" principle or decision). Deliberately not
promoting it yet — per the Services-tier discipline, a rule earns
Foundation status by recurring across multiple independently-written
service specs, not by seeming important the first time it appears here.
Revisit after a few more Services-tier documents exist.

## 13. Performance

Not on the reconciliation-worker sharding path (Section 9 applies only
to Certificate, a small fraction of this service's load). The
performance-relevant path is reference resolution at deploy time
(Section 5) — this must be fast enough not to become the bottleneck in
the Vertical Slice's Step 8 reconciliation.

## 14. Service Invariants

1. A raw secret value exists in exactly one place: the Secret Backend
   Provider. Never duplicated into the Resource envelope, an event, a
   log, or the Audit Log.
2. `RotateSecret` never changes a Secret's `secretId` — consumers'
   references remain valid across rotation (Stable Internal Identity
   principle, applied to secrets specifically).
3. A Configuration Pack's references are validated to exist at creation
   time — it cannot reference a Secret that doesn't exist.
4. Certificate renewal is attempted before expiry, never only after
   (Section 9) — reactive-only renewal would defeat the point of
   modeling `driftStatus` for Certificates at all.

## 15. Future Extensions

Feature flags, policy packs, service discovery, environment-variable
templating beyond Configuration Packs — all named as plausible
extensions of this service back in D-020's review, none built. They
still don't have a validated role in anything specified so far
(Vertical Slice, this document) — same standard applied to every other
deferred candidate in this repository.

---
