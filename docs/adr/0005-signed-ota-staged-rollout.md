# 5. Signed firmware, staged rollouts and automatic rollback

- **Status:** Proposed
- **Date:** 2026-12-08

## Context

A bad firmware image pushed to every device at once can take the whole fleet
offline, and an unsigned update channel lets anyone who reaches it run code on
the devices.

## Decision

- **Device side:** two OTA app partitions. ESP-IDF verifies the image signature
  before it will boot it (signed app images). After reboot the new image runs a
  health check (sensors read, Wi-Fi up, broker connected) and only then marks
  itself valid; if it cannot within the timeout, the bootloader returns to the
  previous image (ESP-IDF app rollback).
- **Backend side:** a release is accepted only if its signature verifies against
  the release public key. A rollout moves through owner-advanced stages
  (for example 10%, then 50%, then 100%). Each stage has a failure budget; crossing it
  halts the rollout automatically and stops offering the image.
- Devices fetch images over HTTPS with their client certificate, and report
  version, outcome and any rollback over MQTT.
- Downgrades are refused unless a release is explicitly marked as a rollback.

## Alternatives considered

- **Push to all devices at once.** Simple and dangerous.
- **Full secure boot and flash encryption.** Right for production hardware, but
  they burn eFuses irreversibly and cannot be shown in simulation; documented
  as the production step in `SECURITY.md`.
- **A third-party OTA service.** Hides the part worth showing.

## Consequences

- The rollout logic (stage selection, failure budget, halting) is pure domain
  code and is unit-tested against simulated device outcomes.
- The signing key must stay out of the repo; CI signs with a test key and the
  README explains how a real key would be held.
