#!/usr/bin/env bash
# Run only on a disposable Linux VM with real systemd.
set -euo pipefail
trap 'printf "Recovery check failed at line %s\n" "$LINENO" >&2' ERR

[[ $EUID == 0 && ${HUI_DISPOSABLE_VM:-} == 1 ]]
[[ $(cat /proc/1/comm) == systemd ]]
systemctl show --property=SystemState >/dev/null
[[ ${2:-} == active || ${2:-} == stopped || ${2:-} == migration || ${2:-} == trc ]]
case ${3:-stable} in
  stable) old_version=v1.0.0 ;;
  rc.1) old_version=v1.1.0-rc.1 ;;
  rc.3) old_version=v1.1.0-rc.3 ;;
  rc.4) old_version=v1.1.0-rc.4 ;;
  rc.7) old_version=v1.1.0-rc.7 ;;
  v2-stable) old_version=v2.0.1 ;;
  bft-stable) old_version=v1.0.0 ;;
  bft-v1.0.3) old_version=v1.0.3 ;;
  bft-v2.1.0) old_version=v2.1.0 ;;
  trc.1) old_version=v2.3.1-trc.1 ;;
  bft-trc) old_version=v1.0.1-trc.3 ;;
  *) echo "Unsupported recovery baseline: $3" >&2; exit 1 ;;
esac
artifacts=$(realpath "$1")
(cd "$artifacts" && sha256sum --check SHA256SUMS)
root=$(mktemp -d /var/tmp/hui-recovery.XXXXXX)
live=$root/live
unit=better-hy2-recovery-test.service
unitfile=/etc/systemd/system/$unit
if [[ $2 == migration || $2 == trc ]]; then
  [[ ${GITHUB_ACTIONS:-} == true ]]
  [[ ( $2 == migration && $old_version == v1.0.0 ) || ( $2 == trc && ( $old_version == v2.3.1-trc.1 || $old_version == v1.0.1-trc.3 || ${3:-} == bft-stable || ${3:-} == bft-v1.0.3 || ${3:-} == bft-v2.1.0 ) ) ]]
  live=/usr/local/h-ui
  unit=h-ui.service
  unitfile=/etc/systemd/system/$unit
  [[ ! -e $live && ! -e /var/lib/h-ui && ! -e /usr/local/bin/hui && ! -L /usr/local/bin/hui && ! -e /usr/local/bin/bft && ! -L /usr/local/bin/bft ]]
fi
if [[ -e $unitfile ]] || systemctl cat "$unit" >/dev/null 2>&1; then
  rmdir "$root"
  exit 1
fi
old_product='Better HY2'
if [[ ${3:-} == bft-* ]]; then old_product=BFT; fi
candidate_kernel="$artifacts/hysteria-linux-amd64"
if [[ -f $artifacts/bft-core-linux-amd64 ]]; then
  candidate_kernel="$artifacts/bft-core-linux-amd64"
fi
chmod 0755 "$candidate_kernel" "$artifacts/h-ui-linux-amd64"
client=
echo_server=
panel_origin=http://127.0.0.1:8000
panel_path=
if [[ $old_version == v1.1.0-rc.4 ]]; then panel_path=/panel; fi
cleanup() {
  local status=$?
  trap - EXIT
  if [[ -n $client ]]; then kill "$client" 2>/dev/null || true; fi
  if [[ -n $echo_server ]]; then kill "$echo_server" 2>/dev/null || true; fi
  if ((status != 0)); then
    systemctl status "$unit" --no-pager --lines=0 || true
    journalctl -u "$unit" -n 70 --no-pager || true
    for log in "$live/logs/h-ui.log" "$live/logs/hysteria2.log" "$root/client.log"; do
      if [[ -f $log ]]; then tail -n 30 "$log"; fi
    done
    printf 'Recovery test failed. Fixture preserved at %s for this job.\n' "$root" >&2
  fi
  systemctl stop "$unit" || true
  systemctl disable "$unit" 2>/dev/null || true
  rm -f "$unitfile"
  systemctl daemon-reload || true
  if ((status == 0)); then rm -rf -- "$root"; fi
  exit "$status"
}
trap cleanup EXIT

