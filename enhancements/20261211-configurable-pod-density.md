# Configure per-node IPv4 pod subnets and kubelet pod capacity

## Summary

Allow operators to choose an IPv4 node subnet size when creating an IPv4 or
IPv4-first dual-stack Harvester cluster and a kubelet pod limit when installing
each node. Omission preserves the
existing `/24` controller-manager default and `max-pods=200`. This is a proposal
for configuration, not a new supported VM or pod density.

### Related issues

- [#2707](https://github.com/harvester/harvester/issues/2707) and [#3916](https://github.com/harvester/harvester/pull/3916): the 200-pod default and its upgrade path.
- [#3558](https://github.com/harvester/harvester/pull/3558#issuecomment-1489185771): prior proposal closed because of live-change and upgrade costs. This proposal excludes live changes and requires upgrade tests.
- [#7156](https://github.com/harvester/harvester/pull/7156) and [#7196](https://github.com/harvester/harvester/issues/7196): promotion and immutability of cluster network settings.
- [#11309](https://github.com/harvester/harvester/pull/11309): IPv4-first dual-stack installer support.
- [#5894](https://github.com/harvester/harvester/issues/5894): later RKE2 files replacing kubelet arguments.
- [#5602](https://github.com/harvester/harvester/issues/5602): documenting VM capacity per node.

## Motivation

Platform services and VM workloads compete for pod slots. Raising only the
kubelet limit does not increase the IPv4 address budget. Conversely, assigning
larger subnets consumes the cluster pool faster without raising the kubelet limit.

### Goals

- Configure both values in the installer without editing RKE2 files by hand.
- Keep the node prefix consistent when agents become management nodes.
- Preserve intentional kubelet settings through upgrades.

### Non-goals

No live edits to a node's limit, subnet resizing, IPv6 tuning, dashboard controls,
resource sizing changes or guarantees about scheduling 500 workloads. A node's
limit is chosen at installation; upgrades preserve it rather than change it.

### Alternatives

Raising the global default changes the scheduling budget on every host without
creating more IP addresses. Deriving subnet size from the first node's limit
makes the smallest bootstrap host determine the cluster's future capacity.
Manual drop-ins depend on RKE2 file ordering and are not a promotion policy.
Separate settings let operators plan the cluster for the largest expected node
while selecting a lower limit for each smaller host.

## Proposal

### User stories

An operator planning dense nodes can allocate `/22` subnets and advertise 500
pod slots per node. An operator accepting defaults needs no new configuration.
A smaller worker can use a lower kubelet limit with the same cluster prefix.

### User experience in detail

On create, leave the cluster pod CIDR at `10.52.0.0/16` and enter `22` and
`500` on the following pod capacity page. On join, enter
the existing cluster prefix and this node's limit in the capacity page. Blank
or zero selects defaults. The join prefix is a **local validation input**: it
neither changes the cluster nor proves a match. The installer does not retrieve
the live prefix. An incorrect declaration could allow a limit too high for the
actual subnet. Confirm the cluster setting before joining.

Above the Harvester default of 200, create and join show the requested limit
and detected logical CPU count at confirmation and log a non-blocking advisory
at install time. Automatic installs require no extra acknowledgement. Setting
`skipchecks` suppresses this advisory, not the address validation.

The [SIG Scalability thresholds](https://github.com/kubernetes/community/blob/master/sig-scalability/configs-and-limits/thresholds.md)
list `min(110, 10 × cores)` for pods per node. This is a performance reference,
not a kubelet enforcement rule or a sizing formula for higher densities.
Logical CPUs may share physical cores. Measure CPU and memory headroom under
peak load, including VM migration and pod churn, before raising density.

### API changes

Optional fields under `install` (partial unattended configuration):

```yaml
install:
  node_cidr_mask_size: 22
  max_pods: 500
```

The installer JSON names are `nodeCidrMaskSize` and `maxPods`. The internal
chart value is `promote.nodeCIDRMaskSize`, matching `promote.clusterPodCIDR`.
The prefix is a length, not a CIDR string. Omission does not emit an override.

### IPv4-first dual stack

The same settings apply to Harvester's existing IPv4-first dual-stack mode.
For example, these are the network fields of a create configuration:

```yaml
install:
  ip_families: [IPv4, IPv6]
  cluster_pod_cidr: "10.52.0.0/16,fd52::/56"
  cluster_service_cidr: "10.53.0.0/16,fd53::/112"
  cluster_dns: "10.53.0.10,fd53::a"
  node_cidr_mask_size: 22
  max_pods: 500
```

Both pools are retained. Only the IPv4 node prefix is configured. IPv6 keeps
Kubernetes' default `/64` node allocation; no IPv6 mask flag is emitted.
Each node consumes one subnet per family. In this example the IPv4 pool fits
64 nodes and the IPv6 pool fits 256, so at most 64 nodes can receive both.
The kubelet limit is 500 pods in total, not 500 per family. With explicit
density settings, the IPv6 pool must support `/64` allocation within the
[Kubernetes CIDRSet bitmap limit](https://github.com/kubernetes/kubernetes/blob/v1.36.6/pkg/controller/nodeipam/ipam/cidrset/cidr_set.go)
(`/48` through `/64`). An IPv6 pool too small for three management nodes
triggers an advisory, as does an insufficient IPv4 pool. IPv6-first and
IPv6-only modes are outside upstream's existing installer scope.

With both density fields omitted, keep upstream validation and rendering.

Kernel command-line equivalents:

```text
harvester.install.node_cidr_mask_size=22 harvester.install.max_pods=500
```

## Design

### Implementation overview

```text
create: nodeCidrMaskSize ─┬─ initial server RKE2 config
                          └─ ManagedChart promote.nodeCIDRMaskSize
                              └─ promotion job → promoted server RKE2 config
create/join: maxPods ─────── local kubelet arguments and CPU reservation input
```

The initial server and promotion job both emit `node-cidr-mask-size-ipv4`
only for an explicit prefix. The Helm value follows the existing cluster CIDRs.
The ManagedChart admission policy compares effective prefixes (absent means
24) on updates with existing promotion values. Persisted Node CIDRs alone do
not configure a new controller-manager. The agent config remains on promoted
nodes and supplies the kubelet arguments.

### Configuration ownership

The existing cluster pod pool is a read-only input to density validation. The
installer does not derive, resize or replace it from either density setting.
Create seeds the first server and the chart; the ManagedChart promotion value
supplies the prefix for later servers. Join writes local agent settings only.
The local kubelet limit is independent of the cluster prefix. The installer
and OEM records are provisioning inputs, not evidence of effective runtime
settings. Check both the generated files and live components after upgrades
and reboots; do not infer the prefix solely from a previously assigned subnet.

### Validation

The installer checks local ranges and the IPv4 pool before rendering. It uses
zero as the unset sentinel. Proposed policy, open to maintainer review:

- `/21` through `/24`; the node prefix cannot be shorter than the pool prefix.
- Explicit new limits: `200` through `2000` pods, subject to
  `min(2000, 2^(32 - prefix) - 16)`. This is an input bound, not a tested
  workload density. The reserve is a planning allowance, not an exact CNI
  limit. The existing CPU formula adds a flat 400m
  above 110, not a proportional increase from 200 to 500.
- With a `/16` pool, the theoretical subnet count is `2^(node prefix - 16)`.

| Node prefix | Maximum configured pods | Subnets in the same /16 |
|---|---:|---:|
| /24 | 240 | 256 |
| /23 | 496 | 128 |
| /22 | 1008 | 64 |
| /21 | 2000 | 32 |

### Test plan

Run `bash scripts/test-pod-density.sh` with the project build dependencies.
It checks installer inputs and provisioning, default and custom dual-stack
pools, invalid family ordering, IPv4 and IPv6 budgets, Helm promotion, the rendered CEL
expression and upgrade fixtures. This is not a live admission or upgrade test.

A v1.9.1-based prototype installed three nodes unattended. After promotion,
all three kubelets reported 500 via `configz`; each controller-manager pod
specified the IPv4 prefix 22. Each node ran 270 Ready pause pods with 270
distinct addresses inside its assigned `/22` (810 unique addresses total).
This measures allocation and readiness at one point, not network reachability,
VM density, sustained performance, failover or upgrade safety.

Remaining integration tests:

1. Compare a default install with upstream. Create `/22` + 500, join one node
   interactively and one unattended. Check distinct subnets, live kubelet
   limits, DNS, cross-node pod and service traffic. Repeat in IPv4-first dual
   stack; verify both assigned subnets and addresses and traffic over both
   families. Do not infer dual-stack reachability from an IPv4-only run.
2. Inspect all three controller-manager command lines after promotion. Test
   admission rejection of prefix changes, leadership transfer, reboots and VM
   migration. Verify allocation of a **new** subnet after leadership changes.
3. Exercise supported upgrades of an existing default cluster and a cluster
   created with explicit settings. Check ManagedChart values, node subnets,
   unrelated kubelet arguments and effective limits.
4. Measure pod slots and distinct pod IPs separately. Exercise more than 254
   pod IPs on one node and approach 500 total pods only if resources permit.

### Upgrade strategy

Upgrading Harvester does not opt an existing cluster into higher density.
Keep the existing pod and service CIDRs, DNS address and assigned node subnets.
When the node prefix is omitted, continue to omit the controller override.
For clusters created with an explicit prefix, retain it on all management nodes
and in the ManagedChart so subsequent promotions use the same prefix.

- Legacy nodes: where there is no explicit limit, supply the 200 default
  additively. Preserve explicit lower values, including 110, rather than
  guessing their origin from a YAML comment. Require operator review if a
  conflicting default override makes the intended value ambiguous.
- Configured nodes: inspect the installer-owned `90-harvester-*` files. Only
  replace or remove a proven, single-document generated default override.
  Reject malformed, ambiguous or conflicting inputs without changing files.
  Validate all nodes before drain, persist writes safely and test retries.
- Mixed versions: during a supported rolling upgrade, inspect effective kubelet
  limits and controller arguments at each step. Verify new allocations after
  leadership transfer, not just the continued presence of old assignments.

The node upgrade script checks local files before the node's drain operations
and rechecks before writing. It does not change Harvester's upgrade eligibility
rules. The two upgrade scenarios above still require end-to-end validation.

## Open decisions

1. Can join discover the authoritative prefix, or should a mismatch block
   registration before the kubelet can advertise an unsafe limit?
2. What ceiling and address reserve are maintainers prepared to validate?
   How should legacy explicit limits below 200 be treated?
