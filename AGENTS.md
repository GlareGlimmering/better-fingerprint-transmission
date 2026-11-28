# Better Fingerprint Transmission repository instructions

- This repository contains the BFT panel. Use English for public documentation and release notes. Describe supported behavior and measured findings precisely. Use neutral terminology for experiments, routes, sessions, and runtime controls. Keep precise component names in compatibility references and notices.
- Preserve protocol names, configuration keys, runtime paths, service names, test fixtures, attribution, and license notices required for reproducibility and compatibility.
- Use feature branches. Review the diff for scope and credentials. Run focused checks, including git diff --check. Prefer Linux or WSL for Go verification.
- Use the release workflow for tags vX.Y.Z, vX.Y.Z-rc.N, and vX.Y.Z-trc.N. Publish stable only when explicitly requested. Never overwrite a tag or release.
- Keep paired runtime provenance and SHA-256 validation intact. Verify release CI and the download assets before reporting publication. Leave deployments to the operator.
