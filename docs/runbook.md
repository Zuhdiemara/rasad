# Production runbook

## Promote

1. Tag a release (`vX.Y.Z`). The secure-release workflow tests, builds, scans, generates an SPDX SBOM, signs the image keylessly with Cosign, and publishes provenance.
2. Run `promote-environment` with the signed tag. It opens a pull request changing only the target environment values.
3. A different release manager reviews and merges. Argo CD reconciles the declared version.

## Roll back

Revert the promotion pull request. Argo CD returns the environment to the previous signed image. For an active incident, use `argocd app rollback rasad-production <history-id>`, then commit the matching Git revert so Git remains the source of truth.

## Evidence

- `/api/v1/audit/verify`: verifies the hash chain (platform-admin only).
- `/metrics`: Prometheus exposition.
- `X-Trace-ID`: correlation identifier on every HTTP response.
- Release workflow artifact: SPDX SBOM.
- Registry: Sigstore signature and GitHub build provenance.
