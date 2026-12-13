#!/usr/bin/env bash
# Regression test for detect_max_pods / set_max_pods in upgrade_node.sh.
#
# These functions must preserve an operator-configured max-pods across an upgrade
# (the installer renders it into 90-harvester-{server,agent}.yaml), while never
# going below the default (legacy 110 -> 200 bump) or above the ceiling.
# See https://github.com/harvester/harvester/issues/5894.
#
# Run: bash package/upgrade/tests/test_detect_max_pods.sh
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SRC="$SCRIPT_DIR/../upgrade_node.sh"

if ! command -v yq >/dev/null 2>&1; then
  echo "SKIP: yq is required to run this test"
  exit 0
fi

# Load only the two functions under test, without executing upgrade_node.sh
# (whose top level sources lib.sh and performs host mutations).
eval "$(awk '/^detect_max_pods\(\) \{/{p=1} p{print} p&&/^\}/{p=0}' "$SRC")"
eval "$(awk '/^set_max_pods\(\) \{/{p=1} p{print} p&&/^\}/{p=0}' "$SRC")"

fail=0
run_case() {
  local desc="$1" expect="$2" server="$3" agent="$4"
  local HOST_DIR d
  HOST_DIR="$(mktemp -d)"
  d="$HOST_DIR/etc/rancher/rke2/config.yaml.d"
  mkdir -p "$d"
  [ -n "$server" ] && printf 'kubelet-arg:\n- "max-pods=%s"\n' "$server" > "$d/90-harvester-server.yaml"
  [ -n "$agent" ]  && printf 'kubelet-arg:\n- "max-pods=%s"\n' "$agent"  > "$d/90-harvester-agent.yaml"

  MAX_PODS=200
  MAX_PODS_CEILING=1000
  set_max_pods >/dev/null 2>&1
  local got
  got=$(sed -nE 's/.*max-pods=([0-9]+).*/\1/p' "$d/99-max-pods.yaml")
  rm -rf "$HOST_DIR"

  if [ "$got" = "$expect" ]; then
    echo "  PASS: $desc (${server:-none}/${agent:-none} -> $got)"
  else
    echo "  FAIL: $desc (${server:-none}/${agent:-none} -> got '$got', want '$expect')"
    fail=1
  fi
}

run_case "legacy 110 bumped to default"  200  110  110
run_case "below-default 150 bumped"      200  150  150
run_case "default stays"                 200  200  200
run_case "configured 500 preserved"      500  500  500
run_case "server/agent mismatch: high"   500  200  500
run_case "above ceiling clamped"         1000 1500 1500
run_case "no config -> default"          200  ""   ""

echo
if [ "$fail" -eq 0 ]; then echo "ALL PASS"; else echo "FAILURES"; fi
exit "$fail"
