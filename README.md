# Better Fingerprint Transmission

![Better Fingerprint Transmission](docs/images/bft.svg)

Better Fingerprint Transmission (BFT) is a Linux testbed for studying how observable network characteristics change as data traverses multiple servers. The panel manages transport settings, outbound routes, experiment accounts, and connection logs. Use it to reproduce a route, then compare captures from controlled observation points with a direct baseline. The testbed does not measure or guarantee fingerprint preservation on its own.

## BFT Local, Relay, and Exit

This repository is **BFT Relay**, the middle node in the three-part BFT system. The three components work together as follows:

| Component | Role |
| --- | --- |
| [BFT Local](https://github.com/GlareGlimmering/bft-local) | Runs on the ImmortalWrt router and assigns selected devices to experiment routes. |
| **BFT Relay** | Runs on the intermediate Linux server. Its panel manages accounts, route bindings, transport settings, and logs. It forwards fixed UDP traffic to the configured BFT Exit endpoint. |
| [BFT Exit](https://github.com/GlareGlimmering/bft-exit) | Runs on the destination Linux server and manages the receiving endpoint and final egress. |

BFT Relay supports standard routes for existing clients and fixed UDP relays for WireGuard experiments. A fixed UDP relay is bound to its configured endpoint. If that endpoint is unavailable, its traffic stops without switching to a different route.

## Test BFT Relay v3.0.1-rc.1 on a fresh server

[RC release and checksums](https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/tag/v3.0.1-rc.1) · [Stable installation](#install-the-latest-stable-release)

Use a dedicated Linux AMD64 host with systemd. This RC opens the new-account editor while route options load, clarifies the Local setup fields, and synchronizes local Exit interfaces with an explicitly configured host firewall set. It keeps the v3.0.0 Core.

For standard routes or a remote Exit, run:

```sh
curl -fsSL https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/download/v3.0.1-rc.1/install.sh -o bft-rc-install.sh &&
sudo bash bft-rc-install.sh --version v3.0.1-rc.1 &&
bft version
```

For **local Exit**, first complete the [network prerequisites](docs/OPERATIONS.md#optional-local-exit) and review [host forwarding](docs/OPERATIONS.md#host-forwarding-for-local-exit). Add `--with-local-exit` after the version in the command above. Save the initial credentials and follow the first-login steps below.

Check that `bft version` reports `v3.0.1-rc.1`. Add two Peers, check each route with real traffic, delete one Peer and restart the local Exit service during a test window. Verify the remaining Peer still transfers data in both directions.

## Stable baseline v3.0.0

[Stable release](https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/tag/v3.0.0) · [Operations](docs/OPERATIONS.md) · [Release assets and checksums](docs/OPERATIONS.md#verify-release-assets)

Relay v3.0.0 uses the same **BFT Core v1.5.0-trc.1** binary verified with Relay v2.1.1-trc.6. The Core version in the release manifest keeps its original identifier. The Relay release is stable.

### Choose a route

| Route | Where traffic exits | What to configure |
| --- | --- | --- |
| Standard | The selected outbound node | Keep existing client settings and bind an account to a node. |
| Remote BFT Exit | A separate Linux server | Enter its IPv4 address or DDNS name and public UDP port on Relay. For NAT, use the provider's mapped port. |
| Local BFT Exit | The Relay host | Enable the optional Exit service, add a Peer and bind a dedicated account. |

For a remote route, copy **Relay source IPv4** into the Peer on Exit. Enter the **Local forwarding target** in BFT Local. With DDNS this logical target stays fixed when the public IP changes. An invalid or expired destination stops the affected route. [DNS behavior and recovery](docs/core-ddns-relay.md)

For a local route, copy **Local forwarding target** and **BFT Exit configuration** from the Peer card into BFT Local. New Peers receive independent keys. Existing keys stay unchanged until explicitly rotated.

## Install the latest stable release

Use a dedicated Linux AMD64 host with systemd. For a same-host Exit, first follow the [network prerequisites](docs/OPERATIONS.md#optional-local-exit) and add `--with-local-exit` to the installer command on a fresh host.

```sh
curl -fsSL https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/latest/download/install.sh -o bft-install.sh &&
sudo bash bft-install.sh
```

1. Save the initial administrator credentials shown once by the installer.
2. Forward the private panel port from your workstation with `ssh -L 8000:127.0.0.1:8000 user@relay-host`. Open `http://127.0.0.1:8000`.
3. Configure TLS in **Transport Management**. The first valid TLS save starts the transport on a fresh installation.
4. Configure a route and bind a test account. Verify a real transfer. For WireGuard, also check the handshake and traffic in both directions. A healthy process or a successful DNS lookup alone cannot confirm the full path.

## Upgrade to v3.0.0

**Use the target installer for the first upgrade from v2**, including v2.1.1-trc.6. Older v2 update commands reject v3 targets. Schedule a maintenance window and keep an independent backup of the database, configuration, binaries, units and any [local Exit state](docs/OPERATIONS.md#optional-local-exit). Older updaters may omit that state.

```sh
curl -fsSL https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/download/v3.0.0/install.sh -o bft-v3-install.sh &&
sudo bash bft-v3-install.sh --version v3.0.0 &&
bft version
```

The installer runs the target updater with confirmation enabled automatically. It verifies the release pair, reuses a matching Core or replaces both components on supported installations. Keep the recovery snapshot. Active sessions can reconnect. If verification fails, check the installed versions and files before retrying.

After the transition, use `sudo bft update` for stable updates within v3. To add the optional local Exit later, run `sudo bft setup-local-exit --check` followed by `sudo bft setup-local-exit` after preparing the host. To return to an earlier major version, restore its matching pre-upgrade snapshot.

## Release channels

| Channel | Example | Intended use |
| --- | --- | --- |
| Stable | `v3.0.0` | Default updates and repeatable experiments |
| RC | `v3.0.1-rc.1` | Panel acceptance testing |
| TRC | `v2.1.1-trc.6` | Explicit installation of paired transport candidates |

Each release includes the panel, its paired transport runtime, an installer, a manifest, and SHA-256 checksums. See [BFT Core](docs/bft-core.md) for in-tree builds and the first upgrade to the renamed runtime asset. See [third-party notices](THIRD_PARTY_NOTICES.md) for component attribution and licensing.
