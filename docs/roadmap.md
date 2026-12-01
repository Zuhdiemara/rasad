# Roadmap

## Built in the vertical slice

- Agent catalog and fleet health
- Policy routing by classification, residency, capability, health, and budget
- Evaluation and change-management deployment gates
- PostgreSQL audit storage with automatic idempotent migrations
- Live Nizam retrieval adapter
- Live Miyar evaluation evidence that updates release gates
- Signed local sessions and OIDC enterprise identity
- Four server-enforced roles and two-person production approval
- OpenTelemetry trace propagation, OTLP export, Prometheus metrics, and SLO status
- Append-only decision view with trace IDs
- Embedded operations dashboard
- Race-tested Go service, distroless container, CI
- Helm deployment with non-root/read-only security, probes, HPA, PDB, and network policy
- Terraform reference environment for AWS Bahrain

## Next proof points

1. Hash-chain the PostgreSQL audit records and add backup/restore checks.
2. Workload identity for agents and short-lived service credentials.
3. Incident history, alert routing, and burn-rate alerts around the implemented SLO metrics.
4. Miyar-signed release attestations instead of trusted network responses.
5. Argo CD GitOps environment promotion and image provenance with Cosign.
6. Load and failure testing: provider outage, stale policy, database loss, and regional failover.
