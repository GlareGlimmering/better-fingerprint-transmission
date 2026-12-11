#!/usr/bin/env bash
# Build and validate the pinned Linux AMD64 runtime from this repository.
set -euo pipefail
root=$(cd -- "$(dirname -- "$0")/.." && pwd)
pin="$root/model/constant/hy2-pair.json"
output=$(realpath -m -- "$1")
cd "$root"
readarray -t metadata < <(python3 - "$pin" <<'PY'
import json, sys
with open(sys.argv[1]) as stream:
    pin = json.load(stream)
for key in ("commit", "version", "upstreamTag", "upstreamCommit", "sha256"):
    print(pin[key])
PY
)
commit=${metadata[0]}
version=${metadata[1]}
upstream_tag=${metadata[2]}
upstream_commit=${metadata[3]}
sha256=${metadata[4]}
[[ "$commit" =~ ^[0-9a-f]{40}$ && "$upstream_commit" =~ ^[0-9a-f]{40}$ ]]
test "$(git rev-parse "$commit:kernel")" = "$(git rev-parse HEAD:kernel)"
test -z "$(git status --porcelain --untracked-files=all -- kernel)"
source=$(mktemp -d)
trap 'rm -rf -- "$source"' EXIT
git archive "${commit}:kernel" | tar -xf - -C "$source"
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 GOTOOLCHAIN=go1.26.0
mkdir -p "$(dirname "$output")"
module=github.com/apernet/hysteria/app/v2/cmd
(
  cd "$source"
  go build -buildvcs=false -trimpath \
    -ldflags="-X $module.appVersion=$version -X $module.appCommit=$commit -X $module.appUpstreamTag=$upstream_tag -X $module.appUpstreamCommit=$upstream_commit" \
    -o "$output" ./app
)
if [[ ${2:-} == --print-sha256 ]]; then
  sha256sum "$output"
else
  printf '%s  %s\n' "$sha256" "$output" | sha256sum --check
fi
"$output" version --json | python3 -c '
import json, sys
with open(sys.argv[1]) as stream:
    pin = json.load(stream)
actual = json.load(sys.stdin)
keys = ("version", "commit", "upstreamTag", "upstreamCommit",
        "accountConsistency", "accountBandwidth", "acmeDNSWorker", "udpRelay")
for optional in ("udpRelayClientAddr", "udpRelayDNS"):
    if optional in pin:
        keys += (optional,)
expected = {**{key: pin[key] for key in keys}, "product": "BFT Core", "os": "linux", "arch": "amd64"}
if "udpRelayClientAddr" in pin:
    expected["udpRelayClientAddr"] = pin["udpRelayClientAddr"]
if actual != expected:
    raise SystemExit(f"core build identity mismatch: {actual!r}")
' "$pin"
