# Harvester pod-density build

Build branch: `lab/pod-density-tooling`. Review upstream-facing code on
[`feat/configurable-pod-density`](https://github.com/maxmo74/harvester/tree/feat/configurable-pod-density).
This branch contains the same implementation plus versioning, portable patches
and Docker build workarounds. The previous `max1` ISO does not contain the
promotion or upgrade changes. Do not use it for the three-node acceptance run.

```bash
git clone -b lab/pod-density-tooling https://github.com/maxmo74/harvester.git
cd harvester
scripts/build-patched-iso.sh
```

Use a dedicated Linux amd64 builder. See the [build and acceptance guide](docs/lab-pod-density.md)
and [design](enhancements/20261211-configurable-pod-density.md). The proposed
limits are configuration controls, not a performance or support guarantee.
