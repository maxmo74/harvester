#!/usr/bin/env bash
# Run from a source checkout with the project build image's Go, Helm, yq and jq.
set -euo pipefail
cd "$(dirname "$0")/.."
go test ./pkg/installer/config -run 'TestPodDensity|TestValidateClusterNetworking|TestEffectiveMaxPods|TestGetKubeletArgsUsesEffective|TestSuggestedNodeCIDR|TestHarvesterReservedResources|TestCalculateCPUReserved'
bash package/upgrade/tests/test_detect_max_pods.sh
for prefix in default 21 22 23 24; do
  args=()
  if [[ $prefix != default ]]; then args=(--set "promote.nodeCIDRMaskSize=$prefix"); fi
  script=$(helm template harvester deploy/charts/harvester --show-only templates/configmap.yaml "${args[@]}" |
    yq -r '.data."promote.sh" // ""' -)
  grep -q '90-harvester-server.yaml' <<< "$script"
  if [[ $prefix == default ]]; then
    if grep -q 'node-cidr-mask-size-ipv4' <<< "$script"; then exit 1; fi
  else
    grep -Fxq "  - \"node-cidr-mask-size-ipv4=$prefix\"" <<< "$script"
  fi
done
echo 'Promotion rendering passed (default and /21 through /24)'
