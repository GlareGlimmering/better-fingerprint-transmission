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
