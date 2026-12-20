"""Disposable fresh-install smoke test. Never print generated credentials."""
from http.server import BaseHTTPRequestHandler, HTTPServer
from threading import Thread
import json
import os
from pathlib import Path
import re
import secrets
import subprocess
import sys
import tempfile
import time
import urllib.request

log, core, node = sys.argv[1:]
token = None
http = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def call(path, data=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    request = urllib.request.Request("http://127.0.0.1:8000/hui" + path,
                                     None if data is None else json.dumps(data).encode(), headers)
    with http.open(request, timeout=30) as response:
        result = json.load(response)
    assert result["code"] == 20000, (path, result["code"])
    return result["data"]


def apply(path, data):
    job = call(path, data)
    for _ in range(100):
        result = call("/config/applyHysteria2Config?id=" + job["id"])
        if result["state"] != "pending":
            assert result["state"] == "succeeded", path
            return
        time.sleep(.25)
    raise TimeoutError(path)


output = Path(log).read_text()
token = call("/auth/login", {
    key: re.search(rf"^BFT Login {label}: (.+)$", output, re.M)[1]
    for key, label in (("username", "Username"), ("pass", "Password"))
})["accessToken"]
saved = call("/config/getHysteria2Config")
assert not saved.get("listen") and not saved.get("trafficStats")

with tempfile.TemporaryDirectory() as directory:
    root = Path(directory)
    cert, key = str(root / "cert.pem"), str(root / "key.pem")
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                    "-subj", "/CN=relay.test", "-addext", "subjectAltName=DNS:relay.test",
                    "-keyout", key, "-out", cert], check=True, stderr=subprocess.DEVNULL)
    def upload(path, filename):
        boundary = secrets.token_hex(16)
        data = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="{filename}"\r\n'
                'Content-Type: application/octet-stream\r\n\r\n').encode()
        data += Path(path).read_bytes() + f"\r\n--{boundary}--\r\n".encode()
        req = urllib.request.Request("http://127.0.0.1:8000/hui/config/uploadCertFile", data,
                                     {"Authorization": "Bearer " + token,
                                      "Content-Type": "multipart/form-data; boundary=" + boundary})
        with http.open(req, timeout=10) as response:
            result = json.load(response)
        assert result["code"] == 20000, result.get("message")
        uploaded = Path(result["data"])
        assert uploaded.read_bytes() == Path(path).read_bytes()
        assert uploaded.stat().st_mode & 0o777 == 0o600
        return str(uploaded)

    cert, key = upload(cert, "server.crt"), upload(key, "server.key")
    # Use the actual simplified form with the empty API response.
    script = """
import {defaultHysteria2ServerConfig as form} from './frontend/src/api/config/types.ts';
import {buildHysteria2ConfigPayload as payload} from './frontend/src/views/hysteria/list/config-form.ts';
import {readFileSync} from 'node:fs';
const {cert,key,saved} = JSON.parse(readFileSync(0, 'utf8'));
Object.assign(form.tls, {cert,key});
console.log(JSON.stringify(payload(form, {}, 'tls', 'file', saved)));
"""
    body = subprocess.check_output([node, "--experimental-strip-types", "--input-type=module", "-e", script],
                                   input=json.dumps(dict(cert=cert, key=key, saved=saved)).encode())
    apply("/config/applyHysteria2Config", json.loads(body))
    config = call("/config/getHysteria2Config")
    assert config["listen"] == ":443" and config["trafficStats"]["listen"] == ":9999"
    password = secrets.token_hex(12)
    call("/account/saveAccount", {
        "username": "freshuser", "conPass": password, "quota": 1000000000, "deleted": 0,
        "expireTime": 253370736000000, "deviceNo": 2, "outbound": "DIRECT",
    })
    assert call("/monitor/monitorHysteria2")["running"]
    assert upload(cert, "server.crt") != cert and Path(cert).exists()
    assert upload(key, "server.key") != key and Path(key).exists()
    client = root / "client.yaml"
    client.write_text(json.dumps({
        "server": "127.0.0.1:443", "auth": "freshuser." + password,
        "tls": {"sni": "relay.test", "ca": cert}, "socks5": {"listen": "127.0.0.1:11080"},
    }))
    client.chmod(0o600)
    process = subprocess.Popen([core, "client", "-c", str(client)], stdout=subprocess.DEVNULL,
                               stderr=subprocess.DEVNULL, env={**os.environ, "HYSTERIA_DISABLE_UPDATE_CHECK": "1"})
    try:
        expected = secrets.token_bytes(65536)

        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                self.send_response(200)
                self.end_headers()
                self.wfile.write(expected)

        with HTTPServer(("127.0.0.1", 0), Handler) as server:
            Thread(target=server.serve_forever, daemon=True).start()
            try:
                for _ in range(20):
                    assert process.poll() is None, "Core client exited"
                    probe = subprocess.run(["curl", "-fs", "--max-time", "2", "--noproxy", "",
                                            "--socks5-hostname", "127.0.0.1:11080",
                                            f"http://127.0.0.1:{server.server_port}/"], stdout=subprocess.PIPE)
                    if not probe.returncode and probe.stdout == expected:
                        break
                    time.sleep(.25)
                else:
                    raise RuntimeError("fresh account transfer failed")
            finally:
                server.shutdown()
    finally:
        process.terminate()
        process.wait(timeout=5)
    if os.environ.get("BFT_TEST_LOCAL_EXIT") == "1":
        def run(*cmd, stdin=None):
            return subprocess.check_output(cmd, input=stdin, text=True).strip()

        assert call("/config/localExitPeers")["peers"] == []
        private = run("wg", "genkey")
        public = run("wg", "pubkey", stdin=private + "\n")
        apply("/config/localExitPeers", {"name": "Lab", "publicKey": public, "sources": ["192.168.50.140"]})
        inventory = call("/config/localExitPeers")
        peer, = inventory["peers"]
        setup = call("/config/localExitSetup", {"id": peer["id"]})["setup"]
        pub, address = setup.split(":")
        assert pub == run("wg", "show", "bft-ex-1", "public-key")
        assert address == peer["tunnelIPv4"]
        assert address + "/32" in run("wg", "show", "bft-ex-1", "allowed-ips")
        for filename in ["settings.json", "wireguard.key", "peers.json"]:
            assert (Path("/var/lib/bft-relay-exit") / filename).stat().st_mode & 0o777 == 0o600
        run("bft", "setup-local-exit")
        run("systemctl", "restart", "bft-relay-exit.service")
        assert call("/config/localExitSetup", {"id": peer["id"]})["setup"] == setup
        import ipaddress
        subnet = ipaddress.ip_interface(inventory["tunnel"]).network
        assert subnet.prefixlen == 24 and str(subnet) != "10.77.0.0/24"
        assert ipaddress.ip_address(address) in subnet
        second_key = run("wg", "pubkey", stdin=run("wg", "genkey") + "\n")
        apply("/config/localExitPeers", {"name":"Second","publicKey":second_key,"sources":[]})
        both = call("/config/localExitPeers")
        second = next(p for p in both["peers"] if p["id"] != peer["id"])
        assert second["tunnelIPv4"] != address and ipaddress.ip_address(second["tunnelIPv4"]) in subnet
        assert len(set(both["targets"].values())) == 2
        edited = next(str(ip) for ip in subnet.hosts() if str(ip) not in (address,second["tunnelIPv4"],inventory["tunnel"].split("/")[0]))
        apply("/config/localExitPeers", {"id":peer["id"],"name":"Lab","requestedIPv4":edited,"sources":["192.168.50.140"]})
        setup = pub + ":" + edited
        assert edited + "/32" in run("wg","show","bft-ex-1","allowed-ips")
        assert address + "/32" not in run("wg","show","bft-ex-1","allowed-ips")
        # Replace only the router public key, then exercise an ordinary edit.
        old_public = public
        private = run("wg", "genkey")
        public = run("wg", "pubkey", stdin=private + "\n")
        changes = {"id": peer["id"], "name": "Lab", "sources": ["192.168.50.140"]}
        apply("/config/localExitPeers", dict(changes, publicKey=public))
        assert public != old_public and run("wg", "show", "bft-ex-1", "peers") == public
        apply("/config/localExitPeers", dict(changes, name="Lab edited", publicKey=""))
        run("systemctl", "restart", "bft-relay-exit.service")
        assert run("wg", "show", "bft-ex-1", "peers") == public
        assert call("/config/localExitSetup", {"id": peer["id"]})["setup"] == setup
        after = call("/config/localExitPeers")
        assert after["targets"] == both["targets"] and after["tunnel"] == inventory["tunnel"]
        print("Local key replacement, ordinary edit and restart passed.")
        password = secrets.token_hex(12)
        call("/account/saveAccount", {
            "username": "freshpeer", "conPass": password, "quota": 1000000000, "deleted": 0,
            "expireTime": 253370736000000, "deviceNo": 1, "outbound": peer["id"],
        })
        client.write_text(json.dumps({
            "server": "127.0.0.1:443", "auth": "freshpeer." + password,
            "tls": {"sni": "relay.test", "ca": cert},
            "udpForwarding": [{"listen": "127.0.0.1:18503", "remote": inventory["targets"][peer["id"]]}],
        }))
        run("ip", "link", "add", "bft-lab-peer", "type", "wireguard")
        process = subprocess.Popen([core, "client", "-c", str(client)], stdout=subprocess.DEVNULL,
                                   stderr=subprocess.DEVNULL, env={**os.environ, "HYSTERIA_DISABLE_UPDATE_CHECK": "1"})
        try:
            time.sleep(1)
            run("wg", "set", "bft-lab-peer", "private-key", "/dev/stdin", "peer", pub,
                "endpoint", "127.0.0.1:18503", "persistent-keepalive", "1",
                "allowed-ips", "203.0.113.1/32", stdin=private + "\n")
            run("ip", "link", "set", "bft-lab-peer", "up")
            for _ in range(70):
                if int(run("wg", "show", "bft-lab-peer", "latest-handshakes").split()[-1]):
                    break
                time.sleep(.25)
            else:
                raise AssertionError("No WireGuard handshake via the paired Core")
            print("Local Exit: independent key, repeated setup, service restart and tunneled handshake passed.")
        finally:
            process.terminate()
            process.wait(timeout=5)
            run("ip", "link", "del", "bft-lab-peer")
    apply("/hysteria2/stop?async=1", {})
print("Fresh install: admin login, first TLS save, DIRECT account, verified TLS transfer and stop passed.")
