#!/usr/bin/env bash
# Confirm historical releases are reproducible from the archived source trees.
set -euo pipefail
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 GOTOOLCHAIN=go1.26.0
module=github.com/apernet/hysteria/app/v2/cmd
while read -r snapshot original version digest; do
  mkdir "$work/$version"
  git archive "${snapshot}:kernel" | tar -xf - -C "$work/$version"
  (
    cd "$work/$version"
    go build -buildvcs=false -trimpath \
      -ldflags="-X $module.appVersion=$version -X $module.appCommit=$original" \
      -o "$work/$version.bin" ./app
  )
  printf '%s  %s\n' "$digest" "$work/$version.bin" | sha256sum --check
done <<'PINS'
f37430ee2408762430c6632d60a50e8d9161bea0 37c625faaacd68e835137695909cc1f4b84da9c5 v2.14.0-hui.2-dev 35eb09003de3026294f5f963474163d78600a3f12c546cbeab81dafe16f4baa9
434b01b24ced1b7f4a8d6c7039b9866be466245c 0735b069e63acf79d1fe3e90e24ae87b23bd81c1 v2.14.0-hui.3-dev af5a056968323cd6c88e046849fce03fc5ac883fc6bdadf840c99c2bb86f0e3a
PINS
