# Installation and operations

## Host setup

Use a dedicated Linux AMD64 systemd host and the latest stable installation command in the [README](../README.md). The installer prints the initial administrator credentials once. Use an SSH local forward to reach `http://127.0.0.1:8000` remotely. Keep the listener private and use trusted TLS if you expose a web entry point.

The CLI is `bft`. The panel service is `h-ui.service`, with files under `/usr/local/h-ui`. The database is under `/usr/local/h-ui/data`. Managed service state and upgrade backups are under `/var/lib/h-ui`. Restrict access to backups and client profile URLs. Avoid caching responses or logging complete profile URLs at intermediaries.

## Optional local Exit

Use this only on a dedicated Relay that also provides a local WireGuard Exit.
Standard and remote routes do not require it. Check that the installer lists
`--with-local-exit` or that the installed panel lists `bft setup-local-exit`.
This option is available in Relay v3.0.0 and in v2.1.1-trc.6.

For an existing panel on Debian or Ubuntu, run `sudo bft setup-local-exit` to install missing packages and initialize the service. The optional `--check` flag only reports missing prerequisites. On other hosts, install the required tools first.

For manual preparation on Ubuntu:

```bash
sudo apt-get update &&
sudo apt-get install -y --no-install-recommends iproute2 nftables wireguard-tools
ip -4 route show default
sysctl net.ipv4.ip_forward
```

Use one IPv4 uplink, a kernel with WireGuard support, a free
`/24` in `10.0.0.0/8` and UDP 51821 available locally. New Peers use
independent local ports in 51822–51949. Do not expose these ports on WAN.
Setup selects a random subnet outside host routes and the legacy 10.77.0.0/24.
Existing subnets and assigned addresses are retained. Copy each Peer's own Local
forwarding target. After manually editing a tunnel IPv4, also update BFT Local.
New fixed and DNS routes share the logical address pool with local Peers.
A legacy fixed route gets its first virtual target on endpoint change. Copy that
target once. Independent Relays allocate independently, so check for conflicts
before combining them on one router.

### SSH through a local Exit

Under **Outbound Nodes → Local BFT Exit**, edit a trusted Peer and enable **Allow this Peer to manage Relay via SSH**. Leave this off for other Peers. This grants the tunnel IPv4 and every registered source on this Peer access to detected IPv4 SSH listeners. Use a separate Peer for management if the router is shared. Host INPUT policy and SSH login checks still apply. Other local services remain isolated. Permission-only changes update nftables without replacing WireGuard interfaces.

Use the Relay address and the actual SSH port. After moving or stopping SSH, reload the rules with `sudo systemctl reload bft-relay-exit` before reusing that port. Detection runs on apply, not continuously. Keep a separate console available during changes. If no supported listener can be verified, access stays closed.

### Firewall ownership

Relay owns the marked local Exit table, marked peer forwarding rules and its generated include. The port hopping table is checked for the expected owner or legacy layout. Unrecognized or shared tables are preserved. Uninstall does not undo administrator-created UDP allowances, ICMP policy, installed OS packages or host-wide forwarding. Review those separately. The UDP status in Transport Management checks the managed process and IPv4 nftables input policy separately. A TCP rule does not open UDP. Verify upstream filtering independently.

### Forwarding and installation

Review the host firewall before enabling IPv4 forwarding. On a dedicated
host where forwarding is appropriate and not already persistent, run:

```bash
printf 'net.ipv4.ip_forward = 1\n' | sudo tee /etc/sysctl.d/90-bft-local-exit.conf &&
sudo sysctl -p /etc/sysctl.d/90-bft-local-exit.conf
```

The installer checks required tools and installs missing packages via APT on
Debian/Ubuntu. Even with an offline panel bundle, missing OS packages require
a configured package source or local cache. On a dedicated host you may explicitly
enable persistent host forwarding with
`sudo env BFT_ENABLE_FORWARDING=1 bash install.sh --with-local-exit`.
The uninstaller leaves that host-wide setting unchanged. On a fresh system, use the verified installer from the
same release as the target and supply the exact release tag:

```bash
sudo bash bft-install.sh --version v3.0.4 --with-local-exit
```

