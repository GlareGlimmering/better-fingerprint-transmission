# BFT Core

BFT builds the managed runtime from the source in `kernel/`. The panel and
BFT Core share a repository and release workflow. Official upstream attribution
and licenses are included under `kernel/`.

## Build and verify

On Linux AMD64, from the BFT repository root:

```bash
bash scripts/verify-imported-kernels.sh
bash scripts/build-bft-core.sh build/bft-core-linux-amd64
build/bft-core-linux-amd64 version --json
```

The import check reconstructs both historical BFT runtime artifacts. The Core
build checks the source tree against its pin in `model/constant/hy2-pair.json`
and verifies the resulting digest and capability metadata. The upstream
candidate workflow can compare a new official upstream tag against that BFT
source tree. For conflicts, review the integrated tree in `kernel/` and submit
its BFT commit to the candidate workflow. Refresh the pin only after validation.

## Release and first upgrade

BFT releases starting with the first BFT Core TRC use
`bft-core-linux-amd64` and declare its name, commit, digest, upstream and
capabilities in `HY2-PAIR.json`. Earlier releases retain their original assets.
The installation path remains `/usr/local/h-ui/bin/hysteria-linux-amd64`.
The `h-ui.service` unit, configuration keys and on-disk state are compatible.

For the first transition to the `bft` command, download the
installer from the **specific target BFT release** and run it with
`--version <tag>`. This runs the target release's upgrade engine. After success, the installer switches the command link to `bft`. On an active standard installation the
upgrade engine performs paired preflight, snapshots the old state and replaces
both components in one maintenance window. Keep the reported recovery snapshot.
Subsequent explicit upgrades may use `sudo bft update <tag>`. The default
update channel remains Stable.

See the release workflow for active and stopped recovery, first installation,
TRC paired upgrade and UDP relay integration checks.
