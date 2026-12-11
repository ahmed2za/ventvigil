# HTTP and WebSocket API, v1

Served by `ventvigil serve`. In the bundled deployment the browser reaches it
through nginx on the same origin, under `/api/`. Request bodies are JSON, at
most 16 KiB, and unknown fields are rejected. Firmware images are the exception. Every response carries
`Cache-Control: no-store`, `X-Content-Type-Options: nosniff` and
`Referrer-Policy: no-referrer`.

## Errors

Every error is `{"error": "<message>"}` with one of these statuses:

| Status | When                                                                           |
| ------ | ------------------------------------------------------------------------------ |
| 400    | Malformed JSON, or an invalid device id, room, range, owner, push token, CSR, firmware image or rollout |
| 401    | Missing, wrong, expired or signed-out token                                    |
| 404    | Unknown room, device or release                                                |
| 409    | The room or device already exists, or the device is revoked; the rollout cannot go on |
| 429    | Too many failed sign-ins; `Retry-After: 900`                                   |
| 500    | Anything else; details go to the log, not the client                           |

## Authentication

`POST /api/v1/sessions` with `{"email", "password"}` returns `201`:

```json
{ "token": "<id>.<secret>", "expires_at": "2026-12-16T10:00:00Z" }
```

Send it as `Authorization: Bearer <token>`. Tokens last 7 days. The server
stores only a SHA-256 of the secret and compares it in constant time. After 5
failed attempts in 15 minutes, by email or by client address, sign-in returns
`429`. `DELETE /api/v1/sessions` signs the token out (`204`).

## Endpoints

All of these need a token, except the three that devices call: the one that
trades a code for a certificate, and the two that fetch an update.

| Method and path                               | Body              | Success                                                     |
| --------------------------------------------- | ----------------- | ----------------------------------------------------------- |
| `PUT /api/v1/sessions/push-token`             | `{"token"}`       | `204`                                                       |
| `GET /api/v1/overview`                        |                   | `200` rooms, devices with their latest reading, open alerts |
| `GET /api/v1/devices/{id}/readings?from=&to=` |                   | `200 {"readings": [...]}`, oldest first, at most 48 h       |
| `POST /api/v1/rooms`                          | `{"id", "name"}`  | `201 {"id", "name"}`                                        |
| `POST /api/v1/devices`                        | `{"id", "room"}`  | `201 {"id", "room", "state"}`                               |
| `POST /api/v1/devices/{id}/enrolment`         |                   | `201 {"code", "expires_at"}`                                |
| `POST /api/v1/devices/{id}/revoke`            |                   | `204`                                                       |
| `POST /api/v1/devices/{id}/certificate`       | `{"code", "csr"}` | `201 {"certificate", "ca"}`                                 |
| `GET /api/v1/devices/{id}/update`             |                   | `200 {"version", "path"}`, or `204` if there is none        |
| `GET /api/v1/firmware/{sha256}`               |                   | `200`, the image                                            |
| `POST /api/v1/firmware`                       | the image         | `201 {"version", "sha256", "size", "uploaded_at"}`          |
| `GET /api/v1/firmware`                        |                   | `200 {"releases": [...]}`, newest first                     |
| `POST /api/v1/rollout`                        | `{"version", "budget"}` | `201` the rollout                                     |
| `GET /api/v1/rollout`                         |                   | `200` the latest rollout                                    |
| `POST /api/v1/rollout/advance`                |                   | `200` the rollout                                           |
| `POST /api/v1/rollout/halt`                   |                   | `200` the rollout                                           |

`from` and `to` are RFC 3339 timestamps. A device id matches `vv-` and 12
lowercase hex digits.

To enrol a device, the owner asks for a code, which works once and for 15
minutes. The device makes an ECDSA P-256 key, keeps it, and sends the code with
a PEM signing request. The answer holds its certificate chain, valid for a year,
and the CA to trust the broker by. The subject is always the device id, whatever
the request asks for.

Revoking a device is final. The broker drops it within seconds, its open alerts
clear, and it leaves the overview and any running rollout; its history stays.
Repeating the call is safe, and a `500` means the broker may not know yet, so
send it again.

An uploaded image may be up to 1700 KiB. It must be signed with the release key
(`VENTVIGIL_RELEASE_KEY`); its version, like `1.2.3`, is read from inside it and
must be new. A rollout offers it to 10% of the devices, then 50%, then all of
them, and only one runs at a time:

```json
{
  "version": "1.2.0",
  "percent": 10,
  "budget": 1,
  "state": "running",
  "started_at": "2026-12-11T10:00:00Z",
  "devices": [{ "device": "vv-000000000001", "outcome": "pending" }]
}
```

`state` is `running`, `halted` or `completed`, and `outcome` is `pending`,
`updated` or `failed`. A device has failed when it goes back to its old version,
or still reports it ten minutes after the backend first hears from it. When more
devices than `budget` (0 if left out) have failed, the rollout halts itself.
Advancing gets a `409` while a device that is online has yet to update, or fewer
than half of the stage have.

A push token is the address Firebase gives the phone, at most 1024 bytes. Each
session holds one, and signing out removes it.

A reading:

```json
{
  "device": "vv-000000000001",
  "seq": 1765274400,
  "measured_at": "2026-12-09T10:00:00Z",
  "warming_up": false,
  "values": {
    "co2": { "value": 1250, "level": "poor", "label": "poor" },
    "pm25": { "value": 6, "level": "good", "label": "good" },
    "temperature": { "value": 21.4, "level": "good", "label": "comfortable" },
    "humidity": { "value": 46, "level": "good", "label": "comfortable" }
  }
}
```

`level` is one of `good`, `fair`, `poor`, `bad`; `label` is a short reading
such as `moderate` or `too dry`. The server computes both, so every client
shows the same bands.

An alert: `{"id", "device", "metric", "value", "opened_at", "cleared_at"}`,
where `cleared_at` is `null` while the alert is open. `metric` is `co2`,
`pm25` or `offline`.

## Live events

`GET /api/v1/events` upgrades to a WebSocket. Browsers cannot set headers on a
WebSocket, so the client offers two subprotocols: `ventvigil.v1` and
`bearer.<token>`. The token never appears in a URL or an access log. The server
answers with `ventvigil.v1` and then sends one JSON message per event:

| `type`          | Payload   |
| --------------- | --------- |
| `reading`       | `reading` |
| `alert.opened`  | `alert`   |
| `alert.cleared` | `alert`   |

The server pings every 30 seconds. A client that falls behind is closed with
status 1013 (try again later) and should reconnect and reload the overview.

## Push messages

When `VENTVIGIL_FIREBASE_KEY` is set, every registered phone gets a Firebase data
message as an alert opens or clears. Its `event` field is the JSON of the
matching live event above, as a string.

## Operations

These are not under `/api/` and are not exposed by nginx.

| Path           | Purpose                             |
| -------------- | ----------------------------------- |
| `GET /healthz` | Process is up                       |
| `GET /readyz`  | Postgres and the MQTT broker answer |
| `GET /metrics` | Prometheus metrics                  |
