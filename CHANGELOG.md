# Changelog

## BFT v2.1.0

- Add a managed HY2 second hop for standard routes. HTTPS and UDP DNS diagnostics can run independently of account binding.
- Consolidate shared and per-node CA settings and move runtime controls to a dedicated tab.
- Simplify Transport Management and account editing. Account limits now show simultaneous QUIC connections under Advanced settings.
- Pair with BFT Core v1.3.0 on Linux AMD64.

## BFT v1.0.3 and v1.0.3-trc.1

- Use the `bft` command for administration. Added `start`, `restart`, and `end`.
- Build both releases from the same tested panel source and BFT Core v1.3.0.
- Use the target installer's paired upgrade to switch the managed command link.
  Keep its recovery snapshot until the new install is verified.

## v1.0.1-trc.2

- Add fixed WireGuard UDP relays in Outbound Nodes, with create, edit, and delete controls.
- Bind a dedicated relay account to one configured IPv4 address and UDP port. The transport rejects mismatched destinations and TCP requests for that account.
- Exercise relay forwarding and endpoint rejection in the isolated release test.

## v1.0.0

- Established the BFT project with an English default interface, project mark, and browser icon.
- Adopted independent Stable, RC, and TRC release channels.
- Published the panel and paired transport runtime with SHA-256 checksums.
