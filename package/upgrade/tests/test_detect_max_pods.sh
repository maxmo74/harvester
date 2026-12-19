#!/usr/bin/env bash
# Isolate the upgrade function: never source the host upgrade entry point.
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
  local before
  before=$(sha256sum "$dir"/*.yaml)
  if set_max_pods --check || set_max_pods; then echo "expected rejection: $1" >&2; exit 1; fi
  [[ $(sha256sum "$dir"/*.yaml) == "$before" ]]
}
set_max_pods --check
[[ ! -e $o ]]
set_max_pods
set_max_pods
grep -Fxq 'kubelet-arg+:' "$o"
grep -q 'max-pods=200' "$o"
for n in 200 500 1000 2000; do
  fixture "$a" "$n"
  fixture "$s" "$n"
  printf 'kubelet-arg:\n- "max-pods=200"\n' > "$o"
  set_max_pods --check
  [[ -e $o ]]
  set_max_pods
  set_max_pods
  [[ $MAX_PODS == "$n" && ! -e $o ]]
  grep -q 'node-labels=zone=test' "$a"
done
for n in 110 150; do
  fixture "$a" "$n"
  fixture "$s" "$n"
  set_max_pods
  [[ $MAX_PODS == "$n" ]]
  printf 'kubelet-arg:\n- "max-pods=200"\n' > "$o"
  reject legacy-conflict
  rm "$o"
done
fixture "$a" 500
reject conflict
printf 'kube-controller-manager-arg:\n- "node-cidr-mask-size-ipv4=22"\n' > "$s"
printf 'kubelet-arg+: ["cpu-manager-policy=static"]\n' > "$dir/99-cpu.yaml"
set_max_pods
[[ $MAX_PODS == 500 ]]
grep -q 'node-cidr-mask-size-ipv4=22' "$s"
fixture "$o" 200
reject custom-override
printf 'unrelated: preserve\n---\nkubelet-arg: ["max-pods=200"]\n' > "$o"
reject multi-document-override
printf 'kubelet-arg: [\n' > "$o"
reject malformed-override
rm "$o"
printf 'kubelet-arg+: ["max-pods=400"]\n' > "$dir/99-operator.yaml"
reject operator-override
printf 'kubelet-arg: ["node-labels=zone=test"]\n' > "$dir/99-operator.yaml"
reject list-replacement
rm "$dir/99-operator.yaml"
for n in 0 2001 bad; do fixture "$a" "$n"; reject "$n"; done
fixture "$a" 500
echo '- "max-pods=500"' >> "$a"
reject duplicate
fixture "$a" 500
printf '%s\n' '---' 'extra: true' >> "$a"
reject multi-document-agent
echo 'Upgrade pod-capacity checks passed'
