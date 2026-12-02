# Better Fingerprint Transmission repository instructions

- This repository contains the BFT panel. Use English for public documentation and release notes. Describe supported behavior and measured findings precisely.
- Preserve protocol names, configuration keys, runtime paths, service names, test fixtures, attribution, and license notices required for reproducibility and compatibility.
- Use feature branches. Review the diff for scope and credentials. Run focused checks, including git diff --check. Prefer Linux or WSL for Go verification.
- Keep the stable, RC, and TRC release lines separate. Use the release workflow and never overwrite a tag or release.
- Stable tags (vX.Y.Z) must point to commits on main. Promote only accepted changes to main, publish stable only when explicitly requested, and use GitHub Latest for stable releases.
- Tag RCs (vX.Y.Z-rc.N) on an RC development branch for panel acceptance. Tag TRCs (vX.Y.Z-trc.N) on a separate TRC development branch for paired transport testing. Publish both as GitHub pre-releases without marking them Latest.
- Keep paired runtime provenance and SHA-256 validation intact. Verify release CI and the download assets before reporting publication. Leave deployments to the operator.
