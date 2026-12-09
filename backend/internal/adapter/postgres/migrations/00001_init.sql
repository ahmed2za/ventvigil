-- +goose Up
CREATE TABLE rooms (
    id   text PRIMARY KEY CHECK (id ~ '^[a-z0-9-]{1,32}$'),
    name text NOT NULL CHECK (length(name) BETWEEN 1 AND 64)
);

CREATE TABLE devices (
    id               text PRIMARY KEY CHECK (id ~ '^vv-[0-9a-f]{12}$'),
    room_id          text NOT NULL REFERENCES rooms (id),
    state            text NOT NULL CHECK (state IN ('active', 'revoked')),
    last_seen        timestamptz,
    firmware_version text NOT NULL DEFAULT '',
    uptime_s         bigint NOT NULL DEFAULT 0,
    free_heap_bytes  bigint NOT NULL DEFAULT 0,
    rssi             integer NOT NULL DEFAULT 0,
    reset_reason     text NOT NULL DEFAULT '',
    buffered         bigint NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE readings (
    device_id     text NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    seq           bigint NOT NULL CHECK (seq > 0),
    measured_at   timestamptz NOT NULL,
    received_at   timestamptz NOT NULL,
    co2           double precision NOT NULL,
    pm25          double precision NOT NULL,
    temperature_c double precision NOT NULL,
    humidity_pct  double precision NOT NULL,
    warming_up    boolean NOT NULL,
    PRIMARY KEY (device_id, seq)
);

CREATE INDEX readings_device_time ON readings (device_id, measured_at DESC);

CREATE TABLE alerts (
    id         bigserial PRIMARY KEY,
    device_id  text NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    metric     text NOT NULL CHECK (metric IN ('co2', 'pm25', 'offline')),
    value      double precision NOT NULL,
    opened_at  timestamptz NOT NULL,
    cleared_at timestamptz CHECK (cleared_at >= opened_at)
);

-- At most one open alert per device and metric.
CREATE UNIQUE INDEX alerts_one_open ON alerts (device_id, metric) WHERE cleared_at IS NULL;

-- +goose Down
DROP TABLE alerts;
DROP TABLE readings;
DROP TABLE devices;
DROP TABLE rooms;
