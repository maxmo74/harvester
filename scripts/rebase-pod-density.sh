#!/usr/bin/env bash
# Re-apply the lab pod-density feature + fork branding onto a new upstream tag,
# producing a self-contained, buildable branch.
#
#   scripts/rebase-pod-density.sh v1.9.2
#
# Run this from the tooling branch (it has patches/ and scripts/). It creates
# lab/pod-density-<TAG> from <TAG>, applies the patches, then restores the
# tooling files so the new branch is buildable on its own.
set -euo pipefail

TAG="${1:?usage: rebase-pod-density.sh <upstream-tag, e.g. v1.9.2>}"
BRANCH="lab/pod-density-${TAG}"
START="$(git rev-parse --abbrev-ref HEAD)"
# Require a clean tree so the tag checkout below is safe.
git diff --quiet && git diff --cached --quiet || { echo "!! working tree not clean; commit or stash first"; exit 1; }
PATCHES=( patches/lab-pod-density.patch patches/lab-release-branding.patch )
TOOLING=( scripts docs patches )

# Ensure we have the tag locally.
if ! git rev-parse -q --verify "refs/tags/${TAG}" >/dev/null; then
  echo ">> fetching tags..."; git fetch --all --tags --force
fi
git rev-parse -q --verify "refs/tags/${TAG}" >/dev/null || { echo "!! tag ${TAG} not found"; exit 1; }

# Stage tooling files in a temp dir (they live on $START, not on <TAG>).
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
for p in "${PATCHES[@]}"; do
  [ -f "$p" ] || { echo "!! missing $p (run from the tooling branch)"; exit 1; }
done
for d in "${TOOLING[@]}"; do [ -d "$d" ] && cp -a "$d" "$TMP/"; done

git checkout -b "$BRANCH" "$TAG"

AM_ARGS=(); for p in "${PATCHES[@]}"; do AM_ARGS+=( "$TMP/patches/$(basename "$p")" ); done
if ! git am "${AM_ARGS[@]}"; then
  cat <<'EOF'
!! git am failed. If it is a real conflict (not a missing file), reconcile
   these files (most-likely to move first):
   1. pkg/installer/config/config.go            (Install struct, GetKubeletArgs, networking validation)
   2. pkg/installer/console/install_panels.go   (mgmt/create panels, automatic-install goroutine)
   3. pkg/installer/console/validator.go         (validateInstallConfig)
   4. pkg/installer/config/templates/rke2-90-harvester-server.yaml
   5. pkg/installer/console/constant.go, pkg/installer/config/pod_density_test.go
   Then: git add -A && git am --continue     Abort: git am --abort
EOF
  exit 1
fi

# Restore tooling (helper scripts, docs, patch files) onto the new branch.
for d in "${TOOLING[@]}"; do [ -d "$TMP/$d" ] && cp -a "$TMP/$d" .; done
git add -A
git commit -q -m "lab: tooling for ${TAG} (rebase/build scripts, docs, patches)" || true

echo ">> OK: branch ${BRANCH} ready (feature + branding + tooling)."
echo ">> next: VERSION_SUFFIX=maxN scripts/build-patched-iso.sh"
