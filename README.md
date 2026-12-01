# Rasad · رصد

**The governed path from an AI prototype to production.** Rasad is a shared control plane for an organisation's AI agents. Teams register an agent once; the platform enforces data residency and classification, routes each request to an allowed healthy model, blocks releases that fail evaluation, and gives operations one view of health, cost, latency, ownership, and audit traces.

It uses five of this portfolio's agents as a realistic fleet: Cleanpass, Nizam, Mawid, Rafeeq, and Wakeel. All traffic and metrics in this repository are synthetic; the vertical slice does not call their APIs or any model.

## Why this project exists

The individual agents already prove product and AI engineering. Rasad demonstrates the missing organisational layer: platform engineering, secure defaults, standardized deployment, infrastructure as code, observability boundaries, and a paved road that multiple teams can use.

## Run it

```bash
go test -race ./...
go run ./cmd/rasad
# open http://localhost:8080
```

This zero-setup mode keeps evidence in memory. For persistent PostgreSQL state, run the complete local stack:

```bash
docker compose up --build
```

Rasad creates its tables idempotently on startup. For an existing PostgreSQL instance, set `DATABASE_URL`. Live integrations default to the deployed Nizam and Miyar services; override them with `NIZAM_URL` and `MIYAR_URL`.

Or run the same artifact intended for Kubernetes:

```bash
docker build -t rasad:dev .
docker run --rm -p 8080:8080 rasad:dev
```

## What is implemented

| Layer | Proof in this repository |
|---|---|
| Control plane | Agent catalog, ownership, health, release metadata, evaluation thresholds |
| Runtime policy | Classification cannot be downgraded; Saudi-only data stays in Riyadh; budget and capability constraints fail closed |
| Release safety | Production requires a passing evaluation gate and a change ticket; Miyar runs update the gate from stored evidence |
| Operations | Fleet dashboard, cost/latency/error signals, route decisions and trace IDs |
| Persistence | PostgreSQL audit records for routes, evaluations, and deployments; memory fallback for zero-setup demos |
| Integrations | Live Nizam retrieval and live Miyar evaluation through server-side adapters |
| Identity | Signed HTTP-only demo sessions plus standards-based OIDC discovery, authorization-code flow, verified ID tokens, and group-to-role mapping for Entra ID or Keycloak |
| Authorization | Viewer, operator, release-manager, and platform-admin roles enforced on the server |
| Change control | Production releases require a second identity; requesters cannot approve their own change |
| Observability | OpenTelemetry trace propagation and optional OTLP export; Prometheus-compatible request, error, rejection, and latency metrics; SLO status |
| Service | Compact Go API and embedded frontend, unit and HTTP tests |
| Supply chain | Multi-stage distroless container and GitHub Actions checks |
| Kubernetes | Helm chart with security context, probes, HPA, disruption budget, and default-deny network policy |
| Cloud | Terraform reference stack: private-subnet EKS in AWS Bahrain (`me-south-1`) |

See [the architecture](docs/architecture.md) for the trust boundaries and [the roadmap](docs/roadmap.md) for the production path.

## Measured locally

With PostgreSQL on the same Apple M1 machine, 500 authenticated, policy-checked and synchronously audited decisions at concurrency 25 completed with **zero failures**, **2,397 requests/s**, **p50 9.0 ms**, **p95 18.7 ms** and **p99 35.0 ms**. The verifier recomputed the resulting **500-record hash chain** successfully. See [measured evidence](docs/benchmark.md) for method and limits.

## API examples

```bash
curl -c rasad.cookies -X POST http://localhost:8080/api/auth/demo \
  -H 'content-type: application/json' -d '{"role":"operator"}'

curl -b rasad.cookies http://localhost:8080/api/v1/agents

curl -b rasad.cookies -X POST http://localhost:8080/api/v1/routes \
  -H 'content-type: application/json' \
  -d '{"agent_id":"cleanpass","classification":"public","capability":"chat"}'

curl -c rasad.cookies -X POST http://localhost:8080/api/auth/demo \
  -H 'content-type: application/json' -d '{"role":"release_manager"}'

curl -b rasad.cookies -X POST http://localhost:8080/api/v1/deployments \
  -H 'content-type: application/json' \
  -d '{"agent_id":"nizam","version":"1.9.0","environment":"production","change_ticket":"CHG-43"}'
```

The first route still stays in Riyadh: a caller may make policy stricter, never weaker. Try a maximum cost of `1` and the request is denied because no allowed provider fits the budget.

Run a real five-case gate against Nizam through Miyar:

```bash
curl -b rasad.cookies -X POST http://localhost:8080/api/v1/evaluations/miyar \
  -H 'content-type: application/json' \
  -d '{"agent_id":"nizam","suite":"nizam","cases":["law-01","law-02","law-03","law-04","law-05"],"judge":false}'
```

## Identity and observability

The dashboard offers four local identities to demonstrate each permission boundary. For an enterprise identity provider, set:

```bash
OIDC_ISSUER=https://login.microsoftonline.com/TENANT/v2.0
OIDC_CLIENT_ID=...
OIDC_CLIENT_SECRET=...
OIDC_REDIRECT_URL=https://rasad.example.com/api/auth/oidc/callback
RASAD_SESSION_SECRET=<at-least-32-random-bytes>
RASAD_SECURE_COOKIE=1
RASAD_DEMO_AUTH=0
```

ID-token claims or groups map as follows: `rasad-admin`, `rasad-release`, and `rasad-operator`; everyone else is a viewer. Tokens are verified against the provider's discovered keys. Keycloak works through the same standard OIDC configuration.

Prometheus scrapes `/metrics`. Set `OTEL_EXPORTER_OTLP_ENDPOINT` to send traces to an OTLP/HTTP collector such as OpenTelemetry Collector, Tempo, or Jaeger.

## Honest boundary

This is a working vertical slice, not a claim that a production platform is complete. PostgreSQL, Nizam, Miyar, OIDC/RBAC, two-person approvals, OpenTelemetry, and Prometheus exposition are implemented. GitOps, signed artifacts, audit hash chaining, and real model-provider adapters are the next increments.
