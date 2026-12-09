# 6. Rule-based alerts with hysteresis, not statistical anomaly detection

- **Status:** Accepted
- **Date:** 2026-12-08

## Context

SensorVigil detects anomalies statistically (rolling z-score), which suits
signals with no known safe range. Indoor air has well-established limits:
CO₂ around 1,000 ppm marks poor ventilation, and PM2.5 has official AQI
breakpoints. Occupants need an instruction ("open a window"), not a score.

## Decision

- Each metric has a raise threshold, a lower clear threshold and a hold time.
  An alert opens when the value stays above the raise threshold for the hold
  time, and clears when it stays at or below the clear threshold for the hold
  time.
- The evaluator is a pure function that maps (previous state, reading,
  thresholds) to (new state, events), with one state per (device, metric).
- Readings flagged as sensor warm-up never drive alerts. A missing-reading timer
  drives the *device offline* alert.

## Alternatives considered

- **Single threshold.** Flaps on and off when the value hovers at the limit.
- **Reuse SensorVigil's z-score detector.** Flags *unusual*, not *unhealthy*: a
  room that is always stuffy would never alert.

## Consequences

- Behaviour is predictable and explainable, and property-style tests can check
  that a hovering signal never flaps.
- Thresholds need sensible defaults and validation so an owner cannot set a
  clear value above the raise value.
