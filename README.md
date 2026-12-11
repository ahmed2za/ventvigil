# VentVigil

[![CI](https://github.com/ahmed2za/ventvigil/actions/workflows/ci.yml/badge.svg)](https://github.com/ahmed2za/ventvigil/actions/workflows/ci.yml)

Indoor air quality, from the sensor to the screen. Each room gets a sensor
that measures CO₂, PM2.5, temperature and humidity. A Go backend takes the
readings over MQTT, stores them, raises alerts when a room needs fresh air,
and streams everything live to a web dashboard drawn as an architect's floor
plan.

Rooms outside their limits are hatched on the plan, more densely the worse
they get, with a text label and a symbol for each state, so the dashboard
never relies on colour alone.

![The dashboard: a floor plan with one room poor, one bad, one fair, two good and one without signal, the alert list, and the selected room's readings](docs/screenshot.png)

The Android app shows the same rooms and alerts on a phone, with a chart of
the last 24 hours for each room. It keeps the last state it saw, so it still
opens without a connection.

<img src="docs/android.png" width="600" alt="The Android app: the room list with three open alerts, and the living room's readings with a chart of the last 24 hours">

## Status

| Part                                                                | State                                                            |
| ------------------------------------------------------------------- | ---------------------------------------------------------------- |
| Go backend: MQTT ingest, alerts, REST API, live WebSocket           | Working, tested                                                  |
| Web dashboard (React, TypeScript)                                   | Working, tested                                                  |
| Device simulator (stands in for the hardware)                       | Working                                                          |
| Docker Compose deployment                                           | Working                                                          |
| Device certificates and mutual TLS                                  | Working, tested                                                  |
| Android app (Kotlin, Compose): live rooms and alerts, works offline | Working, tested                                                  |
| Push alerts on the phone                                            | Working, tested                                                  |
| ESP32 firmware ([details](firmware/README.md))                      | Working in QEMU, not tried on a board                            |
| BLE pairing in the app                                              | Planned ([ADR 0008](docs/adr/0008-android-architecture.md))      |
| Signed firmware updates, rolled out in stages                       | Working in QEMU, through the API only                            |

The project is built simulation-first ([ADR 0007](docs/adr/0007-simulation-first.md)).
The simulator stands in for a houseful of sensors, and the firmware runs in QEMU
against the real backend.

## Architecture

```mermaid
flowchart LR
  sim[Device simulator] -- MQTT over mutual TLS --> mq[(Mosquitto)]
  fw[ESP32 firmware] -- MQTT over mutual TLS --> mq
  mq --> be[Go backend]
  be --> pg[(PostgreSQL)]
  be -- REST + WebSocket --> ng[nginx]
  ng --> web[Web dashboard]
  ng --> app[Android app]
```

The backend follows ports and adapters
([ADR 0002](docs/adr/0002-go-backend-ports-and-adapters.md)). The domain
package uses the standard library only: reading validation, air-quality bands
(PM2.5 uses the EPA 2024 breakpoints), and an alert tracker with hysteresis,
so a CO₂ alert opens after two minutes above 1000 ppm and clears only after
two minutes below 900 ppm ([ADR 0006](docs/adr/0006-rule-based-alerts-with-hysteresis.md)).
A sensor that misses three intervals raises an offline alert. Services
coordinate the domain through interfaces; Postgres, MQTT, HTTP, Argon2id and
Prometheus are adapters wired in one place.

Some details:

- Readings are idempotent: the key is `(device, seq)`, so MQTT redeliveries
  are stored once.
- Each reading and the alert it changes are written in one transaction.
- Alerts survive restarts: open alerts and tracker state are restored at start-up.
- Every device has its own certificate. The broker refuses clients without one
  and lets a device publish only its own readings
  ([ADR 0003](docs/adr/0003-device-identity-mtls.md)). A stolen device can be
  revoked without touching the others.
- Firmware updates are signed and go to a tenth of the devices first. A device
  that cannot get a reading out on the new version goes back to the old one, and
  too many of those stop the rollout
  ([ADR 0005](docs/adr/0005-signed-ota-staged-rollout.md)).
- Migrations are embedded SQL with up and down steps, run by a one-shot
  `migrate` container before the backend starts.
- `/metrics` exposes readings by outcome, alerts, HTTP latency and live
  clients; logs are structured JSON.

The dashboard keeps its logic in pure, tested modules (`src/domain`,
`src/api`): a reducer for live state, the plan geometry, chart scales, and a
WebSocket client that reconnects with backoff. The plan is keyboard-navigable
with arrow keys, and every room has a full accessible name such as
"Living room, Poor, CO₂ 1,250 ppm, 1 open alert".

## Run it

You need Docker with Compose.

```sh
cp .env.example .env    # then change every value
docker compose up -d --build
```

Open <http://127.0.0.1:8000> and sign in with the owner email and password
from `.env`. The simulator registers six rooms and starts publishing within a
few seconds. Stop it with `docker compose stop devsim` and the rooms go
offline after three missed readings; start it again and the alerts clear.

To work on the dashboard with hot reload:

```sh
cd web
npm ci
npm run dev             # http://127.0.0.1:5173, proxies /api to the backend
```

### The Android app

Open `android/` in Android Studio, or with the stack running and an emulator
started:

```sh
cd android
./gradlew installDebug
```

The emulator reaches your machine at `10.0.2.2`, which is the default. For a
phone on USB, forward the port and build for that address instead:

```sh
adb reverse tcp:8000 tcp:8000
./gradlew installDebug -Pventvigil.server=http://127.0.0.1:8000
```

### Push alerts

Alerts can reach the phone while the app is closed. This goes through Firebase
Cloud Messaging ([ADR 0009](docs/adr/0009-android-push-notifications.md)), so
you need a free Firebase project of your own. In the
[Firebase console](https://console.firebase.google.com):

1. Create a project and add an Android app named `io.github.ahmed2za.ventvigil`.
2. Download `google-services.json` into `android/app/` and install the app again.
3. Under Project settings, Service accounts, generate a private key. Add it to
   `.env` and restart the backend:

```sh
printf "\nVENTVIGIL_FIREBASE_KEY='%s'\n" "$(cat path/to/key.json)" >> .env
docker compose up -d
```

Git ignores `.env` and `google-services.json`. Keep the key file outside the
repository and delete it once it is in `.env`.

## Tests

|          | Command                                                           | Coverage                     |
| -------- | ----------------------------------------------------------------- | ---------------------------- |
| Backend  | `cd backend && go test -race -p 1 -coverpkg=./internal/... ./...` | 92% (CI gate: 90%)           |
| Web      | `cd web && npm run coverage`                                      | 98% on logic (CI gate: 90%)  |
| Android  | `cd android && ./gradlew testDebugUnitTest koverVerifyDebug`      | 99% on logic (CI gate: 90%)  |
| Firmware | `ctest`, see [firmware/README.md](firmware/README.md)             | 100% on logic (CI gate: 90%) |

The Android logic is tested on the JVM, against a fake server; the screens and
the Room cache have tests that run on a device.
The Postgres and MQTT adapter tests run against real services in CI.
See [CONTRIBUTING.md](CONTRIBUTING.md) for the full list of checks.

## Repository layout

```text
backend/          Go service and device simulator
  cmd/            ventvigil (serve, migrate, healthcheck), devsim
  internal/
    domain/       rules and types, standard library only
    service/      use cases
    adapter/      postgres, mqtt, httpapi, pki, espimage, fcm, argon2id, metrics
    app/          configuration and wiring
web/              React dashboard, nginx config
android/          Kotlin app
firmware/         ESP32 program, C++
  components/core/  logic that also builds on a computer
  main/           network, sensors, certificates, updates
deploy/           broker configuration
docs/
  adr/            architecture decisions
  contracts/      MQTT and HTTP contracts
```

## Documentation

- [MQTT contract](docs/contracts/mqtt.md) and [HTTP contract](docs/contracts/http.md)
- [Architecture decisions](docs/adr/README.md)
- [Security](SECURITY.md), including the current known limits

## License

[MIT](LICENSE) © Ahmed Mutaz
