# Configurable per-node pod CIDR prefix and kubelet max-pods

## Summary

Harvester's installer currently fixes two cluster-density parameters that are
otherwise first-class RKE2/kubelet knobs: the **per-node pod CIDR prefix**
(hard-coded to the RKE2 default of `/24`) and the **kubelet `max-pods`** value
(hard-coded to `200`). This proposal makes both **configurable at install time**,
through the interactive ISO wizard and the unattended config (YAML / kernel
command line), while leaving the current values as the defaults so that existing
and default installs are byte-for-byte unchanged.

The two knobs are coupled: raising `max-pods` above the Kubernetes default only
works if the per-node pod subnet is large enough to hold that many pod IPs. The
proposal therefore validates the pair together at install time and, when they are
incompatible, tells the operator the smallest per-node prefix that would work.

### Related Issues

- [#2707](https://github.com/harvester/harvester/issues/2707) — "increase 110 pods
  per node limit" (closed/completed). The origin of the hard-coded `MaxPods = 200`;
  it raised the default but left it non-configurable. This proposal makes it
  configurable — the natural follow-up.
- [#5894](https://github.com/harvester/harvester/issues/5894) — "set kubelet
  parameters via a configuration file" (open). Documents the `99-max-pods.yaml`
  override problem (a `99-*` config file supersedes the `90-*` installer files);
  the upgrade handling in this proposal accounts for it.
- [#5602](https://github.com/harvester/harvester/issues/5602) — "document maximum
  number of VMs per node" (open). Motivation: demand for higher per-node density.
- [#11415](https://github.com/harvester/harvester/issues/11415) — IPv6 for KubeOVN
  (open). Aligns with the IPv6 non-goal below.
- RKE2 `node-cidr-mask-size-ipv4` / kubelet `max-pods` are already supported by the
  underlying components; this change only surfaces them in the installer.

## Motivation

### Goals

- Let an operator set the kubelet `max-pods` per node at install time (default
  remains `200`).
- Let an operator set the IPv4 per-node pod CIDR prefix at install time (default
  remains `/24`), so a denser cluster still yields enough per-node subnets from the
  cluster pod CIDR.
- Keep both defaults identical to today's behaviour; a cluster that does not set
  the new fields must be indistinguishable from an upstream install.
- Validate the two values (and the cluster pod CIDR) together, on both **create**
  and **join**, with actionable error messages.

### Non-goals

- **Not** a claim of a benchmarked/supported pod density. The upper bound is a
  conservative guardrail (see below); densities beyond the Kubernetes default are
  the operator's responsibility to validate for their workload.
- Changing these values **after** install (post-install mutation of the
  controller-manager / kubelet args) is out of scope.
- IPv6 per-node prefix (`node-cidr-mask-size-ipv6`) is out of scope here and is
  tracked as a follow-up aligned with the dual-stack work.
- Cluster-wide *authoritative* propagation of these values to joining nodes is out
  of scope for the first iteration (see "Join model" under Design).

## Proposal

Two optional install fields:

| Field (unattended) | Wizard label | Range | Default | Rendered as |
|---|---|---|---|---|
| `install.node_cidr_mask_size` | Per-node Pod CIDR prefix | `21`–`24` | `24` (`/24`) | `kube-controller-manager-arg: node-cidr-mask-size-ipv4=<N>` |
| `install.max_pods` | Max pods per node | `1`–`1000` | `200` | kubelet `max-pods=<N>` (also feeds the kube/system CPU-reservation calculation) |

### User Stories

**Story 1 — high-density node.** An operator plans nodes that must host well
beyond the ~110-pod Kubernetes default (e.g. many small VMs via KubeVirt). Today
they cannot: even if they raise `max-pods` manually, the `/24` per-node prefix caps
each node at ~254 pod IPs, and the installer offers no way to change it. With this
change they set `max_pods=500` and `node_cidr_mask_size=22` at install and get a
node that advertises 500 allocatable pods, with a `/22` pod subnet per node.

**Story 2 — conservative operator.** An operator installs with defaults. Nothing
changes: the controller-manager argument is not emitted, kubelet keeps `max-pods=200`,
and the rendered config is identical to an upstream install.

### User Experience In Detail

Interactive wizard, on the existing **Cluster Network** page, two new inputs below
Pod/Service CIDR and Cluster DNS. Both accept blank (= default). Invalid values are
rejected inline (e.g. "must be one of /24, /23, /22, /21"). After the last field, a
cross-field check runs and, if `max_pods` will not fit the chosen prefix, the wizard
shows e.g.:

> 500 pods per node exceeds the capacity of a /24 node subnet (240 addresses);
> choose a larger per-node prefix (e.g. /22) or reduce max_pods

Unattended, the same fields are read from the install config (YAML `install.maxPods`,
`install.nodeCidrMaskSize`, or kernel cmdline `harvester.install.max_pods`,
`harvester.install.node_cidr_mask_size`) and validated by the install-time config
validator.

### API changes

Two additive, optional fields on the installer `install` config:

```yaml
install:
  nodeCidrMaskSize: 22   # optional; 0/omitted => /24
  maxPods: 500           # optional; 0/omitted => 200
```

No existing field changes meaning. No API removals.

## Design

### Implementation Overview

The installer changes are in `pkg/installer`, plus one upgrade-script change:

- **`config/config.go`** — two fields on `Install` (`NodeCIDRMaskSize`, `MaxPods`,
  both `int` with `omitempty`). `0` is the "unset" sentinel and maps to the upstream
  default via `EffectiveNodeCIDRMaskSize()` / `EffectiveMaxPods()`. `max_pods` is
  wired into `GetKubeletArgs`, `GetSystemReserved`, and `GetKubeReserved` so the
  CPU-reservation calculation uses the configured value. (Note: upstream's
  `calculateCPUReservedInMilliCPU` adds a *flat* +400m once `max-pods` exceeds 110;
  it does **not** scale continuously with density. This change does not alter that
  algorithm — it surfaces configuration, not a new resource-sizing model.)
  `ValidateClusterNetworking()`
  enforces:
  - `max_pods` in `1..MaxPodsCeiling`;
  - per-node prefix in `21..24`;
  - per-node prefix `>=` the cluster pod CIDR prefix;
  - `max_pods` fits the per-node subnet capacity, using a conservative address
    reservation (`2^(32-mask) - reserve`); on failure it reports the smallest
    sufficient prefix.
- **`config/templates/rke2-90-harvester-server.yaml`** — emits
  `kube-controller-manager-arg: [node-cidr-mask-size-ipv4=<N>]` **only when**
  `node_cidr_mask_size` is set, so default installs are unchanged.
- **`console/install_panels.go` / `console/constant.go`** — the two wizard inputs,
  per-field validators, navigation, and help text.
- **`console/validator.go`** — calls `ValidateClusterNetworking()` for `create` and
  `join` modes (covers the unattended path).
- **`package/upgrade/upgrade_node.sh`** — the upgrade writes `99-max-pods.yaml`,
  which is parsed after the installer files and would reset `max_pods` (see #5894).
  The upgrade now reconciles it: it preserves a configured value higher than the
  default and otherwise keeps the default bump. See "Upgrade strategy".

**Why a plain `int` with a `0` sentinel (not `*int`):** both values are invalid at
`0` (a prefix of `/0` and `max-pods=0` are meaningless), so `0` is an unambiguous
"unset" marker, keeps the JSON schema/loader simple, and preserves defaults with
`omitempty`. A pointer would add allocation and nil-handling for no gain.

**Join model (first iteration):** these are *per-node install* values. `max_pods`
per node may legitimately differ across nodes (normal Kubernetes behaviour). For
`node_cidr_mask_size`, the value is written only to `90-harvester-server.yaml`,
which the installer writes only for the **initial create server** (when
`ServerURL` is empty); joining servers therefore never receive a conflicting
per-node prefix and inherit the cluster value from the datastore. So a mismatched
join server is not possible via this path. `ValidateClusterNetworking` runs on join
and validates the joining node's *own* configuration (it does not — and cannot —
compare against the running cluster at install time). Cluster-wide authoritative
fetch remains an optional follow-up.

**Interactive join limitation:** the cluster-network wizard page is currently shown
only in `create` mode, so interactive `join` cannot set `max_pods`; unattended join
can (via the kernel command line / YAML). Exposing `max_pods` on the interactive
join flow is a follow-up that must be validated interactively.

### Test plan

- **Unit** (`config/pod_density_test.go`): `Effective*` getters (default + set);
  `GetKubeletArgs` uses the effective value; a table over `ValidateClusterNetworking`
  (defaults, each prefix/pod-count boundary, over-capacity, out-of-range prefix,
  negative pods, ceiling, non-`/16` cluster pool, prefix-shorter-than-pool); and the
  `suggestedNodeCIDRMaskSize` hint.
- **Manual / integration:** unattended `create` with `node_cidr_mask_size=22
  max_pods=500`; verify the node's `podCIDR` is a `/22`, `status.allocatable.pods`
  is `500`, the live kubelet reports `maxPods=500`, and the rendered
  `90-harvester-server.yaml` carries `node-cidr-mask-size-ipv4=22`. Verify a default
  install renders no controller-manager argument.

### Upgrade strategy

No migration; existing clusters are unaffected (fields absent ⇒ defaults).

`max_pods` needs special care on upgrade. The upgrade job writes
`config.yaml.d/99-max-pods.yaml` (parsed *after* the installer's
`90-harvester-*.yaml`) to bump legacy nodes to the current default. Left as-is,
that would reset an operator-configured value on every upgrade (the override
problem described in #5894). This change makes the upgrade reconcile the value:
it reads the configured `max-pods` from `90-harvester-{server,agent}.yaml` and
keeps it when it is higher than the default, so a configured density survives
upgrade while legacy low-density nodes are still raised to the default (never
downgraded below it).

`node_cidr_mask_size` needs no upgrade handling: it is a cluster-scoped
controller-manager parameter persisted in the datastore and set by the initial
server, so it is not re-derived per node on upgrade. Changing either value on an
already-installed node remains a manual, RKE2-supported operation and is out of
scope here.

## Note

### Per-node prefix vs maximum node count

A larger per-node prefix consumes the cluster pod CIDR faster, so it lowers the
maximum number of nodes the cluster can hold. The node ceiling is
`2^(node_prefix - cluster_prefix)`; with the default `10.52.0.0/16` cluster pod
CIDR that gives:

| Per-node prefix | Addresses per node | Capacity (reserve 16) | Max node subnets |
|---|---|---|---|
| `/24` (default) | 256 | ~240 | 256 |
| `/23` | 512 | ~496 | 128 |
| `/22` | 1024 | ~1008 | 64 |
| `/21` | 2048 | ~2032 | 32 |

These are theoretical subnet counts, not benchmarked supported cluster sizes.

The installer validates pods-per-node against the per-node subnet, but it cannot
validate total node count against the cluster pod CIDR because the final node
count is unknown at install time. Operators planning a large cluster with a large
per-node prefix should widen `cluster_pod_cidr` accordingly. Surfacing this trade-off
as an explicit install-time warning (given an expected node count) is a candidate
follow-up.

### Deliberately conservative ceiling

The `MaxPodsCeiling` of `1000` is deliberately conservative: it prevents obviously
wrong input while the community benchmarks higher densities. It is a single named
constant and can be raised (or made a setting) if/when higher densities are
validated. The per-node capacity check uses a conservative address reservation so
validation never over-promises addressable pods.

### Design parameters (open for maintainer discussion)

These are deliberate, tunable choices — not established Kubernetes/Harvester
requirements — offered as a starting point:

| Parameter | Value | Rationale / discussion |
|---|---|---|
| Per-node prefix range | `/21`–`/24` | `/22` already covers the 1000-pod ceiling; `/21` is generous headroom. Wider ranges waste the cluster pool and cut node count. |
| `MaxPodsCeiling` | `1000` | Conservative guardrail pending benchmarking; could be raised or made a setting. |
| `podCIDRAddressReserve` | `16` | Conservative slack above the Canal/host-local network/broadcast/gateway reservations, so validation never over-promises. Could be made CNI-exact. |

### Considered and intentionally scoped out

- **Authoritative cluster-wide propagation.** Joining nodes must currently carry
  values consistent with the cluster; the installer does not fetch the running
  cluster's effective values. A cluster-level source of truth is a follow-up.
- **IPv6 / dual-stack.** Only `node-cidr-mask-size-ipv4` is emitted; the IPv6
  counterpart should land alongside the dual-stack work.
- **Post-install mutation.** Changing these on an already-installed node remains a
  manual, RKE2-supported operation.
- **UI / CRD surfacing.** These are install-time options; exposing them in the
  Harvester dashboard and the cluster-config CRD (and reconciling them in the
  operator) is a separate follow-up. The installer is the sole writer of the RKE2
  node config **at install time** (the upgrade job also writes some `99-*` config
  files, handled under "Upgrade strategy").
