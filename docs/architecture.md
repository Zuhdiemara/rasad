# Architecture

Rasad separates concerns that are often mixed inside individual AI applications.

```text
teams / CI / portal
        │
        ▼
┌──────────────────────── control plane ────────────────────────┐
│ agent catalog · deployment gates · ownership · policy · audit │
└────────────────────────────┬───────────────────────────────────┘
                             │ signed policy snapshot
                             ▼
┌──────────────────────── runtime plane ────────────────────────┐
│ gateway → classify → residency/budget policy → provider route │
│                    └──────────────────────────→ trace + cost   │
└────────────────────────────┬───────────────────────────────────┘
                             ▼
             Saudi models · private models · global models
```

The service uses PostgreSQL for route, evaluation, approval, and deployment evidence when `DATABASE_URL` is set, with a memory backend for a zero-setup demo. Nizam retrieval and Miyar evaluation use their live APIs; model providers remain simulated so the routing demonstration never sends a prompt to a model. OIDC identities map to server-enforced roles, and production changes require a different approver. OpenTelemetry propagates trace context through live adapters while Prometheus-compatible metrics expose traffic, failures, rejected requests, and latency. The remaining production path adds workload identity, signed evaluation attestations, and real provider adapters behind circuit breakers.

## Invariants

1. A request cannot lower the catalog's data classification.
2. `saudi-only` workloads cannot route to a global provider.
3. No suitable provider means fail closed, not silently relax policy.
4. Production releases require both a passing evaluation and a change ticket.
5. The dashboard is a view of server decisions; it does not enforce policy in JavaScript.
6. A production requester cannot approve their own release.
7. Authentication failures and policy rejections are measured separately from service failures.
