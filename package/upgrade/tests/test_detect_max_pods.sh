#!/usr/bin/env bash
# Run with Bash, mikefarah/yq v4 and jq. Never source the host upgrade entry point.
set -euo pipefail
src=$(dirname "$0")/../upgrade_node.sh
HOST_DIR=$(mktemp -d)
trap 'rm -rf "$HOST_DIR"' EXIT
awk '/^MAX_PODS(_CEILING)?=/{print} /^set_max_pods\(\) \{/,/^}/' "$src" > "$HOST_DIR/functions"
source "$HOST_DIR/functions"
dir=$HOST_DIR/etc/rancher/rke2/config.yaml.d
mkdir -p "$dir"
a=$dir/90-harvester-agent.yaml
s=$dir/90-harvester-server.yaml
o=$dir/99-max-pods.yaml
fixture() {
  printf 'kubelet-arg:\n- "max-pods=%s"\n- "node-labels=zone=test"\n' "$2" > "$1"
}
reject() {
  if set_max_pods; then echo "expected rejection: $1" >&2; exit 1; fi
}
set_max_pods
set_max_pods
grep -q 'max-pods=200' "$o"
for n in 110 150 200 500 1000; do
  MAX_PODS=200
  fixture "$a" "$n"
  fixture "$s" "$n"
  echo '# harvester: explicit max_pods' >> "$a"
  printf 'kubelet-arg:\n- "max-pods=200"\n' > "$o"
  set_max_pods
  [[ $MAX_PODS == "$n" && ! -e $o ]]
  grep -q 'node-labels=zone=test' "$a"
done
MAX_PODS=200
fixture "$a" 110
fixture "$s" 110
set_max_pods
for f in "$a" "$s"; do
  grep -q 'max-pods=200' "$f"
  grep -q 'node-labels=zone=test' "$f"
done
fixture "$a" 500
reject conflict
rm "$s"
set_max_pods
[[ $MAX_PODS == 500 ]]
fixture "$o" 200
reject custom-override
grep -q 'node-labels=zone=test' "$o"
rm "$o"
for n in 0 1001 bad; do fixture "$a" "$n"; reject "$n"; done
fixture "$a" 500
echo '- "max-pods=500"' >> "$a"
reject duplicate
echo 'Upgrade pod-capacity checks passed'
