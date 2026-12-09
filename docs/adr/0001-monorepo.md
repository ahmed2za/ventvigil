# 1. One repository for all four components

- **Status:** Accepted
- **Date:** 2026-12-08

## Context

VentVigil has four components that share contracts: the MQTT topics and payload
schema (firmware ↔ backend), the BLE provisioning messages (firmware ↔ Android),
and the HTTP/WebSocket API (backend ↔ web and Android). A change to one contract
usually touches two components at once.

## Decision

Keep `firmware/`, `backend/`, `web/` and `android/` in one repository, with
shared contract documents in `docs/contracts/` and deployment files in
`deploy/`. CI runs each component's job only when its paths (or a contract)
change, plus the full-stack smoke test.

## Alternatives considered

- **One repository per component.** Cleaner ownership, but every contract change
  becomes a multi-repo dance with version pinning, and a reviewer cannot see the
  whole system in one place.
- **Monorepo build tool (Bazel, Nx).** Solves problems of scale this project does
  not have, and each ecosystem already has a good native build.

## Consequences

- A contract change and both of its sides land in one commit and one review.
- Each component keeps its native toolchain (Go modules, npm, Gradle, ESP-IDF).
- CI must use path filters so an Android change does not rebuild the firmware.
