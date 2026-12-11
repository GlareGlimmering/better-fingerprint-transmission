#!/usr/bin/env bash
set -euo pipefail
# Self-isolate. Never change the host DNS, links, or firewall.
if [[ "$1" != --isolated ]]; then
  exec unshare -Urnm bash "$0" --isolated "$@"
fi
shift
[[ $(readlink /proc/self/ns/net) != "$(readlink /proc/1/ns/net)" ]]
[[ $(readlink /proc/self/ns/mnt) != "$(readlink /proc/1/ns/mnt)" ]]
mount --make-rprivate /
umask 077
core=$(realpath "$1")
client=$(realpath "$2")
wg=$(realpath "$3")
xray=$(realpath "$4")
work=$(mktemp -d)
pids=()
cleanup() {
  local result=$?
  if ((result)); then for log in core.log strict.log xray-in.log xray-out.log; do [[ ! -f "$log" ]] || tail -12 "$log" >&2; done; fi
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  for pid in "${pids[@]}"; do wait "$pid" 2>/dev/null || true; done
  rm -rf -- "$work"
}
trap cleanup EXIT
cd "$work"
ip link set lo up
newns() {
  unshare -n sleep 450 &
  ns=$!
  pids+=("$ns")
  for _ in {1..50}; do
    if [[ -e "/proc/$ns/ns/net" ]] && [[ "$(readlink "/proc/$ns/ns/net")" != "$(readlink /proc/self/ns/net)" ]]; then return; fi
    sleep .04
  done
  return 1
}
newns
localns=$ns
newns
wanns=$ns
local_cmd() { nsenter -t "$localns" -n "$@"; }
wan_cmd() { nsenter -t "$wanns" -n "$@"; }
local_cmd ip link set lo up
wan_cmd ip link set lo up
ip link add inbound type veth peer name uplink netns "$localns"
ip link add wanlink type veth peer name ext netns "$wanns"
ip addr add 10.96.0.2/24 dev inbound
local_cmd ip addr add 10.96.0.1/24 dev uplink
ip addr add 198.51.100.1/24 dev wanlink
wan_cmd ip addr add 198.51.100.2/24 dev ext
ip link set inbound up
local_cmd ip link set uplink up
ip link set wanlink up
wan_cmd ip link set ext up
sysctl -qw net.ipv4.ip_forward=1

abort_unless_log() {
  for _ in {1..70}; do grep -qs "$2" "$1" && return; sleep .05; done
  tail -12 "$1"
  return 1
}
ip link add wg-exit type wireguard
local_cmd ip link add wg-local type wireguard
ip addr add 10.97.0.2/24 dev wg-exit
local_cmd ip addr add 10.97.0.1/24 dev wg-local
ip link set wg-exit mtu 1380 up
local_cmd ip link set wg-local mtu 1380 up
"$wg" genkey > local.key
"$wg" genkey > exit.key
"$wg" set wg-exit private-key exit.key listen-port 51821 \
  peer "$("$wg" pubkey < local.key)" allowed-ips 10.97.0.1/32
local_cmd "$wg" set wg-local private-key local.key peer "$("$wg" pubkey < exit.key)" \
  allowed-ips 198.51.100.2/32 endpoint 127.0.0.1:51871
local_cmd ip route add 198.51.100.2/32 dev wg-local

# This isolated firewall models the intended co-located Exit policy.
# It is a test fixture and is separate from the production BFT Exit rules.
nft -f - <<'NFT'
table inet bft_test {
    counter wan_rejected {}
    counter loopback_allowed {}
    chain input {
        type filter hook input priority -10; policy accept;
        iifname "lo" ip daddr 127.0.0.1 udp dport 51821 counter name loopback_allowed accept
        udp dport 51821 counter name wan_rejected drop
    }
    chain forward {
        type filter hook forward priority -10; policy drop;
        iifname "wg-exit" oifname "wanlink" ip saddr 10.97.0.1 accept
        iifname "wanlink" oifname "wg-exit" ct state established,related accept
    }
}
table ip bft_test_nat {
    chain output {
        type nat hook postrouting priority srcnat; policy accept;
        iifname "wg-exit" oifname "wanlink" ip saddr 10.97.0.1 masquerade
    }
}
NFT

openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=relay.test \
  -addext subjectAltName=DNS:relay.test -keyout test.key -out test.crt >/dev/null 2>&1
cat > core.yaml <<'YAML'
listen: 10.96.0.2:16443
tls:
  cert: test.crt
  key: test.key
auth:
  type: userpass
  userpass:
    roam: roam-fixture
    fixed: fixed-fixture
    strict: strict-fixture
    ordinary: ordinary-fixture
trafficStats: {listen: "127.0.0.1:18999", secret: "lab-only"}
outbounds:
  - name: xray
    type: socks5
    socks5: {addr: "127.0.0.1:11082"}
  - name: localExit
    type: udpRelay
    udpRelay: {addr: "127.0.0.1:51821", clientAddr: "198.18.0.1:9000"}
  - name: dynamicExit
    type: udpRelay
    udpRelay: {host: "exit.example.test", port: 51824, clientAddr: "198.18.0.2:9000"}
  - name: fixedExit
    type: udpRelay
    udpRelay: {addr: "198.51.100.2:51825"}
userOutbounds:
  roam: dynamicExit
  fixed: fixedExit
  strict: localExit
  ordinary: xray
YAML
cat > strict.yaml <<'YAML'
server: 10.96.0.2:16443
auth: strict:strict-fixture
tls:
  sni: relay.test
  ca: test.crt
udpForwarding:
  - listen: 127.0.0.1:51871
    remote: 198.18.0.1:9000
YAML
cat > ordinary.yaml <<'YAML'
server: 10.96.0.2:16443
auth: ordinary:ordinary-fixture
tls:
  sni: relay.test
  ca: test.crt
socks5:
  listen: 127.0.0.1:11083
YAML
python3 - <<'PYXRAY'
import json
from pathlib import Path

uuid = "1bda85c0-5f91-4664-8b75-7758ef21c854"
server = {
    "log": {"access": str(Path("access.log").resolve()), "loglevel": "warning"},
    "inbounds": [{"listen": "198.51.100.2", "port": 17733, "protocol": "vless",
        "settings": {"decryption": "none", "clients": [{"id": uuid}]},
        "streamSettings": {"network": "raw", "security": "tls", "tlsSettings": {
            "certificates": [{"certificateFile": str(Path("test.crt").resolve()),
                              "keyFile": str(Path("test.key").resolve())}]}}}],
    "outbounds": [{"protocol": "freedom"}]
}
client = {
    "log": {"loglevel": "warning"},
    "inbounds": [{"listen": "127.0.0.1", "port": 11082, "protocol": "socks",
                  "settings": {"auth": "noauth", "udp": True}}],
    "outbounds": [{"protocol": "vless", "settings": {"vnext": [{"address": "198.51.100.2",
        "port": 17733, "users": [{"id": uuid, "encryption": "none"}]}]},
        "streamSettings": {"network": "raw", "security": "tls", "tlsSettings": {"serverName": "relay.test"}}}]
}
for filename, cfg in (("xray-in.json", server), ("xray-out.json", client)):
    Path(filename).write_text(json.dumps(cfg))
