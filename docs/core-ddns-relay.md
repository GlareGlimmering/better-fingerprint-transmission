# Fixed UDP relay with a dynamic IPv4 peer

This Core candidate adds `udpRelayDNS: 1` to `version --json`. Verify that flag,
`udpRelayClientAddr: 1`, `udpRelay: 1`, and the pinned binary identity before
enabling the domain form. This document covers Core. Panel support is separate.

## Relay configuration

```yaml
outbounds:
  - name: exit-ddns
    type: udpRelay
    udpRelay:
      host: exit.example.test
      port: 51824
      clientAddr: 198.18.0.2:9000
userOutbounds:
  example-account: exit-ddns
```

Use a managed, stable logical IPv4 and port for the HY2 UDP request. Export only
that tuple as Local's target. The logical IP is never dialed. Keep the Local
WireGuard peer pointed at its local UDP listener. Keep the Exit public key pinned
on Local and the Relay source allowlist on Exit. The public UDP mapping must
remain stable. Core does not update DDNS or terminate WireGuard.

The domain form requires all three fields and forbids `addr`. Supply a DNS name
in ASCII (use A-labels for international names). The port is an integer from
1 to 65535. Existing fixed `addr: IPv4:port` and InnerBFT
`addr: 127.0.0.1:port` with `clientAddr` keep their previous validation.
For a first migration from an existing literal target, the old tuple can be
retained as the logical target only if its IP will never appear in DNS.
Otherwise allocate a separate synthetic tuple and update Local once.
Future DNS changes require neither a new export nor a configuration apply.

## Resolution and session behavior

Each enabled domain outbound resolves its absolute name through the Relay
system resolver on startup and every 20 seconds, with a 4-second timeout.
Use one distinct public A record. Multiple distinct addresses, an empty A
answer, NXDOMAIN, special-use ranges, private or local interface networks,
and the logical client IP are rejected. A blocked result clears the old peer
immediately. A lookup failure such as SERVFAIL permits the last validated IP
until 90 seconds after the last successful lookup. Failed attempts never
extend this lease. Reads and writes check expiry independently of polling.
A successful lookup of the same IP renews a valid lease without closing sessions.
A changed or withdrawn peer retires only that outbound's connected UDP sockets.
The next eligible datagram starts a fresh UDP session. In-flight packets can be
lost. TCP, other destinations and fallback routes remain unavailable.

The window starts at the Relay resolver. Stale positive answers from an upstream
cache are indistinguishable from a current answer. Choose a short DNS TTL and
verify the answer on the Relay. Use host egress filtering for provider-specific
management networks, public NAT hairpins and custom routes that are invisible
to the interface address check. Use a trusted resolver and retain WireGuard
peer verification. A public A record by itself cannot authenticate a receiver.

## Read-only status

Call `GET /udp-relays` on the private traffic statistics listener using the
existing Authorization secret. The endpoint is unavailable without a configured
secret. Expose it through an authenticated panel backend. Do not publish that
secret or the statistics listener to browsers.

The response is keyed by enabled domain outbound name. Each entry has `state`
and optional `ip`, `lastAttempt`, `lastSuccess`, `expiresAt` and `reason`.
Timestamps are RFC 3339 with fractional seconds. Only `ready` and `stale`
can forward. `pending`, `error`, `blocked`, `expired` and `stopped` cannot.
Status describes DNS eligibility. Check WireGuard handshake and data separately.
A missing or unreachable API means unknown status. Never infer that a fallback
route should be selected.

## Isolated acceptance

On Linux with unprivileged user, mount and network namespaces, WireGuard,
iproute2, nftables, util-linux, OpenSSL, curl, Python 3 and Bash, run from a
clean checkout with the pinned Go toolchain available.

```sh
bash scripts/build-bft-core.sh /tmp/bft-core-linux-amd64
bash kernel/scripts/test-ddns-relay.sh /tmp/bft-core-linux-amd64 \
  /path/to/hy2-client /path/to/wg /path/to/xray
```

The fixture has no default route. It replaces DNS only in the test namespace,
rotates the simulated Exit IP, recreates its WireGuard interface, requires a
new handshake and checks file contents. It exercises SERVFAIL through expiry,
loopback rebinding and recovery while checking a fixed relay, InnerBFT and
VLESS/TLS. The lab does not reproduce a provider's NAT, recursive DNS caches
or the panel upgrade path. For rollback, first revert domain entries and Local
profiles to known fixed destinations or disable the affected bindings. Then
restore the previously verified Core and panel pair.
