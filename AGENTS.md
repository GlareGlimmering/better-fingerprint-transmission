# Better Fingerprint Transmission repository instructions

- This repository contains the BFT panel and BFT Core (under `kernel/`). Use English for public documentation and release notes. Describe supported behavior and measured findings precisely. Use neutral terminology for experiments, routes, sessions, and runtime controls. Keep precise component names in compatibility references and notices.
- Preserve protocol names, configuration keys, runtime paths, service names, test fixtures, attribution, and license notices required for reproducibility and compatibility.
- Use feature branches. Review the diff for scope and credentials. Run focused checks, including git diff --check. Prefer Linux or WSL for Go verification.
- Keep the stable, RC, and TRC release lines separate. Use the release workflow and never overwrite a tag or release.
- Stable tags (vX.Y.Z) must point to commits on main. Promote only accepted changes to main, publish stable only when explicitly requested, and use GitHub Latest for stable releases.
- Tag RCs (vX.Y.Z-rc.N) on an RC development branch for panel acceptance. Tag TRCs (vX.Y.Z-trc.N) on a separate TRC development branch for paired transport testing. Publish both as GitHub pre-releases without marking them Latest.
- Use the public `bft` command in operator-facing instructions. Keep existing service names and installation paths.
- Build BFT Core from `kernel/` using the immutable source and binary pin. Preserve the installed runtime path and compatibility with historical release manifests. The public Linux AMD64 asset is `bft-core-linux-amd64`.
- Keep paired runtime provenance and SHA-256 validation intact. Verify release CI and the download assets before reporting publication. Leave deployments to the operator.

## Transport settings

The standard **Transport Management** page (`/#/hysteria/list`) shows the **TLS and certificates** card and the transport service controls. Open `/#/hysteria/list?advanced=1` as an administrator to use the existing advanced editor. The existing `?section=outbounds` link opens its custom outbound section directly. Preserve the configured web prefix before the hash.

Select Let's Encrypt staging in the advanced editor for isolated certificate issuance tests. The standard issuer picker offers production issuers and preserves a previously saved staging issuer until the administrator changes it.

| Advanced group | Available settings |
| --- | --- |
| TLS extensions | ECH |
| Basic connection | Listener address and port, remarks, subscription port hopping and Clash extension |
| Authentication and traffic | Traffic Stats listener. HTTP authentication and statistics credentials are managed by the panel |
| Bandwidth and performance | Global bandwidth, client bandwidth policy, loss compensation, congestion control, QUIC windows and timeouts, path MTU and speed test |
| Network | UDP and session timeout, resolver transport and server settings, traffic sniffing and domain rewrite |
| Masquerade and obfuscation | Salamander or Gecko settings, file/proxy/string masquerade, extra HTTP and HTTPS listeners |
| Custom rules | ACL file or inline rules and custom outbounds. Use **Outbound Nodes** for managed routes and **Accounts** for user bindings |

Use the editor's **Save** action to run validation and apply the configuration. Admin clients can read the managed configuration with `GET /config/getHysteria2Config`, submit it with `POST /config/applyHysteria2Config`, then poll `GET /config/applyHysteria2Config?id=<job-id>` under the configured API prefix (normally `/hui`). Subscription extras use `/config/listConfig` and `/config/updateConfigs`. See `frontend/src/views/hysteria/list/config-form.ts` and `frontend/src/api/config/index.ts` for the payloads. The normal TLS editor submits the original non-TLS fields. The panel builds the live YAML and owns HTTP auth, statistics secrets and user outbound bindings. Apply changes through the editor or its API so they survive regeneration and receive validation and rollback.

**Outbound Nodes** has separate tabs for Standard routes, BFT Remote route, Local BFT Exit, and Outbound runtime. Use Outbound runtime for Xray installation, version and service control. Shared CA is in Standard routes and opens the upload and server-path import dialog.

## Panel layout and tables

- Use `hui-page` for routed content. It sets a centered 72rem maximum and shared desktop and mobile gutters. Add `hui-workspace` for vertically spaced sections. Nested regions should fit their parent and use `hui-surface` or `hui-panel` for a bordered surface.
- Add `hui-table` to Element Plus tables. Use `hui-table--roomy` for rows with stacked content. Keep widths and visibility of individual columns on the page. Share row padding, header treatment, selection, contrast, and mobile cell gutters through the table styles.
- Keep horizontal scrolling inside the table. Prefer a compact set of columns or stacked cards on narrow screens. Name edit and copy actions explicitly and keep them keyboard accessible.
