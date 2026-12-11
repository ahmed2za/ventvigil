# Security

## Reporting a vulnerability

Please use GitHub's private vulnerability reporting on this repository
(Security tab, "Report a vulnerability"). Do not open a public issue. I aim to
reply within a week.

## What is protected today

- Owner passwords are hashed with Argon2id (64 MiB, 2 passes, 2 lanes).
- Session tokens are random; only a SHA-256 of the secret is stored, and it is
  compared in constant time. Tokens expire after 7 days and can be revoked.
- Failed sign-ins are rate-limited by email and by client address.
- The WebSocket token travels in a subprotocol, never in a URL.
- Each device has its own certificate, and the broker turns away anyone without
  one. A device can publish its own readings and nothing else (ADR 0003).
- A device makes its private key itself and sends only a signing request. The
  one-time code that allows it expires after 15 minutes, and only its SHA-256 is
  stored.
- The owner can revoke a device. The broker then refuses its certificate and the
  backend refuses its readings, for good.
- The root key is mounted only by the container that makes the certificates. The
  backend holds an issuing key, which cannot sign further authorities.
- Firmware updates are signed. The backend and the device both check the
  signature, and the device refuses anything older than what it runs (ADR 0005).
- SQL goes through parameterised queries only. Request bodies are size-limited
  and strictly decoded.
- The web app is served with a strict Content Security Policy (`'self'` only,
  no inline script or style) and `frame-ancestors 'none'`.
- The Android app talks plain HTTP only in debug builds, and only to a local
  server. Its session token is left out of backups and phone-to-phone transfers.
- Containers run as non-root: distroless for the backend, unprivileged nginx
  for the web app. Postgres and the MQTT broker are not published to the host.
- No secrets in the repository; `.env.example` holds placeholders only.

## Known limits

These are deliberate for the current stage and tracked in the ADRs:

- **A revoked device stays connected for about two seconds**, until the broker
  restarts with the new list. The backend already ignores its readings by then.
- **Certificates issued before revocation existed** are not on record, so the
  broker cannot refuse them. The backend still ignores their readings.
- **The device keeps its private key and the Wi-Fi password in plain flash.** Someone
  who holds the board can read them, so revoke a lost one. Production hardware would
  turn on flash encryption and secure boot.
- **Anyone who can reach the backend can download the firmware.** It holds no
  secrets.
- **Device certificates last a year** and are renewed only by enrolling again.
- **The backend port is published on loopback** (`127.0.0.1:8080`) for the Vite
  dev server and for `/metrics`. Anyone on the same machine can reach it and
  set `X-Forwarded-For`. Remove that mapping in any shared deployment.
- **No TLS on the web port.** Put a TLS-terminating proxy in front before
  exposing it beyond the local machine.
- **Push alerts pass through Google.** A message holds the device id, the metric
  and its value. Push stays off until you set a Firebase key (ADR 0009).
- **The Android session token is not encrypted at rest.** It sits in the app's
  private storage, so reading it takes a rooted phone.
- **One owner account**, created from environment variables at start-up.
- **ESLint stays on 9.x** until `eslint-plugin-jsx-a11y` supports ESLint 10.