check_proxy() {
  local kernel=$1 i result
  HYSTERIA_DISABLE_UPDATE_CHECK=1 "$kernel" client -c "$root/client.yaml" >"$root/client.log" 2>&1 &
  client=$!
  result=1
  for ((i=0; i<40; i++)); do
    kill -0 "$client" || break
    if [[ $(curl -fsS --max-time 2 --noproxy '' --socks5-hostname 127.0.0.1:11080 \
      http://127.0.0.1:18080/probe 2>/dev/null) == recovery-fixture ]]; then
      result=0
      break
    fi
    sleep .25
  done
  kill "$client" 2>/dev/null || true
  wait "$client" 2>/dev/null || true
  client=
  return "$result"
}

check_panel() {
  local i
  for ((i=0; i<40; i++)); do
    if systemctl is-active --quiet "$unit" &&
       curl -fsS --max-time 2 "$panel_origin${panel_path:-/}" 2>/dev/null | grep -F 'id="app"' >/dev/null; then
      return
    fi
    sleep .25
  done
  return 1
}

install_pair() {
  local panel=$1 kernel=$2
  [[ $(systemctl show -p ActiveState --value "$unit") == inactive ]]
  install -m 0755 "$panel" "$live/h-ui"
  install -m 0755 "$kernel" "$live/bin/hysteria-linux-amd64"
}

restore() {
  local state=$1
  systemctl stop "$unit"
  if systemctl is-failed --quiet "$unit"; then systemctl reset-failed "$unit"; fi
  [[ $(systemctl show -p ActiveState --value "$unit") == inactive ]]
  (cd "$root/snapshot" && sha256sum --check "$root/snapshot.sha256")
  cp -a "$root/snapshot/live" "$root/restored"
  mv "$live" "$root/displaced"
  mv "$root/restored" "$live"
  cp -a "$root/snapshot/unit" "$unitfile"
  systemctl daemon-reload
  if [[ $state == active ]]; then systemctl enable "$unit"; else systemctl disable "$unit"; fi
  diff -r "$root/snapshot/live" "$live"
  cmp "$root/snapshot/unit" "$unitfile"
  [[ $(systemctl show -p ActiveState --value "$unit") == inactive ]]
  if [[ $state == active ]]; then systemctl start "$unit"; fi
}

mkdir -p "$live/bin" "$live/logs" "$live/export" "$root/http"
install -d -m 0750 /var/lib/h-ui /var/lib/h-ui/backups /var/lib/h-ui/xray /var/lib/h-ui/xray/certs
install -d -m 0755 /var/lib/hui
printf '%s\n' recovery-fixture >"$root/http/probe"
python3 -m http.server 18080 --bind 127.0.0.1 --directory "$root/http" >"$root/http.log" 2>&1 &
echo_server=$!
cat >"$root/client.yaml" <<'EOF'
server: 127.0.0.1:18443
lazy: true
auth: smokeuser.fixture-credential
tls:
  insecure: true
socks5:
  listen: 127.0.0.1:11080
EOF
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=localhost \
  -keyout "$root/key.pem" -out "$root/cert.pem" >"$root/openssl.log" 2>&1

if [[ $2 == migration || $2 == trc ]]; then
  (HUI_INSTALLER_TEST=1; source "$(dirname "$0")/../install.sh"; install_systemd_unit)
else
cat >"$unitfile" <<EOF
[Service]
Type=exec
WorkingDirectory=$live
Environment=HUI_DATA=$live/
Environment=GIN_MODE=release
Environment=HUI_NODE_ADDRESS=93.184.216.34
Environment=HYSTERIA_DISABLE_UPDATE_CHECK=1
ExecStart=$live/h-ui -p 8000
[Install]
WantedBy=multi-user.target
EOF
fi
systemctl daemon-reload
install_pair "$artifacts/old-panel" "$artifacts/old-kernel"
[[ $("$live/h-ui" version) == "$old_product version $old_version" ]]
(cd "$live" && HUI_DATA="$live/" ./h-ui reset >"$root/reset.log")
python3 - "$live/data/h_ui.db" "$root" "$panel_path" <<'PY'
import sqlite3
import sys

db, root, panel_path = sys.argv[1:]
config = f"""listen: 127.0.0.1:18443
tls:
  cert: {root}/cert.pem
  key: {root}/key.pem
auth:
  type: http
  http:
    url: http://127.0.0.1:8000{panel_path}/hui/hysteria2/auth
trafficStats:
  listen: 127.0.0.1:19090
  secret: fixture-stats-secret
"""
with sqlite3.connect(db) as conn:
    if panel_path:
        assert conn.execute("UPDATE config SET value=? WHERE key='H_UI_WEB_CONTEXT'", (panel_path,)).rowcount == 1
    assert conn.execute("UPDATE config SET value=? WHERE key='JWT_SECRET'", ("fixture-stats-secret",)).rowcount == 1
    assert conn.execute("UPDATE config SET value=? WHERE key='HYSTERIA2_CONFIG'", (config,)).rowcount == 1
    assert conn.execute("UPDATE config SET value='1' WHERE key='HYSTERIA2_ENABLE'").rowcount == 1
    conn.execute("UPDATE config SET value='93.184.216.34' WHERE key='SUBSCRIPTION_SERVER_ADDRESS_TEMPLATE'")
    conn.execute("INSERT INTO account(username, con_pass, quota, expire_time, outbound, upload, download) VALUES(?, ?, 1000000000, 253370736000000, 'DIRECT', 12345, 67890)",
                 ("smokeuser", "smokeuser.fixture-credential"))
    if "upload_mbps" in {c[1] for c in conn.execute("PRAGMA table_info(account)")}:
        conn.execute("UPDATE account SET upload_mbps=5,download_mbps=9 WHERE username='smokeuser'")
PY
systemctl start "$unit"
check_panel
check_proxy "$artifacts/old-kernel"
if [[ $2 == trc ]]; then
  if [[ ${3:-} == bft-v1.0.3 || ${3:-} == bft-v2.1.0 ]]; then
    ln -s "$live/h-ui" /usr/local/bin/bft
  elif [[ ${3:-} == bft-* ]]; then
    ln -s "$live/h-ui" /usr/local/bin/hui
  fi
  source "$(dirname "$0")/test-trc-maintenance.sh"
  exercise_trc_maintenance
  if [[ ${3:-} == bft-* ]]; then
    source "$(dirname "$0")/test-udp-relay.sh"
    exercise_udp_relay
  fi
  exit 0
fi
if [[ $2 == migration ]]; then
  source "$(dirname "$0")/test-cross-generation-migration.sh"
  exercise_cross_generation_migration
  exit 0
fi
if [[ $old_version == v1.1.0-rc.4 ]]; then
  python3 "$(dirname "$0")/test-auth-isolation.py" "$panel_origin$panel_path" legacy
fi
if [[ $old_version == v1.1.0-rc.3 ]]; then
  python3 "$(dirname "$0")/test-panel-admin-migration.py" "$live" "$root" legacy
fi
if [[ $2 == active ]]; then systemctl enable "$unit"; else systemctl disable "$unit"; fi
if [[ $2 == stopped ]]; then systemctl stop "$unit"; fi
[[ $(systemctl show -p ActiveState --value "$unit") == "$(if [[ $2 == active ]]; then echo active; else echo inactive; fi)" ]]
systemctl stop "$unit"
[[ $(systemctl show -p ActiveState --value "$unit") == inactive ]]

if [[ $old_version == v1.1.0-rc.3 ]]; then
  python3 "$(dirname "$0")/test-panel-admin-migration.py" "$live" "$root" snapshot
fi

# Model a stopped database with committed, uncheckpointed WAL data. The
# standalone writer exits without a SQLite close, leaving real sidecars.
python3 - "$live/data/h_ui.db" <<'PY'
import os
import sqlite3
import sys

conn = sqlite3.connect(sys.argv[1])
assert conn.execute("PRAGMA journal_mode=WAL").fetchone()[0] == "wal"
conn.execute("CREATE TABLE recovery_fixture (marker TEXT NOT NULL)")
conn.execute("INSERT INTO recovery_fixture VALUES ('committed-in-wal')")
conn.commit()
os._exit(0)
PY
test -s "$live/data/h_ui.db-wal"
test -s "$live/data/h_ui.db-shm"
mkdir "$root/snapshot"
cp -a "$live" "$root/snapshot/live"
cp -a "$unitfile" "$root/snapshot/unit"
(cd "$root/snapshot" && find live unit -type f -print0 | sort -z | xargs -0 sha256sum) >"$root/snapshot.sha256"
(cd "$root/snapshot" && sha256sum --check "$root/snapshot.sha256")
if cmp -s "$live/bin/hysteria-linux-amd64" "$candidate_kernel"; then
  [[ $(systemctl show -p ActiveState --value "$unit") == inactive ]]
  install -m 0755 "$artifacts/h-ui-linux-amd64" "$live/h-ui"
else
  install_pair "$artifacts/h-ui-linux-amd64" "$candidate_kernel"
fi
if [[ $old_version == v1.1.0-rc.4 ]]; then
  # The old callback assumed port 8000. The new panel can use a
  # different HTTP port while keeping the original public prefix and URL.
  sed -i '/^ExecStart=/s/-p 8000/-p 18001/' "$unitfile"
  panel_origin=http://127.0.0.1:18001
  systemctl daemon-reload
fi
systemctl start "$unit"
check_panel
if [[ $old_version == v1.1.0-rc.3 ]]; then
  python3 "$(dirname "$0")/test-panel-admin-migration.py" "$live" "$root" migrated
  (cd "$live" && HUI_DATA="$live/" ./h-ui reset >"$root/new-reset.log")
  python3 "$(dirname "$0")/test-panel-admin-migration.py" "$live" "$root" reset
fi
check_proxy "$candidate_kernel"
if [[ $old_version == v1.1.0-rc.4 ]]; then
  python3 "$(dirname "$0")/test-auth-isolation.py" "$panel_origin$panel_path" isolated
fi
python3 - "$live/data/h_ui.db" <<'PY'
import json
import sqlite3
import sys
import urllib.request

with sqlite3.connect(sys.argv[1]) as db:
    assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
    assert db.execute("SELECT marker FROM recovery_fixture").fetchone() == ("committed-in-wal",)
    account_id = db.execute("SELECT id FROM account WHERE username='smokeuser'").fetchone()[0]
    secret = db.execute("SELECT value FROM config WHERE key='HYSTERIA2_TRAFFIC_STATS_SECRET'").fetchone()[0]
for path in ("capabilities", "traffic/batch"):
    req = urllib.request.Request(f"http://127.0.0.1:19090/{path}", headers={"Authorization": secret})
    with urllib.request.urlopen(req, timeout=5) as response:
        result = json.load(response)
    if path == "capabilities":
        assert result == {"accountConsistency": 2, "accountBandwidth": 1}
    else:
        assert f"account:{account_id}" in result["users"]
PY

if [[ ${3:-} == bft-stable && $2 == active ]]; then
  if "$candidate_kernel" version --json | python3 -c 'import json, sys; sys.exit(json.load(sys.stdin).get("udpRelay", 0) != 1)'; then
    source "$(dirname "$0")/test-udp-relay.sh"
    exercise_udp_relay
  fi
fi

systemctl stop "$unit"
# Inject a real systemd start failure after the candidate has migrated SQLite.
printf '\n[Service]\nExecStartPost=/bin/false\n' >>"$unitfile"
systemctl daemon-reload
if systemctl start "$unit"; then
  echo "expected injected systemd failure" >&2
  exit 1
fi
restore "$2"
panel_origin=http://127.0.0.1:8000
[[ $("$live/h-ui" version) == "$old_product version $old_version" ]]
cmp "$live/bin/hysteria-linux-amd64" "$artifacts/old-kernel"
if [[ $2 == active ]]; then
  systemctl is-enabled --quiet "$unit"
else
  [[ $(systemctl show -p ActiveState --value "$unit") == inactive ]]
  [[ $(systemctl is-enabled "$unit" || true) == disabled ]]
  systemctl start "$unit"
fi
check_panel
check_proxy "$artifacts/old-kernel"
if [[ $old_version == v1.1.0-rc.3 ]]; then
  python3 "$(dirname "$0")/test-panel-admin-migration.py" "$live" "$root" restored
fi
python3 - "$live/data/h_ui.db" <<'PY'
import sqlite3
import sys

with sqlite3.connect(sys.argv[1]) as db:
    assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
    assert db.execute("SELECT marker FROM recovery_fixture").fetchone() == ("committed-in-wal",)
    assert db.execute("SELECT username FROM account WHERE username='smokeuser'").fetchone() == ("smokeuser",)
PY
if [[ $2 == stopped ]]; then
  systemctl stop "$unit"
  [[ $(systemctl show -p ActiveState --value "$unit") == inactive ]]
fi
echo "Verified real systemd, both binary pairs, SQLite/WAL, offline recovery and HY2 traffic ($2)."
