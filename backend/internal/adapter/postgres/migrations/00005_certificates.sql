-- +goose Up
CREATE TABLE certificates (
    serial     text PRIMARY KEY,
    device_id  text NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE INDEX certificates_device ON certificates (device_id);

-- +goose Down
DROP TABLE certificates;
