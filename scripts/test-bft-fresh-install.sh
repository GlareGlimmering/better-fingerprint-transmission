#!/usr/bin/env bash
# Verify the actual installer with staged release assets on a disposable VM.
set -euo pipefail
[[ $EUID == 0 && ${HUI_DISPOSABLE_VM:-} == 1 && ${GITHUB_ACTIONS:-} == true ]]
[[ $(cat /proc/1/comm) == systemd && $RUNNER_ENVIRONMENT == github-hosted ]]
[[ ! -e /usr/local/h-ui && ! -e /etc/systemd/system/h-ui.service && ! -e /usr/local/bin/hui ]]
artifacts=$(realpath "$1")
chmod 0755 "$artifacts/h-ui-linux-amd64"
target=$("$artifacts/h-ui-linux-amd64" version)
target=${target#BFT version }
(
  cd "$artifacts"
  sha256sum --check SHA256SUMS
)
curl() {
  local url="${*: -1}" previous="" arg
  if [[ $url == https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/download/"$target"/* ]]; then
    for arg in "$@"; do
      if [[ $previous == --output ]]; then
        cp "$artifacts/${url##*/}" "$arg"
        return
      fi
      previous=$arg
    done
    return 1
  fi
  command curl "$@"
}
export -f curl
export artifacts target
log=$(mktemp)
trap 'rm -f "$log"' EXIT
# Installer credentials stay in the private temporary file.
bash "$artifacts/install.sh" --version "$target" >"$log" 2>&1
grep -Fq 'BFT installed successfully' "$log"
systemctl is-active --quiet h-ui.service
[[ $(hui version) == "BFT version $target" ]]
cmp "$artifacts/bft-core-linux-amd64" /usr/local/h-ui/bin/hysteria-linux-amd64
/usr/local/h-ui/bin/hysteria-linux-amd64 version --json | python3 -c 'import json,sys; assert json.load(sys.stdin)["product"] == "BFT Core"'
command curl -fsS http://127.0.0.1:8000/ | grep -F '<div id="app"></div>'
