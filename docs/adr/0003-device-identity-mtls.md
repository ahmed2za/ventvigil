# 3. Per-device identity with on-device keys and mutual TLS

- **Status:** Accepted
- **Date:** 2026-12-08

## Context

A shared password for all devices means one leaked board compromises the fleet,
and username/password over MQTT gives no way to tie a reading to a specific
piece of hardware. Devices need individual, revocable identities.

## Decision

- The project runs its own private CA. The root key lives in a volume that
  only the one-shot `pki` container mounts; the backend holds an intermediate CA key used only to sign device certificates.
- During provisioning the device generates an ECDSA P-256 key pair on the
  device and sends only a certificate signing request (CSR).
- The backend signs the CSR only if it matches a one-time enrolment created by
  an authenticated owner, and it sets the subject to the device ID itself,
  ignoring whatever the CSR asks for.
- Mosquitto requires a client certificate, uses the certificate's common name as
  the MQTT identity, and an ACL lets each device publish to
  `devices/<id>/readings` and nothing else. The broker also uses that name as
  the client ID, so a device cannot take over another's session.
- Revocation is published as a CRL that the broker loads (not built yet).

## Alternatives considered

- **Shared credentials or per-device passwords.** Simpler, but secrets have to be
  generated and moved around, and they are easy to leak and hard to rotate.
- **Backend generates the key and sends it to the device.** The private key then
  exists outside the device; rejected.
- **AWS IoT Core or another managed PKI.** Strong, but ties the project to a cloud
  account and hides the very mechanism this project exists to show.

## Consequences

- A stolen device can be cut off without touching any other device.
- The broker must reload its CRL after a revocation; until then a revoked device
  with a live connection stays connected. This window is documented in
  `SECURITY.md` and the backend also disconnects it through the broker.
- Certificate expiry and renewal must be handled; v1 issues one-year certificates
  and renewal is listed as a known limit.
