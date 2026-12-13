#!/usr/bin/env bash
# Linux/amd64, Docker with BuildKit, Git and Make. Never pushes images.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# -gt 0 ]]; then scripts/rebase-pod-density.sh "$1"; fi
[[ $(uname -sm) == 'Linux x86_64' ]] || { echo 'Use a Linux amd64 builder' >&2; exit 1; }
[[ -z $(git status --porcelain --untracked-files=no) ]] || { echo 'Commit tracked edits before building' >&2; exit 1; }
base=$(git describe --tags --abbrev=0 --match 'v[0-9]*')
VERSION_SUFFIX=$(<patches/lab-pod-density.version)
[[ $VERSION_SUFFIX =~ ^max[1-9][0-9]*$ ]] || exit 1
export VERSION_SUFFIX CI=1 USE_LOCAL_IMAGES="$base-$VERSION_SUFFIX"
release=$USE_LOCAL_IMAGES
make gen-version-env
for key in VERSION IMAGE_PUSH_TAG APP_VERSION; do grep -Fxq "$key=\"$release\"" scripts/.version_env; done
grep -Fxq "CHART_VERSION=\"${release#v}\"" scripts/.version_env
echo "Building $release from $(git rev-parse HEAD)"
for name in harvester harvester-webhook harvester-upgrade; do
  docker image inspect "rancher/$name:$base" >/dev/null 2>&1 || docker pull "rancher/$name:$base"
  if [[ $name != harvester-upgrade ]]; then docker tag "rancher/$name:$base" "rancher/$name:$release"; fi
done
make build-installer
# Reuse the matching release's dependencies and helper, not its upgrade script.
ctx=$(mktemp -d)
trap 'rm -rf "$ctx"' EXIT
cp bin/harvester-installer package/upgrade/upgrade_node.sh "$ctx/"
image=rancher/harvester-upgrade:$release
docker build -t "$image" --build-arg "BASE=$base" -f - "$ctx" <<'DOCKERFILE'
ARG BASE
FROM rancher/harvester-upgrade:${BASE}
COPY --chmod=0755 upgrade_node.sh harvester-installer /usr/local/bin/
DOCKERFILE
for file in upgrade_node.sh harvester-installer; do
  docker run --rm --entrypoint /usr/bin/cat "$image" "/usr/local/bin/$file" | cmp - "$ctx/$file"
done
docker run --rm -v "$PWD/package/upgrade:/check:ro" --entrypoint bash "$image" /check/tests/test_detect_max_pods.sh
make build-iso
iso="dist/artifacts/harvester-$release-amd64.iso"
test -s "$iso"
sha256sum "$iso" | tee "$iso.sha256"
