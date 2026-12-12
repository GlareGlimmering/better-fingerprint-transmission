#!/usr/bin/env bash
# Sourced by test-systemd-recovery.sh in a disposable systemd VM.
exercise_trc_maintenance() {
  local helper="$artifacts/trc-maintenance" fixture_account baseline_pid boot_state
  systemctl enable "$unit"
  boot_state=$(systemctl is-enabled "$unit")
  baseline_pid=$(systemctl show -p MainPID --value "$unit")
  cp "$unitfile" "$root/old-unit"
  fixture_account=$(trc_fixture_account)

  local rollback_message="rollback successful: $old_version" health_message='target panel health:'
  if cmp -s "$live/bin/hysteria-linux-amd64" "$candidate_kernel"; then
    rollback_message="rollback successful; running previous version: $old_version"
    health_message='failed to start or pass health checks:'
  fi

  local -a corrupt update=("$helper" "$artifacts")
  local kernel_name=${candidate_kernel##*/}
  if [[ -n ${HUI_TRC_UPGRADER_TEST:-} ]]; then
    export HUI_TRC_ASSETS="$artifacts" HUI_TRC_BASELINE="$old_version"
    update=("$HUI_TRC_UPGRADER_TEST" -test.run '^TestTRCPairUpgradeOnDisposableSystemd$' -test.v)
  fi
  mkdir "$root/incorrect-assets"
  cp "$artifacts"/{h-ui-linux-amd64,HY2-PAIR.json,SHA256SUMS} "$candidate_kernel" "$root/incorrect-assets/"
  printf 'invalid' >>"$root/incorrect-assets/$kernel_name"
  if [[ -n ${HUI_TRC_UPGRADER_TEST:-} ]]; then
    corrupt=(env HUI_TRC_CORRUPT_ASSETS="$root/incorrect-assets" "${update[@]}")
  else
    corrupt=("$helper" "$root/incorrect-assets")
  fi
  if "${corrupt[@]}" >"$root/preflight.log" 2>&1; then
    echo "expected changed kernel digest to be rejected" >&2
    return 1
  fi
  grep -Fq "SHA256 mismatch for $kernel_name" "$root/preflight.log"
  [[ $(systemctl show -p MainPID --value "$unit") == "$baseline_pid" ]]

  # Put the candidate on the wrong HTTP port for one start. The real systemd
  # unit and candidate run, but the required panel health check must fail.
  mkdir "$root/wrappers"
  cat >"$root/wrappers/systemctl" <<'SH'
#!/usr/bin/env bash
if [[ $1 == start && ${2:-} == h-ui.service && -f $HUI_TRC_FIXTURE/fail-next-start ]]; then
  rm "$HUI_TRC_FIXTURE/fail-next-start" || exit 2
  directory=/run/systemd/system/h-ui.service.d
  mkdir -p "$directory" || exit 2
  dropin=$directory/98-hui-fixture-port.conf
  trap 'rm -f "$dropin"; /usr/bin/systemctl daemon-reload' EXIT
  printf '[Service]\nExecStart=\nExecStart=/usr/local/h-ui/h-ui -p 18001\n' >"$dropin" || exit 2
  /usr/bin/systemctl daemon-reload || exit 2
  /usr/bin/systemctl "$@" || exit 2
  for attempt in {1..30}; do
    if curl -fsS --max-time 1 http://127.0.0.1:18001/ >/dev/null 2>&1; then
      # Record a candidate-only database change to prove rollback restores it.
      python3 -c 'import sqlite3; db=sqlite3.connect("/usr/local/h-ui/data/h_ui.db"); db.execute("UPDATE account SET quota=2000000000 WHERE username=?", ("smokeuser",)); db.commit()' || exit 2
      touch "$HUI_TRC_FIXTURE/injected"
      exit 0
    fi
    sleep 1
  done
  exit 2
fi
exec /usr/bin/systemctl "$@"
SH
  chmod 0755 "$root/wrappers/systemctl"
  touch "$root/fail-next-start"
  if HUI_TRC_FIXTURE="$root" PATH="$root/wrappers:$PATH" "${update[@]}" >"$root/failed-trc.log" 2>&1; then
    echo "expected failure and rollback from failed candidate health" >&2
    return 1
  fi
  if [[ ! -f $root/injected ]] || ! grep -Fq "$health_message" "$root/failed-trc.log" ||
      ! grep -Fq "$rollback_message" "$root/failed-trc.log"; then
    tail -n 25 "$root/failed-trc.log"
    return 1
  fi
  cmp "$live/h-ui" "$artifacts/old-panel"
  cmp "$live/bin/hysteria-linux-amd64" "$artifacts/old-kernel"
  cmp "$unitfile" "$root/old-unit"
  [[ $(systemctl is-enabled "$unit") == "$boot_state" ]]
  [[ $(trc_fixture_account) == "$fixture_account" ]]
  if [[ $old_version == v1.0.3 || $old_version == v2.1.0 ]]; then
    [[ $(bft version) == "BFT version $old_version" ]]
    [[ ! -e /usr/local/bin/hui && ! -L /usr/local/bin/hui ]]
  elif [[ $old_product == BFT ]]; then
    [[ -L /usr/local/bin/hui && ! -e /usr/local/bin/bft && ! -L /usr/local/bin/bft ]]
  fi
  check_panel
  check_proxy "$artifacts/old-kernel"

  local kernel_inode=""
  if cmp -s "$live/bin/hysteria-linux-amd64" "$candidate_kernel"; then
    kernel_inode=$(stat -c '%d:%i' "$live/bin/hysteria-linux-amd64")
  fi
  "${update[@]}"
  if [[ $old_product == BFT ]]; then
    [[ $(bft version) == "$("$artifacts/h-ui-linux-amd64" version)" ]]
    [[ ! -e /usr/local/bin/hui && ! -L /usr/local/bin/hui ]]
  fi
  cmp "$live/h-ui" "$artifacts/h-ui-linux-amd64"
  cmp "$live/bin/hysteria-linux-amd64" "$candidate_kernel"
  if [[ -n $kernel_inode ]]; then
    [[ $(stat -c '%d:%i' "$live/bin/hysteria-linux-amd64") == "$kernel_inode" ]]
  fi
  cmp "$unitfile" "$root/old-unit"
  [[ $(systemctl is-enabled "$unit") == "$boot_state" ]]
  [[ $(trc_fixture_account) == "$fixture_account" ]]
  check_panel
  check_proxy "$candidate_kernel"
  echo "Verified pinned-asset rejection before stop, real health failure and rollback, and paired activation with authenticated HY2 traffic."
}

trc_fixture_account() {
  python3 - "$live/data/h_ui.db" <<'PYTHON'
import sqlite3
import sys

with sqlite3.connect(f"file:{sys.argv[1]}?mode=ro", uri=True) as db:
    assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
    row = db.execute(
        "SELECT id, username, con_pass, quota, outbound, upload_mbps, download_mbps FROM account WHERE username='smokeuser'"
    ).fetchone()
    assert row
    print(row)
PYTHON
}
