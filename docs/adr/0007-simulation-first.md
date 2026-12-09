# 7. Simulation first: Wokwi for the firmware, a Go simulator for the fleet

- **Status:** Accepted
- **Date:** 2026-12-08

## Context

The project must build, test and demo without a physical board, and CI cannot
plug one in. Yet the firmware should be the real firmware, not a stand-in.

## Decision

- The firmware is real ESP-IDF code. Its core logic is tested on the host with
  GoogleTest. CI builds the real image with the official ESP-IDF container.
- The image runs in the Wokwi ESP32 simulator, with sensor values supplied by
  simulated parts. A Wokwi CI run is added when a Wokwi token is configured.
- A Go device simulator (`backend/cmd/devsim`) enrols through the real API,
  receives real certificates and publishes over mutual TLS. It drives demos,
  load tests and the CI smoke test, and can be told to misbehave (spikes,
  outages, failed updates).

## Alternatives considered

- **Only a software simulator, like SensorVigil.** Shows nothing new about
  embedded work.
- **Require real hardware.** Excludes CI and anyone reviewing the repo.
- **QEMU for ESP32.** Possible, but weaker peripheral simulation than Wokwi.

## Consequences

- BLE cannot be simulated (see ADR 4).
- Sensor drivers that talk to real I²C/UART parts are glue code outside the
  coverage target and are verified only on hardware.
