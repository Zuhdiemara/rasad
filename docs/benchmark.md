# Measured evidence

Run on 1 December 2026 on an Apple M1 laptop, macOS 27.0, Go 1.27.1, with Rasad and PostgreSQL 17 on the same machine. This is a repeatable local engineering benchmark, not a production capacity claim.

```json
{"requests":500,"concurrency":25,"failures":0,"throughput_rps":2397.33,"p50_ms":9.043,"p95_ms":18.666,"p99_ms":35.047}
```

Each request passed authentication, RBAC, agent policy and provider selection, then synchronously wrote both the route decision and the next hash-chained audit record in one PostgreSQL transaction.

The chain verifier then recomputed every link:

```json
{"valid":true,"records":500,"latest_hash":"47aeb431e884731d674f2f53642fbd160b937d135fbde3f7269cb682b66faed8"}
```

Reproduce while Rasad is running with PostgreSQL:

```bash
make load
DATABASE_URL='postgres://127.0.0.1:54329/rasad?sslmode=disable' make verify-audit
```

The race-enabled test suite has 19 scenarios, including database/audit failure, complete provider outage, stale evaluation evidence, expired authentication, concurrent approval, self-approval, data-residency enforcement and planted audit tampering.
