#!/usr/bin/env bash
# Run from a source checkout with the project build image's Go, Helm, yq and jq.
set -euo pipefail
cd "$(dirname "$0")/.."
# Match the Docker test stage without leaving generated files in the checkout.
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
go run ./cmd/addon-generator -generateTemplates -path "$work" >/dev/null
jq -n --arg src "$PWD/pkg/installer/config/templates/rancherd-22-addons.yaml" \
  --arg dest "$work/rancherd-22-addons.yaml" '{Replace:{($src):$dest}}' > "$work/overlay.json"
go test -count=1 -overlay "$work/overlay.json" ./pkg/installer/... ./scripts
bash package/upgrade/tests/test_detect_max_pods.sh
for prefix in default 21 22 23 24; do
  args=()
  if [[ $prefix != default ]]; then args=(--set "promote.nodeCIDRMaskSize=$prefix"); fi
  script=$(helm template harvester deploy/charts/harvester --show-only templates/configmap.yaml "${args[@]}" |
    yq -r '.data."promote.sh" // ""' -)
  grep -q '90-harvester-server.yaml' <<< "$script"
  grep -Fxq 'cluster-cidr: 10.52.0.0/16' <<< "$script"
  if [[ $prefix == default ]]; then
    if grep -q 'node-cidr-mask-size-ipv4' <<< "$script"; then exit 1; fi
  else
    grep -Fxq "  - \"node-cidr-mask-size-ipv4=$prefix\"" <<< "$script"
  fi
done
# Density settings must not replace the pod pool, service network or DNS on promotion.
script=$(helm template harvester deploy/charts/harvester --show-only templates/configmap.yaml \
  --set promote.clusterPodCIDR=10.96.0.0/16 --set promote.clusterServiceCIDR=10.97.0.0/16 \
  --set promote.clusterDNS=10.97.0.10 --set promote.nodeCIDRMaskSize=22 |
  yq -r '.data."promote.sh" // ""' -)
grep -Fxq 'cluster-cidr: 10.96.0.0/16' <<< "$script"
grep -Fxq 'service-cidr: 10.97.0.0/16' <<< "$script"
grep -Fxq 'cluster-dns: 10.97.0.10' <<< "$script"
grep -Fxq '  - "node-cidr-mask-size-ipv4=22"' <<< "$script"
cat > "$work/dual.yaml" <<'YAML'
promote:
  nodeCIDRMaskSize: 22
  clusterPodCIDR: 172.20.0.0/19,fdab:10::/60
  clusterServiceCIDR: 172.21.0.0/20,fdab:11::/114
  clusterDNS: 172.21.0.42,fdab:11::2a
YAML
script=$(helm template harvester deploy/charts/harvester --show-only templates/configmap.yaml -f "$work/dual.yaml" |
  yq -r '.data."promote.sh" // ""' -)
grep -Fxq 'cluster-cidr: 172.20.0.0/19,fdab:10::/60' <<< "$script"
grep -Fxq 'service-cidr: 172.21.0.0/20,fdab:11::/114' <<< "$script"
grep -Fxq 'cluster-dns: 172.21.0.42,fdab:11::2a' <<< "$script"
grep -Fxq '  - "node-cidr-mask-size-ipv4=22"' <<< "$script"
if grep -q 'node-cidr-mask-size-ipv6' <<< "$script"; then exit 1; fi
for prefix in 0 20 25 invalid; do
  if helm template harvester deploy/charts/harvester --set "promote.nodeCIDRMaskSize=$prefix" > /dev/null 2> "$work/error"; then
    echo "Unexpectedly accepted prefix $prefix" >&2
    exit 1
  fi
  grep -q 'promote.nodeCIDRMaskSize must be' "$work/error"
done
echo 'Promotion rendering passed (default, /21 through /24 and invalid inputs)'
