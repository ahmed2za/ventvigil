# 4. BLE provisioning with ESP-IDF's protocol and a proof-of-possession code

- **Status:** Proposed
- **Date:** 2026-12-08

## Context

A new device has no network and no identity. The phone is the only thing that
can reach it, over Bluetooth Low Energy, and the link must not leak Wi-Fi
credentials to a nearby attacker.

## Decision

- Use ESP-IDF's `network_provisioning` component over BLE with security scheme 2
  (SRP6a key exchange, AES-GCM session). The proof-of-possession is a code
  printed on the device label.
- Add one custom endpoint to the same secure session for the CSR exchange of
  ADR 3, so the certificate request never travels outside the encrypted channel.
- On Android, use Espressif's open-source provisioning library for the session
  and implement the custom endpoint on top of it.
- The device's provisioning state machine (unprovisioned, session, Wi-Fi
  joined, enrolled, active) is plain C++ tested on the host.

## Alternatives considered

- **SoftAP provisioning (phone joins the device's Wi-Fi).** Works without BLE,
  but disrupts the phone's connection and is a worse experience.
- **A custom BLE protocol.** Rolling our own key exchange is exactly the kind of
  cryptography that should not be rolled by hand.
- **Hard-coding Wi-Fi in the firmware.** Not a product.

## Consequences

- Wokwi does not simulate BLE, so this flow is proven by protocol tests on both
  ends and runs end to end only on real hardware. Stated in the README.
- The label code must be random per device; a fixed code would defeat it.
