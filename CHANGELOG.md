# Changelog

## v1.0.1-trc.1

- Add fixed WireGuard UDP relays in Outbound Nodes, with create, edit, and delete controls.
- Bind a dedicated relay account to one configured IPv4 address and UDP port. The transport rejects mismatched destinations and TCP requests for that account.
- Exercise relay forwarding and endpoint rejection in the isolated release test.

## v1.0.0

- Established the BFT project with an English default interface, project mark, and browser icon.
- Adopted independent Stable, RC, and TRC release channels.
- Published the panel and paired transport runtime with SHA-256 checksums.
