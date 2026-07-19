# NEXUS — Infrastructure Provisioning Provider Contract

**Layer:** Design (a small, focused contract — not a service. Builds on
D-022, and sits explicitly below `DEPLOYMENT_PROVIDER_CONTRACT.md`,
which this document does not modify)

> Purpose, in one line: this is what closes the gap named honestly back
> when OQ-016 was first raised — Deployment Provider Contract assumes a
> cluster already exists; this contract is what can create one.

---

## 1. The interface

```
interface InfrastructureProvisioningProvider {
  ProvisionCluster(spec)             // -> Cluster handle
  ResizeCluster(clusterId, nodeCount)
  DeprovisionCluster(clusterId)
  ProvisionVirtualMachine(spec)      // -> VirtualMachine handle
  ResizeVirtualMachine(vmId, spec)
  DeprovisionVirtualMachine(vmId)
  Observe(target)                    // -> node/VM health, count, IPs
}
```

## 2. Relationship to the Deployment Provider Contract — composed, not merged

```
Infrastructure Provisioning Provider   ← this contract
  ProvisionCluster()
        ↓ produces
     a Cluster (Glossary, D-022)
        ↓ becomes the `target` for
Deployment Provider (D-004, unchanged)
  Deploy() / Scale() / Observe()
```

A Deployment Provider never provisions compute — that assumption from
D-004 stands entirely unchanged. This contract only ever produces the
substrate a Deployment Provider subsequently targets. The two never
call into each other directly; they're connected only through the
`Cluster`/`VirtualMachine` Resource each layer respectively produces and
consumes.

## 3. Reconciliation

`Cluster` and `Virtual Machine` are reconcilable (Core Resource Model,
Section 3 — `driftStatus` is meaningful: a node can die, a VM can be
resized outside NEXUS). They implement the same Reconciliation Contract
(`RESOURCE_MANAGER.md`, Section 9) as Application/Database — `Observe`
here backs `Reconciler.Observe()`, exactly the same delegation shape
`DEPLOYMENT_PROVIDER_CONTRACT.md` Section 2 already established for a
different Reconciler.

## 4. Placement, not decided here

Same precedent as the Deployment Provider Contract, Section 5: *whether*
to provision new compute or reuse existing, and *which* Infrastructure
Provisioning Provider to use, is resolved by Placement Policy (D-015).
This contract only defines what a resolved Provider must implement.

## 5. Retry and idempotency

Same requirement as the Deployment Provider Contract, Section 6 —
`ProvisionCluster`/`ProvisionVirtualMachine` must be safely retriable
without double-provisioning after a timeout. This matters more here than
almost anywhere else in the platform: a double-provisioned cluster is a
real, billable, or physically-occupying mistake, not just a stray
database row.

## 6. Credentials

Provisioning credentials (a cloud provider's API key, Proxmox
credentials, an SSH key for bare-metal bootstrap) are managed through
Configuration & Secrets Service like any other credential (D-007,
D-020) — this contract never hardcodes or specially handles them, and
they're subject to the exact same non-disclosure guarantee as everything
else.

## 7. What this contract deliberately does not do

- Does not specify how a given implementation actually provisions
  anything (a cloud SDK call, Proxmox's API, a k3s bootstrap script over
  SSH) — Technology tier.
- Does not enumerate every future implementation (Azure, AWS, GCP,
  Proxmox, bare-metal-plus-k3s, a local dev provider) — each is simply
  an implementation of this interface.
- Does not decide networking, DNS, or TLS for a provisioned Cluster's
  ingress — that remains Deployment Provider / Technology-tier concern,
  unaffected by this contract existing.

---
