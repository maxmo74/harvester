#!/usr/bin/env bash
# Apply only the feature, branding and builder fixes. Never copy whole scripts/ or docs/ trees.
set -euo pipefail
cd "$(dirname "$0")/.."
tag=${1:?provide a local upstream tag such as v1.9.1}
git rev-parse --verify "refs/tags/$tag^{commit}" >/dev/null
[[ -z $(git status --porcelain) ]] || { echo 'Start from a clean tooling checkout' >&2; exit 1; }
source_commit=$(git rev-parse HEAD)
files=(scripts/build-patched-iso.sh scripts/rebase-pod-density.sh README.lab.md docs/lab-pod-density.md patches/lab-pod-density.patch patches/lab-release-branding.patch patches/lab-pod-density.version patches/build-env.patch)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp patches/*.patch "$tmp/"
git checkout -b "lab/pod-density-$tag" "refs/tags/$tag"
git am "$tmp/lab-pod-density.patch" "$tmp/lab-release-branding.patch"
git apply --index "$tmp/build-env.patch"
git checkout "$source_commit" -- "${files[@]}"
git commit -m "Build branded pod-density images for $tag"
