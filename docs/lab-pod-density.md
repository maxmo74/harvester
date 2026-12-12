# Lab feature: configurable per-node pod CIDR prefix & kubelet max-pods

This branch adds two **installer** options to Harvester so each node's pod
network size and pod density can be set at install time instead of accepting
the upstream defaults (per-node `node-cidr-mask-size` `/24` and kubelet
`max-pods` 110).

- `install.node_cidr_mask_size` (int, `0` = unset → upstream default)
  → rendered as `kube-controller-manager-arg: node-cidr-mask-size-ipv4=<n>`
- `install.max_pods` (int, `0` = unset → upstream default)
  → rendered as `kubelet-arg: max-pods=<n>`

**Status:** proven end-to-end on a live single-node install (v1.9.1 base):
node `podCIDR = 10.52.0.0/22`, `allocatable.pods = 500`, live kubelet
`maxPods = 500`. See *Verification* below.

> This is an **experimental / lab** feature. It is installer-only; the runtime
> images are unchanged. It is not a supported upstream density guarantee.

---

## 1. The canonical patch

- Branch `lab/configurable-pod-density` = **one commit** on top of the
  `v1.9.1` tag. That single commit is the whole feature.
- `patches/lab-pod-density.patch` is `git format-patch` of that commit, kept in
  the repo so the change survives branch loss and can be replayed onto any tag.

Files touched (6, +350/-5):

| File | What / why |
|------|-----------|
| `pkg/installer/config/config.go` | New `NodeCIDRMaskSize` and `MaxPods` fields on the `Install` struct (plain `int`, `0` = unset sentinel so the rancher `mapper`/`FuzzyNames` loader is happy). Helpers `EffectiveNodeCIDRMaskSize()` / `EffectiveMaxPods()` return the value or the upstream default. `GetKubeletArgs()` uses `EffectiveMaxPods()`. Capacity validation uses the conservative `2^(32-mask) - 16` reserved-addresses rule. `SmallestRecommendedMask()` for hints. |
| `pkg/installer/console/install_panels.go` | Interactive console panels for the two new values, and passing them through the automatic (unattended) path. |
| `pkg/installer/console/validator.go` | Validates the values (mask range vs. cluster CIDR capacity; max-pods sanity). |
| `pkg/installer/console/constant.go` | Panel/label constants for the new prompts. |
| `pkg/installer/config/templates/rke2-90-harvester-server.yaml` | Renders `node-cidr-mask-size-ipv4` and `kubelet-arg max-pods` only when the values are set. |
| `pkg/installer/config/pod_density_test.go` | Unit tests: `TestValidateClusterNetworking`, `TestEffectiveMaxPods`, `TestGetKubeletArgsUsesEffectiveMaxPods`, `TestSmallestRecommendedMask`. |

---

## 1b. Release branding (distinguishable version)

Patched builds are branded so they are never confused with an upstream release.
A patched build of `v1.9.1` is **`v1.9.1-max1`**.

The `-maxN` suffix is the **patch's own revision**, NOT a per-build choice and
NOT tied to the base version:

- The same patch applied to different bases keeps the **same** revision:
  `v1.9.1-max1` and `v1.8.3-max1` are the *same* patch on different bases.
- The revision is bumped **only when the patch content changes** (a new feature
  or a bug fix in the max release): `max1` → `max2`, etc. If nothing changed,
  the number stays.

**Single source of truth:** `patches/lab-pod-density.version` (currently
`max1`). `scripts/build-patched-iso.sh` reads it automatically; you do **not**
pass a suffix per build. To release a new patch revision, edit that file
(`max1`→`max2`) in the same commit that changes `patches/lab-pod-density.patch`.

Mechanism: an opt-in `VERSION_SUFFIX` in `scripts/version` (fork-only branding,
kept out of the upstreamable feature patch). When set, the version is built from
the **nearest base tag** + the revision, so:

- `VERSION` (baked into the binary, shown by `harvester`/UI) → `v1.9.1-max1`
- ISO filename → `harvester-v1.9.1-max1-amd64.iso`
- image tags (`IMAGE_PUSH_TAG`) → `v1.9.1-max1`
- `CHART_VERSION` → `1.9.1-max1`

It deliberately does **not** tag the commit, so the tagged-build
`upgrade-matrix.yaml` check is skipped.

```bash
scripts/build-patched-iso.sh          # revision auto-read from patches/lab-pod-density.version
# override (rarely needed):
VERSION_SUFFIX=max2 scripts/build-patched-iso.sh
```

Verify what a build will be branded as:

```bash
VERSION_SUFFIX="$(cat patches/lab-pod-density.version)" bash scripts/version debug | grep '^VERSION='
# VERSION="v1.9.1-max1"
```

---

## 2. Re-applying the patch to a new release (1.9.2, 1.10.0, …)

```bash
git fetch --all --tags --force
scripts/rebase-pod-density.sh v1.9.2      # branches from the tag + applies feature & branding patches
```

The rebase script applies `patches/lab-pod-density.patch` (feature) then
`patches/lab-release-branding.patch` (the `VERSION_SUFFIX` branding).

