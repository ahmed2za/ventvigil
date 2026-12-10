-- +goose Up
CREATE TABLE enrolments (
    device_id  text PRIMARY KEY REFERENCES devices (id) ON DELETE CASCADE,
    code_hash  bytea NOT NULL CHECK (length(code_hash) = 32),
    expires_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE enrolments;
