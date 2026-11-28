# Better Fingerprint Transmission repository instructions

- This repository contains the BFT panel and BFT Core (under `kernel/`). Use English for public documentation and release notes. Describe supported behavior and measured findings precisely. Use neutral terminology for experiments, routes, sessions, and runtime controls. Keep precise component names in compatibility references and notices.
- Preserve protocol names, configuration keys, runtime paths, service names, test fixtures, attribution, and license notices required for reproducibility and compatibility.
- Use feature branches. Review the diff for scope and credentials. Run focused checks, including git diff --check. Prefer Linux or WSL for Go verification.
- Use the release workflow for tags vX.Y.Z, vX.Y.Z-rc.N, and vX.Y.Z-trc.N. Publish stable only when explicitly requested. Never overwrite a tag or release.
- Use the public `bft` command in operator-facing instructions. Keep existing service names and installation paths.
- Build BFT Core from `kernel/` using the immutable source and binary pin. Preserve the installed runtime path and compatibility with historical release manifests. The public Linux AMD64 asset is `bft-core-linux-amd64`.
- Keep paired runtime provenance and SHA-256 validation intact. Verify release CI and the download assets before reporting publication. Leave deployments to the operator.