The patch is small and installer-scoped, so a release bump is usually a clean
`git am`. If upstream refactored the touched files, `git am` stops; reconcile
these hunks (in order of how often upstream moves them):

1. `pkg/installer/config/config.go` — look for the `Install` struct,
   `GetKubeletArgs`, and the networking-validation function.
2. `pkg/installer/console/install_panels.go` — the management-interface /
   create-config panels and the automatic-install goroutine.
3. `pkg/installer/console/validator.go` — `validateInstallConfig`.
4. `pkg/installer/config/templates/rke2-90-harvester-server.yaml` — check the
   template still has the `kube-controller-manager-arg` / `kubelet-arg` blocks.
5. `constant.go`, `pod_density_test.go` — usually trivial.

After resolving: `git add -A && git am --continue`. Then build (next section)
and re-run the unit tests + the live verification.

---

## 3. Building a patched ISO

Run in the Harvester build environment (we use an openSUSE Tumbleweed build
VM). One command after the branch is ready:

```bash
scripts/build-patched-iso.sh          # builds from the checked-out branch
```

### Build-environment prerequisites (NOT part of the feature — these are about
the offline / privileged-container build host):

- **CPU**: the build VM must expose at least **x86-64-v2** (`cpu=host`), because
  `bci-base:16.0` glibc requires it. A `kvm64` guest fails mid-build.
- **Disk**: point Docker `data-root` and the build workspace at the large disk
  (we used `/home`). The ISO is ~8.5G; give it room + swap.
- **TTY**: set `CI=1` so `mk-build-iso` drops `-it` from `docker run`.
- **gen-version-env**: run it before the build (the build container has no
  `.git`, so version vars must be exported).
- **`scripts/prepare-addons-charts`**: the upstream chart-migration source
  moved; point it at `oci://registry.suse.com/rancher/catalog` (otherwise the
  addons-charts step fails).
- **`scripts/lib/http` (`get_url`)**: inside the `--privileged` build container,
  `curl -o <bundle>` hits `EACCES`; change it to `curl` to a temp file then
  `mv` into the bundle dir.
- **Component images**: the build tags images with the build version. Either let
  it build them, or pre-pull the matching `rancher/harvester`,
  `harvester-webhook`, `harvester-upgrade`, `harvester-cluster-repo` and
  retag to the build tag, then `USE_LOCAL_IMAGES=<tag>`.

> The two **source-level** build fixes (`scripts/prepare-addons-charts`,
> `scripts/lib/http`) are host/offline workarounds, kept out of the feature
> patch so the feature stays clean and upstreamable. They are captured in
> **`patches/build-env.patch`** and `scripts/build-patched-iso.sh` applies it
> automatically (idempotently). You do not edit those files by hand.

---

## 4. Unattended (cmdline) install recipe

We inject everything through the ISO's grub
(`/boot/grub2/harvester.cfg` → `set extra_iso_cmdline='…'`), rebuilt with
`xorriso … -boot_image any replay` (plain in-place commit breaks EFI boot).

Required params for `mode=create` (each was learned from a validation error):

```
harvester.scheme_version=1
harvester.install.automatic=true
harvester.install.mode=create
harvester.install.skipchecks=true
harvester.install.device=/dev/vda
harvester.install.iso_url=local          # MUST be literal "local" (use booted ISO)
harvester.install.management_interface.method=dhcp
harvester.install.management_interface.interfaces=hwAddr:<MAC>
harvester.install.vip=<ip> harvester.install.vip_mode=static harvester.install.vip_cidr=<n>
harvester.install.cluster_dns=10.53.0.10  # see gotcha below; or omit
harvester.install.node_cidr_mask_size=22
harvester.install.max_pods=500
harvester.token=<token>
harvester.os.hostname=<name>
harvester.os.dns_nameservers=<ip>         # repeat for a list (static needs DNS)
harvester.os.password=<sha512crypt hash>  # single-quote the whole cmdline so grub keeps "$"
```

### Install gotchas (hard-won)

- **`method=dhcp` is required for automatic installs.** In automatic mode the
  installer only brings up the management network on the *live* host when
  `method=dhcp` (`install_panels.go`, the `applyNetworks` call is gated on
  DHCP). With `static`, the live host has no default route and the bootstrap's
  temporary RKE2 fatals with *"Node address auto-detection requires default
  route"*. So serve DHCP (with a **router option**) on the install network and
  use fixed leases by MAC for deterministic IPs.
- **`cluster_dns` is the in-cluster DNS SERVER IP (kubelet resolver), NOT an
  upstream forwarder.** Setting it to a public IP (e.g. `8.8.8.8`) breaks
  in-cluster service DNS and stalls the Harvester chart bootstrap. Use the
  coredns ClusterIP (`10.53.0.10`) or omit it.
- **`iso_url=local`** is a magic value in `harv-install` meaning "install from
  the booted ISO" (skips the URL check, mounts the `COS_LIVE` device). Empty or
  any other value fails.