On an existing installation with the setup command, including a panel
whose optional service failed to start, run:

```bash
sudo bft setup-local-exit --check &&
sudo bft setup-local-exit &&
sudo systemctl is-active bft-relay-exit.service
```

The check does not create interfaces. Setup enables the unit at boot and
starts it. It preserves existing Peer identities. Review custom units or
partial state manually. Do not discard the keys. If startup fails inspect
`sudo journalctl -u bft-relay-exit.service -n 30`. Verify the service again
after reboot and after changing firewall policy.

Open **Outbound Nodes → Local BFT Exit**. A clean installation has zero
Peers. Add a Local public key and private device IPv4 addresses, bind a
dedicated account, then copy **BFT Exit IP:Port** and **BFT Exit setup**
into Local. Verify a recent WireGuard handshake and a real transfer.

For maintenance, protect the complete `/var/lib/bft-relay-exit` directory
and `/etc/systemd/system/bft-relay-exit.service` alongside the panel backup.
The managed upgrade snapshot includes the unit, settings, WireGuard key,
Peer identities, optional bundled wg executable and active state. Avoid
editing Peers during an upgrade. Restore matching files and binaries together.
Older builds cannot read independent Peer identities.

## Administration

```sh
bft version
sudo bft reset
sudo bft start
sudo bft restart
sudo bft end
sudo systemctl status h-ui.service
sudo journalctl -u h-ui.service -n 50 --no-pager
sudo bft update
sudo bft update --channel prerelease
```

The service commands control the panel and its managed Core process. `bft end` stops the service without changing the boot setting.

After verification and confirmation, the updated CLI delegates activation to a systemd service. Keep the printed job name. If SSH disconnects, reconnect and check the job journal with `sudo journalctl -u <job-name> --no-pager`, then run `bft version` and `systemctl is-active h-ui`. The service recovery hook restarts the previous service before replacement or restores the snapshot after replacement begins. A failed recovery retains the lock and snapshot for inspection. Do not delete the lock or retry blindly. Power loss and failure of systemd itself require manual recovery.

For the first update **from an older CLI**, especially over a connection carried by Relay itself, run the verified target in an independent service. Replace `<tag>` with the published version. This command pre-approves the update.

```bash
sudo systemd-run --unit=bft-first-update --collect --working-directory=/usr/local/h-ui /usr/local/h-ui/h-ui update '<tag>' --yes
sudo journalctl -fu bft-first-update
```

