# Configure per-node IPv4 pod subnets and kubelet pod capacity

## Summary

Allow operators to choose a node subnet size when creating a Harvester cluster
and a kubelet pod limit when installing each node. Omission preserves the
existing `/24` controller-manager default and `max-pods=200`. This is a proposal
for configuration, not a new supported VM or pod density.

### Related issues

- [#2707](https://github.com/harvester/harvester/issues/2707): raising the default from 110 to 200.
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

Changing an existing cluster's prefix, IPv6 density tuning, dashboard controls,
resource sizing and guarantees about scheduling 500 workloads are out of scope.

## Proposal

### User stories

An operator planning dense nodes can allocate `/22` subnets and advertise 500
pod slots per node. An operator accepting defaults needs no new configuration.
A smaller worker can use a lower kubelet limit with the same cluster prefix.

### User experience in detail

On create, enter `22` and `500` in the cluster networking page. On join, enter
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

Optional installer fields (JSON names shown as YAML):

```yaml
install:
  nodeCidrMaskSize: 22
  maxPods: 500
```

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

The installer checks local ranges and the IPv4 pool before rendering. It uses
zero as the unset sentinel. Proposed policy, open to maintainer review:

- `/21` through `/24`; the node prefix cannot be shorter than the pool prefix.
- `1` through `1000` pods, subject to `2^(32 - prefix) - 16`. The reserve is a
  planning allowance, not an exact CNI limit. Very low limits can prevent
  platform services from starting. The existing CPU formula adds a flat 400m
  above 110, not a proportional increase from 200 to 500.
- With a `/16` pool, the theoretical subnet count is `2^(node prefix - 16)`.

| Node prefix | Address budget after reserve | Node subnets |
|---|---:|---:|
| /24 | 240 | 256 |
| /23 | 496 | 128 |
| /22 | 1008 | 64 |
| /21 | 2032 | 32 |

### Test plan

Run `bash scripts/test-pod-density.sh` with the project build dependencies.
It checks local validation, installer rendering, promotion rendering and upgrade
fixtures. A previous single-node build advertised `/22` and 500 slots; this is
not evidence of multi-node failover or sustained density.

1. Compare a default install with upstream. Create `/22` + 500, join one node
   interactively and one unattended. Check distinct subnets, live kubelet
   limits, DNS, cross-node pod and service traffic.
2. Inspect all three controller-manager command lines after promotion. Test
   admission rejection of prefix changes, leadership transfer, reboots and VM
   migration. Verify allocation of a **new** subnet after leadership changes.
3. Exercise upgrades with the modified upgrade image, including a legacy
   install. Check ManagedChart values, unrelated kubelet arguments and limits.
4. Measure pod slots and distinct pod IPs separately. Exercise more than 254
   pod IPs on one node and approach 500 total pods only if resources permit.

### Upgrade strategy

The upgrade script uses the installer-owned `90-harvester-*` kubelet lists.
It removes only a recognized standalone default `99-max-pods.yaml` override;
otherwise custom overrides, conflicting values and invalid limits require
operator review. Nodes without a configured limit get an additive default.
Legacy 110 is migrated to 200; the installer marks an explicit choice in the
agent file to distinguish intentional 110. Preserve the marker when editing
that file. No existing node subnets are reallocated. The target upgrade image
and chart must contain these changes; stock releases do not provide them.