- **Boot order**: after install, detach the ISO / boot from disk first, or the
  VM reboots into the ISO and re-runs the `automatic` install in a loop.
- **Power off after install (avoids the loop entirely).** Add
  `cos.install.power_off=true` to the cmdline. `cos-installer-shutdown` greps
  `/proc/cmdline` for that literal and runs `poweroff -f` instead of rebooting.
  You then detach the ISO and start the VM to boot the installed disk.
- **`qm set --boot` needs a full stop/start, NOT `qm reset`.** A `reset` keeps
  the *running* boot order (the change is only pending). Use `qm stop` +
  `qm start` for the ISO (or disk) to actually boot first. Symptom of getting
  this wrong: the installed OS comes back (SSH works, uptime = time since
  reset) and the installer never runs.
- **Install duration**: ~60–75 min on a small VM (4 vCPU). The installer builds
  3 cOS states (active/passive/recovery), each doing a full RKE2 image preload.
  This is normal, not a hang/loop.

---

## 5. Full Harvester UI bootstrap (SOLVED via branded build)

Earlier custom builds hit:

```
no chart version found for harvester-0.0.0-HEAD-<version>
```

**Root cause.** The installer renders the `harvester`/`harvester-crd`
`ManagedChart` with `version: {{ .HarvesterChartVersion }}` (a build-time ldflag
== `CHART_VERSION` from `scripts/version`). Fleet installs that exact chart
version from the bundled `harvester-cluster-repo` image. If you reuse the stock
`harvester-cluster-repo` image (charts versioned `1.9.1`) while the installer
asks for `0.0.0-HEAD-<sha>`, the versions diverge and the chart never installs
(`harvester-system` stays empty).

**Fix (this is what the branded build does).** Make the version deterministic so
the installer and the bundled charts agree, and build the cluster-repo from
source so its charts carry that version:

1. Build with `VERSION_SUFFIX` set (see §1b). `gen-version-env` then writes a
   deterministic `scripts/.version_env` (`CHART_VERSION=1.9.1-max1`) that BOTH
   the installer stage and `prepare-harvester-charts`/`patch-harvester` source,
   so `HarvesterChartVersion == bundled chart version == 1.9.1-max1`.
2. Do **not** reuse a stock `harvester-cluster-repo`. `make build-iso` builds it
   from source (`package/harvester-repo`) with the stamped chart version.
3. Retag the stock runtime images (`rancher/harvester`,
   `rancher/harvester-webhook`, `rancher/harvester-upgrade`) to `IMAGE_PUSH_TAG`
   (`v1.9.1-max1`) and set `USE_LOCAL_IMAGES=v1.9.1-max1` — the patch is
   installer-only, so the runtime images are functionally stock `v1.9.1`.

Verified on a fresh install: `harvester-cluster-repo:v1.9.1-max1` serves
`harvester-1.9.1-max1.tgz`; the `ManagedChart` requests `1.9.1-max1`; they match
and `harvester-system` + `longhorn-system` + KubeVirt all deploy.

```bash
# on the build host, from the tooling branch:
for i in harvester harvester-webhook harvester-upgrade; do
  docker tag rancher/$i:v1.9.1 rancher/$i:v1.9.1-max1
done
VERSION_SUFFIX=max1 USE_LOCAL_IMAGES=v1.9.1-max1 CI=1 make build-iso
```

### Runtime resource requirements (important for the lab)

A single-node Harvester runs the FULL stack (RKE2 + Rancher + Fleet + Harvester
+ KubeVirt + Longhorn + monitoring). It needs **>= 8 vCPU and >= 16 GiB RAM**
(Harvester's own minimum). A 4 vCPU / 6 GiB VM boots RKE2 fine and even deploys
the charts, but then thrashes: `Insufficient cpu` / `OutOfcpu`, OOM, pods stuck
`Unknown`/`Pending`. The installer-layer patch (`/22`, `max_pods=500`) is
proven on a 4c/6G single node; only the full UI needs the bigger VM. Plan
~16 GiB/node for any multi-node cross-node test.

---

## 6. Verification (on an installed node)

```bash
K=/var/lib/rancher/rke2/bin/kubectl
sudo KUBECONFIG=/etc/rancher/rke2/rke2.yaml $K get node <node> -o jsonpath='{.spec.podCIDR}{"\n"}'
# expect .../22
sudo KUBECONFIG=/etc/rancher/rke2/rke2.yaml $K get node <node> -o jsonpath='{.status.allocatable.pods}{"\n"}'
# expect 500
sudo KUBECONFIG=/etc/rancher/rke2/rke2.yaml $K get --raw /api/v1/nodes/<node>/proxy/configz | tr ',' '\n' | grep -i maxPods
# expect "maxPods":500
# rendered config the patch produced:
sudo grep -rhE "node-cidr-mask-size-ipv4|max-pods" /etc/rancher/rke2/config.yaml.d/
```

Capacity sanity: a `/22` yields 1024 addresses (≈1008 usable), comfortably ≥ 500
pods. Keep `max_pods ≤ 2^(32-mask) - 16`.