PYXRAY
mkdir web
printf 'same-host-exit-fixture\n' > web/check
nsenter -t "$wanns" -n python3 -m http.server 18880 --bind 198.51.100.2 --directory web > wan-http.log 2>&1 &
pids+=("$!")
nsenter -t "$wanns" -n "$xray" run -c xray-in.json > xray-in.log 2>&1 &
pids+=("$!")
env SSL_CERT_FILE="$PWD/test.crt" "$xray" run -c xray-out.json > xray-out.log 2>&1 &
pids+=("$!")
abort_unless_log xray-in.log started
abort_unless_log xray-out.log started
# Only routable inside these namespaces. No default route is installed.
a=11.22.33.41
b=11.22.33.42
for dst in "$a" "$b"; do ip route add "$dst/32" via 198.51.100.2; done
wan_cmd ip addr add "$a/32" dev ext
local_cmd ip link add wg-roam type wireguard
local_cmd ip addr add 10.99.0.1/24 dev wg-roam
local_cmd ip link set wg-roam mtu 1380 up
"$wg" genkey > roam.key
"$wg" genkey > remote.key
remote_peer() {
  wan_cmd ip link add wg-remote type wireguard
  wan_cmd ip addr add 10.99.0.2/24 dev wg-remote
  wan_cmd ip link set wg-remote mtu 1380 up
  wan_cmd "$wg" set wg-remote private-key remote.key listen-port 51824 peer "$("$wg" pubkey < roam.key)" allowed-ips 10.99.0.1/32
}
remote_peer
local_cmd "$wg" set wg-roam private-key roam.key peer "$("$wg" pubkey < remote.key)" allowed-ips 10.99.0.2/32 endpoint 127.0.0.1:51872 persistent-keepalive 5
nsenter -t "$wanns" -n python3 -m http.server 18881 --bind 0.0.0.0 --directory web > roam-http.log 2>&1 &
pids+=("$!")
nsenter -t "$wanns" -n python3 -u -c '
import socket
s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM)
s.bind(("198.51.100.2",51825))
while True:
 data,peer=s.recvfrom(4096)
 s.sendto(b"fixed:"+data,peer)' &
pids+=("$!")
printf 'nameserver 127.0.0.53\noptions timeout:1 attempts:1\n' > resolv.conf
mount --bind "$PWD/resolv.conf" /etc/resolv.conf
answer() { echo "$1" > answer.tmp; mv answer.tmp answer; }
answer "$a"
python3 -u - <<'DNS' > dns.log 2>&1 &
import socket, struct
from pathlib import Path
s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM)
s.bind(("127.0.0.53",53))
print("ready")
while True:
 data,peer=s.recvfrom(4096)
 end=data.index(b"\0",12)+5
 q=data[12:end]
 value=Path("answer").read_text().strip()
 if q!=b"\x04exit\x07example\x04test\0\0\1\0\1": value="NXDOMAIN"
 rcode={"SERVFAIL":2,"NXDOMAIN":3}.get(value,0)
 reply=data[:2]+struct.pack("!HHHHH",0x8180|rcode,1,int(not rcode),0,0)+q
 if not rcode: reply+=struct.pack("!HHHIH",0xc00c,1,1,1,4)+socket.inet_aton(value)
 s.sendto(reply,peer)
DNS
pids+=("$!")
abort_unless_log dns.log ready
sed -e 's/strict/roam/g' -e 's/51871/51872/' -e 's/198.18.0.1/198.18.0.2/' strict.yaml > roam.yaml
sed -e 's/strict/fixed/g' -e 's/51871/51873/' -e 's/198.18.0.1:9000/198.51.100.2:51825/' strict.yaml > fixed.yaml
nft -f - <<NFT
table inet watch {
 counter old_peer {}
 counter new_peer {}
 counter unexpected {}
 chain out {
  type filter hook output priority 0; policy accept;
  ip daddr $a udp dport 51824 counter name old_peer accept
  ip daddr $b udp dport 51824 counter name new_peer accept
  udp dport {51824,9000} counter name unexpected drop
 }
}
NFT
env HYSTERIA_DISABLE_UPDATE_CHECK=1 "$core" server -c core.yaml > core.log 2>&1 &
pids+=("$!")
core_pid=$!
abort_unless_log core.log 'server up and running'
for name in roam fixed; do
  nsenter -t "$localns" -n env HYSTERIA_DISABLE_UPDATE_CHECK=1 "$client" client -c "$name.yaml" > "$name.log" 2>&1 &
  pids+=("$!")
  abort_unless_log "$name.log" 'UDP forwarding listening'
