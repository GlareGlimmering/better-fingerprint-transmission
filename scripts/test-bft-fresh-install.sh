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
step=install
cleanup() {
  local result=$?
  if ((result != 0)); then
    printf 'Fresh-install check failed during %s (exit %s)\n' "$step" "$result" >&2
    systemctl show h-ui.service -p ActiveState -p SubState -p Result -p ExecMainCode -p ExecMainStatus >&2 || true
    # Never dump the installer log, which contains initial credentials.
    grep -E '^BFT installer:' "$log" >&2 || true
  fi
  rm -f "$log"
}
trap cleanup EXIT

wait_for_panel() {
  local html entry attempt
  local entry_pattern='src="(/assets/[A-Za-z0-9_.-]+\.js)"'
  for attempt in {1..40}; do
    if systemctl is-active --quiet h-ui.service &&
       html=$(command curl -fsS --max-time 2 http://127.0.0.1:8000/ 2>/dev/null) &&
       grep -Fq '<div id="app"></div>' <<<"$html" &&
       [[ "$html" =~ $entry_pattern ]]; then
      entry=${BASH_REMATCH[1]}
      if command curl -fsS --max-time 2 "http://127.0.0.1:8000$entry" >/dev/null 2>&1; then
        return 0
      fi
    fi
    sleep .25
  done
  return 1
}

options=()
if [[ ${BFT_TEST_LOCAL_EXIT:-0} == 1 ]]; then
  options+=(--with-local-exit)
fi
bash "$artifacts/install.sh" --version "$target" "${options[@]}" >"$log" 2>&1
grep -Fq 'BFT installed successfully' "$log"
step=installed-cli
[[ $(bft version) == "BFT version $target" ]]
[[ ! -e /usr/local/bin/hui && ! -L /usr/local/bin/hui ]]
wait_for_panel
boot_state=$(systemctl is-enabled h-ui.service)
step=end
bft end
[[ $(systemctl show -p ActiveState --value h-ui.service) == inactive ]]
step=start
bft start
wait_for_panel
pid=$(systemctl show -p MainPID --value h-ui.service)
step=restart
bft restart
wait_for_panel
new_pid=$(systemctl show -p MainPID --value h-ui.service)
[[ $pid != 0 && $new_pid != 0 && $pid != "$new_pid" ]]
[[ $(systemctl is-enabled h-ui.service) == "$boot_state" ]]
step=core-identity
cmp "$artifacts/bft-core-linux-amd64" /usr/local/h-ui/bin/hysteria-linux-amd64
/usr/local/h-ui/bin/hysteria-linux-amd64 version --json | python3 -c 'import json,sys; assert json.load(sys.stdin)["product"] == "BFT Core"'
step=first-transport
python3 scripts/test-first-transport.py "$log" /usr/local/h-ui/bin/hysteria-linux-amd64 "$2"
