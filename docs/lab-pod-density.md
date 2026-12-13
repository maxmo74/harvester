# Build and validate v1.9.1-max3

Above 200 pods, check the logical CPU count and capacity advisory on create
and join confirmation. Automatic installs log it without pausing. `skipchecks`
suppresses the advisory. Check that 200 does not trigger it.

## Build

Use Linux amd64 with x86-64-v2 or newer, Docker BuildKit, Make, Git and
sufficient free space (plan for at least 100 GiB on Docker and workspace
storage). Use a dedicated builder: upstream runs privileged containers.
Check out `lab/pod-density-tooling` with release tags, then run:

```bash
set -o pipefail
scripts/build-patched-iso.sh 2>&1 | tee ../build-max3.log
sha256sum -c dist/artifacts/harvester-v1.9.1-max3-amd64.iso.sha256
```

The wrapper checks version metadata, retags the unmodified controller and
webhook, and builds a derivative of the stock upgrade image containing this
checkout's installer and upgrade script. It compares both files and runs the
upgrade fixtures inside the image before building the ISO. The promotion
script comes from the custom Helm chart. No Docker registry push is required.
Check `scripts/.version_env` for `CHART_VERSION="1.9.1-max3"` and verify the
bundled cluster repository contains `harvester-1.9.1-max3.tgz` before use.
GitHub source commits are not downloadable ISO releases.

## Three fresh VMs

Use isolated networking, unique hostnames and MACs, nested virtualization,
working DHCP, DNS and a default route. Reserve a free VIP. Use normal hardware
preflight checks and a dedicated empty install disk on each VM. A previous
single-node bootstrap succeeded with 8 vCPUs and 16 GiB; that is not a sizing
guarantee for three nodes or workloads. Keep snapshots before destructive tests.

1. Create node 1. Leave the default cluster pool `10.52.0.0/16`, service pool
   `10.53.0.0/16` and cluster DNS `10.53.0.10`. Enter prefix `22`, max pods `500`.
2. Wait for the VIP and dashboard. Join node 2 interactively using the cluster
   endpoint and token. Enter `22` and `500` on the capacity page. Prefix is a
   local validation input on join; it does not change the cluster value.
3. Join node 3 unattended. Add the following to a complete site-specific
   Harvester installation command line (also supply the actual hostname,
   credentials, disk, management MAC and networking). Never reuse node 1's
   unattended ISO on a joining node.

```text
harvester.scheme_version=1 harvester.install.automatic=true harvester.install.mode=join
harvester.server_url=https://<VIP>:443 harvester.token=<TOKEN>
harvester.install.iso_url=local harvester.install.management_interface.method=dhcp
harvester.install.node_cidr_mask_size=22 harvester.install.max_pods=500
cos.install.power_off=true
```

Use one line in GRUB; remove installation media before disk boot. Do not use a
public DNS resolver as `cluster_dns`. Do not commit credentials or unattended images.

## Acceptance checks

From a management node with kubeconfig access:

```bash
kubectl get nodes -o custom-columns=NODE:.metadata.name,CIDR:.spec.podCIDR,PODS:.status.allocatable.pods
kubectl -n fleet-local get managedcharts.management.cattle.io harvester -o jsonpath='{.spec.values.promote.nodeCIDRMaskSize}'
kubectl -n kube-system get pods -l component=kube-controller-manager -o yaml | grep node-cidr-mask-size-ipv4
kubectl get pods -A
```

Require three distinct `/22` networks, 500 slots each and three promoted
controllers with the IPv4 prefix flag. Check the live kubelet `configz` on
each node. Verify pod and service traffic across nodes, CoreDNS, VM migration,
reboots and controller-manager leader transfer. A preexisting subnet surviving
failover does not prove new allocations: add a temporary fresh worker if possible.
Verify above 254 distinct pod IPs separately from total pod count.

For upgrades use a supported source/target version pair and a target built
with this change. Do not assume a same-base `max2` to `max3` transition is
accepted by the upgrade matrix. Check the actual upgrade job image, pod limits,
other kubelet flags and promotion values after upgrade. Preserve logs and IDs.

## Future releases

The revision in `patches/lab-pod-density.version` tracks patch content, not
builds. Fetch the upstream tag and run `scripts/rebase-pod-density.sh vX.Y.Z`
from a clean tooling checkout. Resolve any conflicts before building. The
portable patch includes installer, chart, upgrade, tests and design. Run
`bash scripts/test-pod-density.sh` in the build environment on every new base.
