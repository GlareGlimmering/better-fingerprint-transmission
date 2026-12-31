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

## Stable baseline v3.0.7

[Stable release](https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/tag/v3.0.7) Â· [Operations](docs/OPERATIONS.md) Â· [Release assets and checksums](docs/OPERATIONS.md#verify-release-assets)

Relay v3.0.7 pairs with **BFT Core v1.6.0-trc.4** (Hysteria v2.14.1). The stable release keeps the exact Core build tested on the Rks to Ohno remote route. Both fresh installs and upgrades use the pin in `HY2-PAIR.json`.

On a fresh local Exit, Relay selects an unused private /24. It tries 10.0.0.0/8 first, then 172.16.0.0/12 and finally 192.168.0.0/16. Existing tunnel addresses are preserved.

In **Local BFT Exit**, edit a Peer and select devices under **Smooth downloads**. Selected devices on that Peer share 40 Mbps of download bandwidth. Leave the selection empty to disable shaping. This optional Linux traffic control setting is independent of account limits. Saving can briefly interrupt local Exit connections.

Four copy controls highlight the values to transfer between Relay, Local and Exit. The tunnel IPv4 remains editable without a separate copy button.

The tested remote setup used BFT Local v2.3.0 with MTU 1420 and an IPv4 TCP MSS ceiling of 1380. BFT Exit v2.1.0 applied **Smooth downloads** manually to the selected Peer, with 40 Mbps shared across its selected addresses. These settings belong to Local and Exit. Relay adds no extra shaping to remote routes.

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

## Upgrade to v3.0.7

From v3.0.5 or v3.0.6, run `sudo bft update v3.0.7` in a maintenance window. Check `bft version` and verify a transfer after reconnecting.

**Upgrading from v3.0.4 or an earlier v3 release?** The old CLI may stop with your SSH session when Relay restarts. Keep a backup and a separate way to reach the host. Run this once to start the upgrade independently. It pre-approves the fixed target. Starting the job does not confirm the upgrade.

```sh
sudo systemd-run --unit=bft-first-update --collect --working-directory=/usr/local/h-ui /usr/local/h-ui/h-ui update v3.0.7 --yes
```

After reconnecting, check `sudo journalctl -u bft-first-update --no-pager`, `bft version` and `systemctl is-active h-ui`. Verify traffic before closing the maintenance window.

**Use the target installer for the first upgrade from v2**, including v2.1.1-trc.6. Older v2 update commands reject v3 targets. Schedule a maintenance window and keep an independent backup of the database, configuration, binaries, units and any [local Exit state](docs/OPERATIONS.md#optional-local-exit). Older updaters may omit that state.

```sh
curl -fsSL https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/download/v3.0.7/install.sh -o bft-v3-install.sh &&
sudo bash bft-v3-install.sh --version v3.0.7 &&
bft version
```

The installer runs the target updater with confirmation enabled automatically. It verifies the release pair, reuses a matching Core or replaces both components on supported installations. Keep the recovery snapshot. Active sessions can reconnect. If verification fails, check the installed versions and files before retrying.

Existing local Exit hosts with an empty default-drop forward chain should rerun [local Exit setup](docs/OPERATIONS.md#optional-local-exit) after upgrading to register the managed firewall rules. Custom firewalls still require explicit integration.

After the transition, use `sudo bft update` for stable updates within v3. To add the optional local Exit later, run `sudo bft setup-local-exit --check` followed by `sudo bft setup-local-exit` after preparing the host. To return to an earlier major version, restore its matching pre-upgrade snapshot.

## Release channels

| Channel | Example | Intended use |
| --- | --- | --- |
| Stable | `v3.0.7` | Default updates and repeatable experiments |
| RC | `v3.0.1-rc.2` | Panel acceptance testing |
| TRC | `v2.1.1-trc.6` | Explicit installation of paired transport candidates |

Each release includes the panel, its paired transport runtime, an installer, a manifest, and SHA-256 checksums. See [BFT Core](docs/bft-core.md) for in-tree builds and the first upgrade to the renamed runtime asset. See [third-party notices](THIRD_PARTY_NOTICES.md) for component attribution and licensing.
