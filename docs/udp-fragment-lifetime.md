# UDP fragment lifetime and acceptance

Core v1.6.0-trc.3 keeps the existing HY2 wire layout. Both Core senders
advance a nonzero 16-bit packet ID only when fragmentation is required.
The server scopes the sequence to (QUIC connection, UDP SessionID), retaining it
across a local socket replacement. Different sessions may use the same number.
The Core client serializes concurrent sends. The external sing-box 1.12.25
client uses its own counter on uplink and can send fragmented packet ID zero.
The receiver accepts that ID.

## Limits

sing-quic v0.5.3 caches incomplete groups for ten seconds after receipt.
The sender reserves a block of 1024 IDs until 12 seconds after its last
allocation. The two-second allowance is a delay budget, not a guarantee
against arbitrary packet delay. The wire format cannot distinguish two
generations with the same session, ID, address, count and complementary
parts. Keep WireGuard authentication enabled.

On a fast wrap, Core drops the affected downlink datagram and keeps the session
open. The Core client returns an error. A session sustaining above roughly
5,375 fragmented datagrams/s can hit the guard (about 62 Mbps for 1452-byte
payloads). Unfragmented sends use no sequence slots. The connection also
limits new sequence creation when its table has 1024 more entries than live
sessions. Closed entries are reaped after the guard interval. Check
idExhausted during high-throughput acceptance.

The receiver keeps up to 16 pending groups and 64 KiB of partial payload
per session. A new fragmented arrival sweeps groups older than two seconds.
The owner releases idle state with the session. Conflicting headers or
different bytes at the same index invalidate the group. A small direct-mapped
cache suppresses recent duplicates on a best-effort basis. Local socket
replacement resets receive state. Neither side can remove network loss.

## Observability

GET /udp-fragments on the private traffic statistics API requires the existing
nonempty Authorization secret. Counters are process-wide since startup.
Uplink counts received complete datagrams, fragments, reassemblies, expired
groups discovered on subsequent arrivals, conflicts and evictions. Downlink
counts original datagrams admitted to the send path, fragmented groups,
submitted fragments, errors and ID exhaustion. maxFragmentPayload excludes
headers. sendMicros is cumulative submission time, including the initial
send attempt. It cannot measure QUIC queue residence or kernel socket drops.
For those, correlate with local socket statistics and packet captures.

## Retest

Run from kernel/ with Go 1.27.5. Run full and race integration suites
sequentially or in separate network namespaces because fixtures share ports.

```sh
go test -count=1 ./app/... ./core/... ./extras/...
go vet ./app/... ./core/... ./extras/...
go test -race -count=1 ./core/client ./core/server ./core/internal/frag ./core/internal/integration_tests ./extras/trafficlogger
```

For the separate network experiment use Linux WireGuard through sing-box
1.12.25 and a fixed UDP relay. Shape both directions to 80 ms each with
12 Mbps downlink and a 300-packet downlink queue. Compare matched WireGuard
receiver-index/counter pairs byte for byte before local authentication.
Record capture drops separately. Run two background downloads with four
364023-byte foreground requests, seeds 621 through 624, no injected loss.
Repeat with 5% downstream loss, seeds 501 through 503, three requests idle
and three loaded per seed, nine-second deadline, MTUs 1420 and 1344.
Check the complete file contents on each successful request.
