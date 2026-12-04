# Installation and operations

## Host setup

Use a dedicated Linux AMD64 systemd host and the latest stable installation command in the [README](../README.md). The installer prints the initial administrator credentials once. Use an SSH local forward to reach `http://127.0.0.1:8000` remotely. Keep the listener private and use trusted TLS if you expose a web entry point.

The CLI is `bft`. The panel service is `h-ui.service`, with files under `/usr/local/h-ui`. The database is under `/usr/local/h-ui/data`. Managed service state and upgrade backups are under `/var/lib/h-ui`. Restrict access to backups and client profile URLs. Avoid caching responses or logging complete profile URLs at intermediaries.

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

Use the target release's installer for your first transition to the `bft` command. See [BFT Core upgrades](bft-core.md#release-and-first-upgrade). After that transition, use `sudo bft update <tag>` to select a fixed BFT release. Stable is the default update channel. RC is opt-in. TRC requires an explicit tag. Record the installed version and keep an access-controlled snapshot of the service unit, binaries, configuration, and database before changing a paired runtime. `sudo bft uninstall` lists managed files and asks for confirmation before removal.

If the panel is unavailable, check the systemd unit, recent logs, and loopback listener. Check transport health independently in the panel and with a client on a test endpoint.

## Verify release assets

Download `h-ui-linux-amd64`, `bft-core-linux-amd64`, `HY2-PAIR.json`, `SHA256SUMS`, and `install.sh` from the same BFT release. In that directory, run `sha256sum --check SHA256SUMS`. Match the panel version, transport version, and commit in the manifest against the intended release.

## Study a multi-hop path

Use endpoints you control. Record the topology, software versions, and collection points. Capture a direct baseline, then repeat the same traffic over the selected route. Compare the same fields at each observation point and report changed, preserved, and unavailable fields separately. Repeat TCP and UDP trials separately. Account for differences in collection points and encryption when interpreting results.
## Second-hop HY2 pilot

Use the TRC development line for integration with a dedicated BFT Exit test instance. Configure the exit's HY2 UDP listener with a server certificate, a separate relay identity and key, and its trusted CA. Keep the exit's server private key on the exit. For the two probes, provide TCP and UDP echo endpoints reachable from the exit. Each must return the exact bytes received. Restrict both probes to your test environment.

1. In **Outbound Nodes**, add an enabled **HY2** node. Enter the exit address, UDP port, certificate DNS name, relay credential as `username:key`, a free local SOCKS5 port, and both echo endpoints as IP:port. Select the shared CA or upload a certificate for this node. Use brackets around IPv6 addresses in the echo fields.
2. Use **Test** to check TCP and UDP. The panel also checks both paths every 20 seconds after the adapter starts. A local listener is only the first stage. Fresh successful echoes from the current adapter are required before selecting it for a new binding.
3. Change a single test account's outbound and reconnect it with its existing credentials. A running transport reload disconnects current sessions, including other accounts, so schedule the change accordingly. Each enabled HY2 node runs one independent client shared by accounts bound to it. An in-use HY2 node's connection settings stay fixed. To rotate them, create and test a replacement node first.
4. Keep an existing VLESS node and a separate fixed UDP account as controls. Test real TCP and UDP transfers and compare payload counters and configured upload/download limits. Stop the HY2 exit during a transfer. Verify that the test account loses connectivity, the control routes continue working, and the test account can recover by explicitly selecting VLESS and reconnecting with the original credentials while HY2 remains down. Measure automatic recovery separately after restarting the exit.

Record latency, throughput and CPU time for the same transfer size and destination on both ordinary routes. The localhost Core integration check covers verified TLS, authentication, independent echo results and failure without fallback. Multi-host timing and the three concurrent paths are acceptance checks on the test environment.

### Outbound TLS trust

VLESS and HY2 both support **Shared CA** and **Custom CA**. Upload a public PEM certificate or chain under Shared CA, or import it from an absolute path on the Relay host. Import copies the PEM into the managed certificate store. Import it again if the source certificate renews. Use the public certificate or chain file and keep the private key on the endpoint. For Custom CA, select a certificate file in the node editor. A trusted CA bundle is generally easier to maintain than an individual server certificate, which needs replacement when that certificate changes.

The existing uploaded VLESS CA becomes the shared CA. Existing HY2 certificates remain per node. Existing VLESS nodes that used system roots keep their current trust until edited and saved with a shared or custom certificate. Replacing shared trust can reconnect dependent routes.
