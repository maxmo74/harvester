# Harvester — lab fork: configurable per-node pod CIDR & max-pods

This is a **fork** of [harvester/harvester](https://github.com/harvester/harvester)
carrying **one** small, default-preserving installer feature, plus fork-only
build/versioning tooling.

> **Start here if you are evaluating or upstreaming the change:** the entire
> feature is **one commit** on the `lab/configurable-pod-density` branch
> (base: `v1.9.1`). Everything else on `lab/pod-density-tooling` is fork-only
> tooling (branding, build-env workarounds, docs) and is **not** part of the
> upstream proposal.

---

## 1. What we changed vs upstream

### The feature (upstreamable) — 1 commit, 6 files, +350/−5
Adds two **per-node install options** (interactive wizard + unattended YAML/cmdline):

| Option | Effect | Default when unset |
|---|---|---|
| `install.node_cidr_mask_size` | RKE2 `kube-controller-manager-arg: node-cidr-mask-size-ipv4=<N>` (per-node pod CIDR prefix, `/21`–`/24`) | unchanged (`/24`) |
| `install.max_pods` | kubelet `--max-pods=<N>` (prototype ceiling 1000) | unchanged (200) |

Motivation: high-density nodes need >110 pods, which requires a larger per-node
pod CIDR so the cluster pod range still yields enough per-node subnets. Today
these are effectively fixed in the installer.

Files (all under `pkg/installer/`):

| File | Change |
|---|---|
| `config/config.go` | `NodeCIDRMaskSize` / `MaxPods` fields (`0` = unset → default); `Effective*` getters; `ValidateClusterNetworking` (range + capacity: `max_pods ≤ 2^(32-mask) − 16`); wires effective max-pods into `GetKubeletArgs`/`GetSystemReserved`/`GetKubeReserved`. |
| `config/templates/rke2-90-harvester-server.yaml` | Emits `node-cidr-mask-size-ipv4` **only when set**. |
| `console/install_panels.go` | Two wizard inputs + navigation (create/join). |
| `console/constant.go` | Labels/help text. |
| `console/validator.go` | Calls `ValidateClusterNetworking` on create/join. |
| `config/pod_density_test.go` | Unit tests (getters + validation table). |

**Default-preserving:** unset installs are byte-identical to upstream.

### Fork-only extras (NOT for upstream) — on `lab/pod-density-tooling`
- `-maxN` release branding (`VERSION_SUFFIX` in `scripts/version`) so patched
  builds are distinguishable (e.g. `v1.9.1-max1`). See `docs/lab-pod-density.md` §1b.
- `patches/build-env.patch` — two source workarounds for restricted/privileged
  build hosts (OCI chart source; `curl`→tmp→`mv`). Auto-applied by the build script.
- `scripts/rebase-pod-density.sh`, `scripts/build-patched-iso.sh` — reproducible
  rebase + branded ISO build.
- `docs/lab-pod-density.md` — the deep reference (build, install, gotchas, verification).

---

## 2. Build a branded ISO

On an openSUSE Tumbleweed build VM (`cpu=host` ≥ x86-64-v2, Docker data-root on a
large disk, ~100 GB free):

```bash
git clone https://github.com/maxmo74/harvester.git && cd harvester
git checkout lab/pod-density-tooling
# revision comes from patches/lab-pod-density.version (currently max1)
scripts/build-patched-iso.sh
# -> dist/artifacts/harvester-v<base>-maxN-<arch>.iso
```
The script auto-applies `build-env.patch`, stamps the version, builds the
`harvester-cluster-repo` from source (so its chart version matches the build),
and retags the stock runtime images. Full prerequisites: `docs/lab-pod-density.md` §3, §5.

---

## 3. Unattended install (real hardware)

Inject a kernel cmdline via the ISO's `/boot/grub2/harvester.cfg`
(`set extra_iso_cmdline='…'`), repacked with
`xorriso … -boot_image any replay` (plain in-place commit breaks EFI boot).

Minimum params for `mode=create`:

```
harvester.scheme_version=1
harvester.install.automatic=true harvester.install.mode=create
harvester.install.skipchecks=true harvester.install.device=/dev/<disk>
harvester.install.iso_url=local                 # literal "local" = use booted ISO
harvester.install.management_interface.method=dhcp   # required for automatic installs
harvester.install.management_interface.interfaces=hwAddr:<MAC>
harvester.install.vip=<ip> harvester.install.vip_mode=static harvester.install.vip_cidr=<n>
harvester.install.cluster_dns=10.53.0.10        # in-cluster coredns ClusterIP, NOT an upstream DNS
harvester.install.node_cidr_mask_size=22
harvester.install.max_pods=500
harvester.token=<token> harvester.os.hostname=<name>
harvester.os.dns_nameservers=<upstream-dns>
harvester.os.password=<sha512crypt-hash>
cos.install.power_off=true                      # power off after install (avoids boot-loop)
```

Gotchas (details in `docs/lab-pod-density.md` §4):
- `method=dhcp` is **required** — static leaves the live host with no default route and the bootstrap RKE2 fatals.
- `cluster_dns` is the **in-cluster** DNS server IP (`10.53.0.10`), not an upstream forwarder.
- `iso_url=local` is magic ("use booted ISO"); anything else triggers a URL download.
- `cos.install.power_off=true` powers off after install; then detach the ISO and boot the disk.
- A boot-order change (`qm set --boot`) needs a full **stop/start**, not a reset.

### Resource requirements
A single-node Harvester runs the full stack (RKE2 + Rancher + Fleet + Harvester +
KubeVirt + Longhorn + monitoring) and needs **≥ 8 vCPU / ≥ 16 GiB RAM**
(≈ 13–14 GiB actually used). The installer-layer feature itself works on far
less; only the full UI needs the bigger VM.

---

## 4. Verify on an installed node

```bash
K=/var/lib/rancher/rke2/bin/kubectl
sudo KUBECONFIG=/etc/rancher/rke2/rke2.yaml $K get node <node> \
  -o jsonpath='{.spec.podCIDR}{"  alloc.pods="}{.status.allocatable.pods}{"\n"}'
# expect: 10.52.0.0/22  alloc.pods=500

sudo KUBECONFIG=/etc/rancher/rke2/rke2.yaml $K get --raw \
  /api/v1/nodes/<node>/proxy/configz | tr ',' '\n' | grep -i maxPods
# expect: "maxPods":500

sudo grep -rhE "node-cidr-mask-size-ipv4|max-pods" /etc/rancher/rke2/config.yaml.d/
```

---

## 5. Branches

| Branch | Contents |
|---|---|
| `lab/configurable-pod-density` | **The feature only** (1 commit on `v1.9.1`) — upstreamable. |
| `lab/pod-density-tooling` | Feature + branding + build-env patch + docs + scripts. Build from here. |
| `master` | Tracks upstream. |

## 6. Status
- Feature proven: fresh install yields `podCIDR=/22`, `allocatable.pods=500`,
  kubelet `maxPods=500`, and the full Harvester UI bootstraps.
- Upstream issue/PR **not yet filed** — the feature commit `f829a7f8` is the proposal.