done
nsenter -t "$localns" -n env HYSTERIA_DISABLE_UPDATE_CHECK=1 "$client" client -c strict.yaml > strict.log 2>&1 &
pids+=("$!")
abort_unless_log strict.log 'UDP forwarding listening'
nsenter -t "$localns" -n env HYSTERIA_DISABLE_UPDATE_CHECK=1 "$client" client -c ordinary.yaml > ordinary.log 2>&1 &
pids+=("$!")
abort_unless_log ordinary.log 'SOCKS5 server listening'
strict_fetch() { local_cmd curl --noproxy '*' -fsS --max-time 4 http://198.51.100.2:18880/check; }
ordinary_fetch() {
  local_cmd curl --noproxy '' -fsS --max-time 4 --socks5-hostname 127.0.0.1:11083 http://198.51.100.2:18880/check
}

cmp <(ordinary_fetch) web/check
grep -q 'accepted .*198.51.100.2:18880' access.log
cmp <(strict_fetch) web/check
local_cmd "$wg" show wg-local latest-handshakes | awk '$2 > 0 { ok=1 } END { exit !ok }'
"$wg" show wg-exit latest-handshakes | awk '$2 > 0 { ok=1 } END { exit !ok }'
echo 'same-host WireGuard handoff and ordinary Xray path transferred real TCP: passed'

api() { curl -fsS --noproxy '*' --max-time 2 -H 'Authorization: lab-only' "http://127.0.0.1:18999/$1"; }
state() {
  local end=$((SECONDS+$3)) status
  while (( SECONDS<end )); do
    status=$(api udp-relays)
    if python3 -c 'import json,sys
r=json.loads(sys.argv[1])["dynamicExit"]
sys.exit(not (r["state"]==sys.argv[2] and r.get("ip","")==sys.argv[3]))' "$status" "$1" "$2"; then
      echo "$status"; return
    fi
    sleep .35
  done
  echo "Expected $1 $2, got $status" >&2
  return 1
}
control() {
  kill -0 "$core_pid"
  cmp <(strict_fetch) web/check
  cmp <(ordinary_fetch) web/check
  local_cmd python3 - <<'PY'
import socket,os
s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM)
s.settimeout(2)
probe=os.urandom(16)
s.sendto(probe,("127.0.0.1",51873))
assert s.recv(128)==b"fixed:"+probe
PY
  echo 'fixed IPv4, InnerBFT and ordinary VLESS/TLS controls passed'
}
roam_fetch() { local_cmd curl --noproxy '*' -fsS --max-time 2 http://10.99.0.2:18881/check; }
transfer() {
  local end=$((SECONDS+$1))
  while (( SECONDS<end )); do
    if roam_fetch >received 2>/dev/null && cmp received web/check; then return 0; fi
    sleep .3
  done
  echo 'WireGuard transfer timed out' >&2; return 1
}
packets() { nft list counter inet watch "$1" | awk '/packets/{print $2}'; }
blocked() {
  local before
  before=$(packets new_peer)
  if roam_fetch >received 2>/dev/null; then echo 'unexpected fallback' >&2; return 1; fi
  test "$before" = "$(packets new_peer)"
  test "$(packets unexpected)" = 0
  control
}
handshake() { local_cmd "$wg" show wg-roam latest-handshakes | awk '{print $2}'; }
state ready "$a" 10
transfer 15
first=$(handshake)
(( first>0 ))
control
(( $(packets old_peer)>0 ))
echo 'WireGuard A handshake and file verified'
wan_cmd ip link del wg-remote
wan_cmd ip addr del "$a/32" dev ext
wan_cmd ip addr add "$b/32" dev ext
remote_peer
start=$SECONDS
answer "$b"
state ready "$b" 32
old=$(packets old_peer)
transfer $((120-SECONDS+start))
(( $(handshake)>first ))
(( $(packets new_peer)>0 ))
echo "WireGuard B fresh handshake and file verified in $((SECONDS-start))s"
control
answer SERVFAIL
state stale "$b" 30
transfer 6
echo 'temporary DNS failure kept validated peer'
state expired '' 95
blocked
echo 'cache expired, no forwarding'
answer "$b"
state ready "$b" 32
transfer 35
answer 127.0.0.1
state blocked '' 32
blocked
echo 'loopback rebinding blocked'
answer "$b"
state ready "$b" 32
transfer 35
control
test "$old" = "$(packets old_peer)"
test "$(packets unexpected)" = 0
api traffic | python3 -c 'import json,sys
m=json.load(sys.stdin)
for name in ["strict","fixed","roam","ordinary"]:
 assert min(m[name]["tx"],m[name]["rx"])>0, m
print("bidirectional counters:",m)'
echo 'recovered without restarting Core, no more datagrams to A, all controls passed'
