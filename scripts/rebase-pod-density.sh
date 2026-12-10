#!/usr/bin/env bash
# Re-apply the lab pod-density patch onto a new upstream release tag.
#
#   scripts/rebase-pod-density.sh v1.9.2
#
# Creates branch lab/pod-density-<TAG> from <TAG> and applies
# patches/lab-pod-density.patch with `git am`. On conflict it prints the
# known files to reconcile.
set -euo pipefail

TAG="${1:?usage: rebase-pod-density.sh <upstream-tag, e.g. v1.9.2>}"
BRANCH="lab/pod-density-${TAG}"
# Patches applied in order: upstreamable feature first, then fork branding.
PATCHES=(
  "patches/lab-pod-density.patch"
  "patches/lab-release-branding.patch"
)

# Make sure we have the tag locally (fetch from whichever remote has it).
if ! git rev-parse -q --verify "refs/tags/${TAG}" >/dev/null; then
  echo ">> fetching tags..."
  git fetch --all --tags --force
fi
git rev-parse -q --verify "refs/tags/${TAG}" >/dev/null \
  || { echo "!! tag ${TAG} not found"; exit 1; }
for p in "${PATCHES[@]}"; do
  [ -f "$p" ] || { echo "!! patch not found: $p"; exit 1; }
done

git checkout -b "$BRANCH" "$TAG"
if git am "${PATCHES[@]}"; then
  echo ">> OK: branch ${BRANCH} ready (all patches applied cleanly)."
  echo ">> next: VERSION_SUFFIX=maxN scripts/build-patched-iso.sh  (from this branch)"
  exit 0
fi

cat <<'EOF'
!! `git am` hit a conflict. Reconcile these files (most-likely to move first):
   1. pkg/installer/config/config.go            (Install struct, GetKubeletArgs, networking validation)
   2. pkg/installer/console/install_panels.go   (mgmt/create panels, automatic-install goroutine)
   3. pkg/installer/console/validator.go         (validateInstallConfig)
   4. pkg/installer/config/templates/rke2-90-harvester-server.yaml
   5. pkg/installer/console/constant.go, pkg/installer/config/pod_density_test.go

   Then:  git add -A && git am --continue
   Abort: git am --abort
EOF
exit 1
