# 7. Simulation first: QEMU for the firmware, a Go simulator for the fleet

- **Status:** Accepted
- **Date:** 2026-12-08, changed on 2026-12-11 from Wokwi to QEMU

## Context

The project must build, test and demo without a physical board, and CI cannot
plug one in. Yet the firmware should be the real firmware, not a stand-in.

## Decision

- The firmware is real ESP-IDF code. Its core logic is tested on the host with
  GoogleTest. CI builds the real image with the official ESP-IDF container.
- The image runs in QEMU, from the same container, against the real backend and
  broker. CI does this on every push. QEMU has neither Wi-Fi nor sensors, so that
  build uses Ethernet and makes its readings up.
- A Go device simulator (`backend/cmd/devsim`) enrols through the real API,
  receives real certificates and publishes over mutual TLS. It drives demos,
  load tests and the CI smoke test, and can be told to misbehave (spikes,
  outages, failed updates).

## Alternatives considered

- **Only a software simulator, like SensorVigil.** Shows nothing new about
  embedded work.
- **Require real hardware.** Excludes CI and anyone reviewing the repo.
- **Wokwi.** The first choice, because it simulates Wi-Fi and the parts on the
  board. Reaching a backend on your own machine takes a paid plan, and the image
  would be uploaded to their servers.

## Consequences

- BLE cannot be simulated (see ADR 4).
- The Wi-Fi code is built but not run, until there is a board.
- Sensor drivers that talk to real I²C/UART parts are glue code outside the
  coverage target and are verified only on hardware.
