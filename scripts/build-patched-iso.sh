#!/usr/bin/env bash
# Build a patched Harvester ISO from the currently checked-out lab branch.
#
#   scripts/build-patched-iso.sh              # build from current branch
#   scripts/build-patched-iso.sh v1.9.2       # rebase patch onto v1.9.2 first, then build
#
# MUST be run in the Harvester build environment (openSUSE build VM). Read
# docs/lab-pod-density.md section 3 for the host prerequisites (cpu=host,
# docker data-root, CI=1, OCI chart fix, scripts/lib/http fix, component
# images). Those host/source workarounds are intentionally NOT in this script.
set -euo pipefail

TAG="${1:-}"
if [ -n "$TAG" ]; then
  "$(dirname "$0")/rebase-pod-density.sh" "$TAG"
fi

# Build-time environment (safe defaults; override as needed).
export CI="${CI:-1}"                              # drops -it from docker run
export USE_LOCAL_IMAGES="${USE_LOCAL_IMAGES:-}"   # set to a pre-staged image tag, or unset to build images
export DEBUG="${DEBUG:-1}"
# Fork branding: the patched release is branded <base-tag>-<revision>, e.g.
# v1.9.1-max1. The revision is the PATCH's own version (single source of truth:
# patches/lab-pod-density.version), NOT chosen per build and NOT tied to the base.
# Re-applying the same patch to a different base keeps the same revision; bump
# the file (max1 -> max2) only when the patch content changes (new feature/bugfix).
if [ -z "${VERSION_SUFFIX:-}" ]; then
  VERSION_SUFFIX="$(cat patches/lab-pod-density.version 2>/dev/null | tr -d '[:space:]')"
fi
export VERSION_SUFFIX="${VERSION_SUFFIX:-max1}"

# Build-environment fixes (restricted/privileged build hosts, e.g. groucho):
#   - scripts/prepare-addons-charts: pull charts from oci://registry.suse.com/rancher/catalog
#   - scripts/lib/http: curl->tmp then mv (avoids EACCES writing into the bundle dir)
# Applied idempotently: skipped if already present.
if [ -f patches/build-env.patch ]; then
  if git apply --check patches/build-env.patch 2>/dev/null; then
    git apply patches/build-env.patch && echo ">> applied build-env fixes (patches/build-env.patch)"
  else
    echo ">> build-env fixes already present (skipping patches/build-env.patch)"
  fi
fi

# Branded builds reuse the stock runtime images (the patch is installer-only).
# Retag rancher/{harvester,harvester-webhook,harvester-upgrade}:<base> to the
# branded tag and tell the build to use them locally. Only acts if the stock
# base images are present locally (pull them first: docker pull rancher/harvester:<base>).
BASE_TAG="$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^prime-//')"
BRANDED_TAG="${BASE_TAG}-${VERSION_SUFFIX}"
if [ -n "${BASE_TAG}" ] && docker image inspect "rancher/harvester:${BASE_TAG}" >/dev/null 2>&1; then
  for i in harvester harvester-webhook harvester-upgrade; do
    docker tag "rancher/$i:${BASE_TAG}" "rancher/$i:${BRANDED_TAG}" 2>/dev/null && echo ">> retagged rancher/$i:${BASE_TAG} -> ${BRANDED_TAG}"
  done
  export USE_LOCAL_IMAGES="${USE_LOCAL_IMAGES:-${BRANDED_TAG}}"
fi

echo ">> branch: $(git rev-parse --abbrev-ref HEAD) @ $(git rev-parse --short HEAD)"
echo ">> VERSION_SUFFIX=${VERSION_SUFFIX}  (release will be branded <base-tag>-${VERSION_SUFFIX})"
echo ">> exporting version env (build container has no .git)..."
./scripts/build-installer-env >/dev/null 2>&1 || true

echo ">> building installer + ISO (this is long: ~60-75 min)..."
make build-iso

echo
echo ">> done. ISO artifacts:"
ls -lah dist/artifacts/*.iso 2>/dev/null || echo "   (no ISO found under dist/artifacts/)"
echo
echo ">> Reminder: make the ISO boot unattended by injecting extra_iso_cmdline"
echo "   into /boot/grub2/harvester.cfg and rebuilding with xorriso -boot_image any replay."
echo "   See docs/lab-pod-density.md section 4."
