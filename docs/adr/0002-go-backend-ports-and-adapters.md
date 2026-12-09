# 2. Go backend with ports and adapters, standard library first

- **Status:** Accepted
- **Date:** 2026-12-08

## Context

The backend ingests MQTT, serves HTTP and WebSocket, signs certificates and runs
rollouts. Its rules (ratings, hysteresis alerts, rollout failure budgets,
enrolment checks) must be testable without a database or a broker.

## Decision

- Layout: `internal/domain` (types, rules, errors, port interfaces; standard
  library only), `internal/service` (use cases, ports only), `internal/adapter`
  (postgres, mqtt, httpapi, ws, pki, metrics), `internal/app/container.go`
  (composition root), `cmd/ventvigil` and `cmd/devsim` (entry points).
- HTTP with `net/http` and its method-and-path routing; no web framework.
- PostgreSQL through `pgx`, with a Unit of Work that runs one use case in one
  transaction.
- Migrations as numbered SQL files with `up` and `down`, applied by `goose`;
  integration tests run up, down and up again on a real database.
- MQTT through `eclipse/paho.golang` (MQTT 5).
- JSON logs with `log/slog`; metrics with `prometheus/client_golang`.

## Alternatives considered

- **Gin / Echo / Fiber.** The standard router now covers what this API needs;
  a framework adds a dependency and hides the HTTP layer a reviewer wants to see.
- **An ORM (GORM, ent).** The queries are few and known; plain SQL is clearer and
  makes the migrations the single source of the schema.
- **sqlc.** A good fit if the query count grows; revisit then.

## Consequences

- The domain can be unit-tested with in-memory fakes and no containers.
- Some boilerplate in the postgres adapter that an ORM would generate.
