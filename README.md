# Better Fingerprint Transmission

![Better Fingerprint Transmission](docs/images/bft.svg)

Better Fingerprint Transmission (BFT) is a Linux testbed for studying how observable network characteristics change as data traverses multiple servers. The panel manages transport settings, outbound routes, experiment accounts, and connection logs. Use it to reproduce a route, then compare captures from controlled observation points with a direct baseline. The testbed does not measure or guarantee fingerprint preservation on its own.

## Install or update to BFT v1.0.1

Use a dedicated Linux AMD64 host with systemd. BFT starts a separate release line and reuses legacy service and data paths for compatibility. Use the pinned installer on a fresh host or to upgrade a running standard BFT installation.

```sh
curl -fsSL https://github.com/GlareGlimmering/better-fingerprint-transmission/releases/download/v1.0.1/install.sh -o bft-install.sh &&
sudo bash bft-install.sh --version v1.0.1
```

Use `bft version` to verify the installed release. The panel listens on `http://127.0.0.1:8000`. Use an SSH local forward for initial access. See the [operations guide](docs/OPERATIONS.md) for commands, updates, and an experiment outline.

## Release channels

| Channel | Example | Intended use |
| --- | --- | --- |
| Stable | `v1.0.1` | Default updates and repeatable experiments |
| RC | `v1.0.1-rc.1` | Panel acceptance testing |
| TRC | `v1.0.1-trc.4` | Explicit installation of paired transport candidates |

Each release includes the panel, its paired transport runtime, an installer, a manifest, and SHA-256 checksums. See [BFT Core](docs/bft-core.md) for in-tree builds and the first upgrade to the renamed runtime asset. See [third-party notices](THIRD_PARTY_NOTICES.md) for component attribution and licensing.
