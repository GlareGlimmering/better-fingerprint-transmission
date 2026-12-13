# Better Fingerprint Transmission

![Better Fingerprint Transmission](docs/images/bft.svg)

Better Fingerprint Transmission (BFT) is a Linux testbed for studying how observable network characteristics change as data traverses multiple servers. The panel manages transport settings, outbound routes, experiment accounts, and connection logs. Use it to reproduce a route, then compare captures from controlled observation points with a direct baseline. The testbed does not measure or guarantee fingerprint preservation on its own.

## BFT Local, Relay, and Exit

This repository is **BFT Relay**, the middle node in the three-part BFT system. The three components now have an initial stable release:

| Component | Role |
| --- | --- |
| [BFT Local](https://github.com/GlareGlimmering/bft-local) | Runs on the ImmortalWrt router and assigns selected devices to experiment routes. |
| **BFT Relay** | Runs on the intermediate Linux server. Its panel manages accounts, route bindings, transport settings, and logs. It forwards fixed UDP traffic to the configured BFT Exit endpoint. |
| [BFT Exit](https://github.com/GlareGlimmering/bft-exit) | Runs on the destination Linux server and manages the receiving endpoint and final egress. |

BFT Relay supports standard routes for existing clients and fixed UDP relays for WireGuard experiments. A fixed UDP relay is bound to its configured endpoint. If that endpoint is unavailable, its traffic stops without switching to a different route.

## Install the latest stable release

Use a dedicated Linux AMD64 host with systemd. BFT uses the existing service and data paths for in-place upgrades. On a fresh host, download and run the installer from the latest stable release.

```sh
curl -fsSL https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/latest/download/install.sh -o bft-install.sh &&
sudo bash bft-install.sh
```

Use `bft version` to verify the installed release. The panel listens on `http://127.0.0.1:8000`. Use an SSH local forward for initial access. See the [operations guide](docs/OPERATIONS.md) for commands, updates, and an experiment outline.

## Upgrade a standard BFT Relay installation

On a standard Linux AMD64 installation, upgrade to the fixed stable version and verify the result:

```sh
sudo bft update v2.1.0 &&
bft version
```

BFT Relay v2.1.0 pairs with the same BFT Core v1.3.0 binary as v2.0.0 and v1.0.3. When the installed Core passes the digest check, the upgrade replaces the panel and restarts its service if it was running. Active sessions may reconnect. Keep the reported recovery snapshot.

## Test the paired transport release

Relay `v2.1.1-trc.6` pairs with BFT Core `v1.5.0-trc.1`. It adds optional
same-host Exit setup, independent keys for new Peers and managed Exit
snapshots. Existing Peer keys stay unchanged until explicit rotation.
The first valid TLS save starts the transport on an uninitialized installation.
Verify the service status and a real transfer before putting it into use.

On a Linux AMD64 test host with systemd, use the target release installer
to install the verified pair or upgrade a standard BFT installation:

```sh
curl -fsSL https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/download/v2.1.1-trc.6/install.sh -o bft-trc-install.sh &&
sudo bash bft-trc-install.sh --version v2.1.1-trc.6 &&
bft version
```

Keep the recovery snapshot. If the installed Core differs, the installer
must verify the installed release pair before replacing both components.
Active connections may reconnect during the change.

- **Remote route.** In **Outbound Nodes → BFT Remote route**, enter the Exit
  IPv4 or DDNS domain with its UDP port. Bind a dedicated account, then
  copy the stable Local forwarding target. The remote Exit assigns the
  WireGuard peer's tunnel address. A DNS address change needs no Local
  reconfiguration. [DDNS behavior and recovery](docs/core-ddns-relay.md)
- **Local BFT Exit.** The **Local BFT Exit** tab manages peers when the
  independent Exit service is configured on Relay. Click **BFT Exit IP:Port**
  to copy the Local forwarding target. The peer card shows the assigned
  tunnel IPv4 and its device source addresses. See the [optional same-host
  setup](docs/OPERATIONS.md#optional-local-exit) for prerequisites and
  installation on builds that include the setup command.

Before stable promotion, verify a real WireGuard handshake and transfer on
both remote and local routes. For a DDNS route, repeat the transfer after
a controlled public address change with the same Local configuration.
Verify that DNS failure stops the affected route while an independent route
keeps working.

## Release channels

| Channel | Example | Intended use |
| --- | --- | --- |
| Stable | `v2.1.0` | Default updates and repeatable experiments |
| RC | `v2.0.1-rc.1` | Panel acceptance testing |
| TRC | `v2.1.1-trc.6` | Explicit installation of paired transport candidates |

Each release includes the panel, its paired transport runtime, an installer, a manifest, and SHA-256 checksums. See [BFT Core](docs/bft-core.md) for in-tree builds and the first upgrade to the renamed runtime asset. See [third-party notices](THIRD_PARTY_NOTICES.md) for component attribution and licensing.
