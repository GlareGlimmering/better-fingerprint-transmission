# Sourced by the disposable systemd test after the candidate starts.
exercise_udp_relay() {
  python3 - "$root" "$panel_origin$panel_path" "$live" <<'PY'
import json
from pathlib import Path
import re
import sqlite3
import sys
import time
import urllib.request

root, origin, live = sys.argv[1:]
output = (Path(root) / "reset.log").read_text()
creds = {
    key: re.search(rf"^BFT Login {label}: (.+)$", output, re.M)[1]
    for key, label in (("username", "Username"), ("pass", "Password"))
}

def call(path, data=None, token=None, method=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(origin + "/hui" + path, None if data is None else json.dumps(data).encode(), headers, method=method)
    with urllib.request.urlopen(req, timeout=40) as response:
        if path == "/account/exportRelayClientProfile":
            assert response.headers.get("Cache-Control") == "no-store"
        reply = json.load(response)
    assert reply["code"] == 20000, f"{path} failed with application code {reply['code']}"
    return reply["data"]

token = call("/auth/login", creds)["accessToken"]
path = "/config/fixedUDPRelays"
def assert_inventory(relays):
    inventory = call(path, token=token)
    assert inventory["supported"] and inventory["relays"] == relays
    assert not inventory.get("legacyAdapterAccounts") and not inventory.get("legacyAdapterCheckFailed")

assert_inventory([])
relay = {"name": "FIXTURE_RELAY", "addr": "127.0.0.1:18501"}
def apply(data, method):
    job = call(path, data, token, method)
    for _ in range(120):
        result = call("/config/applyHysteria2Config?id=" + job["id"], token=token)
        if result["state"] != "pending":
            break
        time.sleep(0.5)
    assert result["state"] == "succeeded", result

temporary = {"name": "TEMP_RELAY", "addr": "127.0.0.1:18502"}
apply(temporary, "POST")
apply({"previousName": temporary["name"], **relay}, "PUT")
assert_inventory([relay])
apply(temporary, "POST")
apply({"name": temporary["name"]}, "DELETE")
assert_inventory([relay])
call("/account/saveAccount", {
    "username": "relay-fixture", "conPass": "udp-test", "quota": 1000000000,
    "expireTime": 253370736000000, "deviceNo": 2, "deleted": 0, "outbound": relay["name"],
}, token, "POST")
with sqlite3.connect(Path(live) / "data/h_ui.db") as db:
    account_id, = db.execute("SELECT id FROM account WHERE username = ?", ("relay-fixture",)).fetchone()

profile = call("/account/exportRelayClientProfile", {
    "accountId": account_id, "listenPort": 18503, "serverName": "relay.test",
}, token, "POST")
assert profile["inbounds"] == [{
    "type": "direct", "listen": "127.0.0.1", "listen_port": 18503, "network": "udp",
    "override_address": "127.0.0.1", "override_port": 18501,
}]
assert len(profile["outbounds"]) == 1
transport = profile["outbounds"][0]
assert transport["type"] == "hysteria2" and transport["network"] == "udp" and transport["server_port"] == 18443
assert transport["password"] == "relay-fixture.udp-test"
assert transport["tls"] == {"enabled": True, "server_name": "relay.test", "insecure": False}
print("Managed relay, account binding, and client profile confirmed through the authenticated panel API.")
PY
  check_panel
  check_proxy "$candidate_kernel"
  python3 - "$candidate_kernel" "$root" <<'PY'
import json
from pathlib import Path
import socket
import subprocess
import sys
import threading

kernel, root = sys.argv[1:]
with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as good, \
     socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as forbidden, \
     socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as probe:
    good.bind(("127.0.0.1", 18501))
    forbidden.bind(("127.0.0.1", 18502))
    client_config = Path(root) / "udp-client.json"
    client_config.write_text(json.dumps({
        "server": "127.0.0.1:18443",
        "auth": "relay-fixture.udp-test",
        "tls": {"insecure": True},
        "udpForwarding": [
            {"listen": "127.0.0.1:18503", "remote": "127.0.0.1:18501"},
            {"listen": "127.0.0.1:18504", "remote": "127.0.0.1:18502"},
        ],
    }))
    good.settimeout(12)
    def echo():
        try:
            data, origin = good.recvfrom(1024)
            good.sendto(data, origin)
        except OSError:
            pass

    thread = threading.Thread(target=echo, daemon=True)
    thread.start()
    with (Path(root) / "udp-client.log").open("w") as log:
        client = subprocess.Popen([kernel, "client", "-c", str(client_config)], stdout=log, stderr=log)
        try:
            probe.settimeout(0.4)
            for _ in range(20):
                assert client.poll() is None, (Path(root) / "udp-client.log").read_text()
                probe.sendto(b"fixed-relay-smoke", ("127.0.0.1", 18503))
                try:
                    reply = probe.recv(1024)
                except TimeoutError:
                    continue
                assert reply == b"fixed-relay-smoke"
                break
            else:
                raise AssertionError((Path(root) / "udp-client.log").read_text())
            forbidden.settimeout(1.5)
            probe.sendto(b"forbidden-target", ("127.0.0.1", 18504))
            try:
                forbidden.recv(1024)
            except TimeoutError:
                pass
            else:
                raise AssertionError("wrong endpoint received traffic")
            good.close()
            probe.sendto(b"fixed-endpoint-offline", ("127.0.0.1", 18503))
            try:
                probe.recv(1024)
            except TimeoutError:
                pass
            else:
                raise AssertionError("relay returned traffic after its fixed endpoint stopped")
            assert client.poll() is None
        finally:
            client.terminate()
            client.wait(timeout=10)
print("Panel-managed UDP relay passed real UDP traffic, denied the wrong port and stopped forwarding when its endpoint went offline.")
PY
  check_proxy "$candidate_kernel"
}