For v2 to v3, follow the [fixed v3 installer procedure](../README.md#upgrade-to-v300). The v2 updater stays on its original major version. Use the target release's installer for your first transition to the `bft` command. See [BFT Core upgrades](bft-core.md#release-and-first-upgrade). After that transition, use `sudo bft update <tag>` to select a fixed BFT release. Stable is the default update channel. RC is opt-in. TRC requires an explicit tag. Record the installed version and keep an access-controlled snapshot of the service unit, binaries, configuration, and database before changing a paired runtime. `sudo bft uninstall` lists managed files and asks for confirmation before removal.

If the panel is unavailable, check the systemd unit, recent logs, and loopback listener. Check transport health independently in the panel and with a client on a test endpoint.

## Verify release assets

Download `h-ui-linux-amd64`, `bft-core-linux-amd64`, `HY2-PAIR.json`, `SHA256SUMS`, and `install.sh` from the same BFT release. In that directory, run `sha256sum --check SHA256SUMS`. Match the panel version, transport version, and commit in the manifest against the intended release.

## Study a multi-hop path

Use endpoints you control. Record the topology, software versions, and collection points. Capture a direct baseline, then repeat the same traffic over the selected route. Compare the same fields at each observation point and report changed, preserved, and unavailable fields separately. Repeat TCP and UDP trials separately. Account for differences in collection points and encryption when interpreting results.
## Second-hop HY2 pilot

Use the TRC development line for integration with a dedicated BFT Exit test instance. Configure the exit's HY2 UDP listener with a server certificate and a separate relay credential. Keep the exit's server private key on the exit.

1. In **Outbound Nodes**, add an enabled **HY2** node. Enter the exit address, UDP port, certificate DNS name and relay credential as `username:key`. Select the shared CA or upload the public CA certificate for the node.
2. Bind one test account to the saved node and reconnect with its existing credentials. A running transport reload disconnects current sessions, including other accounts, so schedule the change accordingly. Each enabled HY2 node runs one independent client shared by accounts bound to it. An in-use HY2 node's connection settings stay fixed. To rotate them, create a replacement node first.
3. Keep an existing VLESS node and a separate fixed UDP account as controls. Test real TCP and UDP transfers and compare payload counters and configured upload/download limits. Stop the HY2 exit during a transfer. Verify that the test account loses connectivity, the control routes continue working, and the test account can recover by explicitly selecting VLESS and reconnecting with the original credentials while HY2 remains down. Measure automatic recovery separately after restarting the exit.

Record latency, throughput and CPU time for the same transfer size and destination on both ordinary routes. The localhost Core integration check covers verified TLS, authentication, separate HTTPS and UDP DNS results and failure without fallback. Multi-host timing and the three concurrent paths are acceptance checks on the test environment.

**Test** sends an HTTPS request to `api.ipify.org` and a UDP DNS query to `1.1.1.1:53` through the selected node's local adapter. The HTTPS response can report the observed exit IP. A successful DNS response verifies UDP connectivity to that resolver. A local listener only indicates that the adapter opened its local socket.

### Outbound TLS trust

VLESS and HY2 both support **Shared CA** and **Custom CA**. Upload a public PEM certificate or chain under Shared CA, or import it from an absolute path on the Relay host. Import copies the PEM into the managed certificate store. Import it again if the source certificate renews. Use the public certificate or chain file and keep the private key on the endpoint. For Custom CA, select a certificate file in the node editor. A trusted CA bundle is generally easier to maintain than an individual server certificate, which needs replacement when that certificate changes.

The existing uploaded VLESS CA becomes the shared CA. Existing HY2 certificates remain per node. Existing VLESS nodes that used system roots keep their current trust until edited and saved with a shared or custom certificate. Replacing shared trust can reconnect dependent routes.

## Host forwarding for local Exit

On hosts with a standard empty default-drop `inet filter forward` chain and a
persistent ruleset beginning with `flush ruleset`, setup appends one marked
include to /etc/nftables.conf. It authorizes enabled Peer source addresses
on their own interfaces to the configured WAN, and only established/related
return traffic. The earlier BFT chain still rejects private destinations.
Use `sudo bft setup-local-exit --check` and then `sudo bft setup-local-exit`
to enroll existing installations. This reloads the local Exit and temporarily
interrupts its handshakes. The managed include is removed at uninstall.
Use `sudo nft list chain inet filter forward` for the two rule counters
and compare them before and after a real transfer. A recent handshake alone
does not prove forwarding. For custom firewalls use explicit delegation below. A host that drops forwarded packets may allow a WireGuard handshake while blocking all traffic through the tunnel.

For a dedicated host using a persistent `inet filter` table, add the following set and chain inside that table. Replace `ens7` with the actual IPv4 uplink. In the existing forward chain, add `jump bft_relay_local_forward` before the relevant drop. Keep other host restrictions in effect.

```nft
set bft_relay_devices {
    type ifname
}
chain bft_relay_local_forward {
    iifname @bft_relay_devices oifname "ens7" meta nfproto ipv4 counter accept
    iifname "ens7" oifname @bft_relay_devices meta nfproto ipv4 ct state established,related counter accept
}
```

Add this exact top-level line after the table in `/etc/nftables.conf`:

```nft
include "/run/bft-relay-exit/*.nft"
```

Back up the rules first. Check with `sudo nft -c -f /etc/nftables.conf` and activate the host policy before setting up Exit. Ensure nftables loads at boot. Use the host firewall manager for other layouts. Avoid flushing a running host's rules or saving generated Exit rules as a static snapshot.

The set starts empty. Exit populates it on start and Peer changes, clears it on stop and supplies the runtime include for full ruleset reloads. Compare `sudo nft list set inet filter bft_relay_devices` with `sudo wg show interfaces`. Check both counters in `sudo nft list chain inet filter bft_relay_local_forward` during a transfer.
