-- +goose Up
CREATE TABLE releases (
    version     text PRIMARY KEY,
    sha256      text NOT NULL UNIQUE CHECK (length(sha256) = 64),
    image       bytea NOT NULL,
    uploaded_at timestamptz NOT NULL
);

CREATE TABLE rollouts (
    id         bigserial PRIMARY KEY,
    version    text NOT NULL REFERENCES releases (version),
    percent    integer NOT NULL CHECK (percent BETWEEN 1 AND 100),
    budget     integer NOT NULL CHECK (budget >= 0),
    state      text NOT NULL CHECK (state IN ('running', 'halted', 'completed')),
    started_at timestamptz NOT NULL
);

CREATE UNIQUE INDEX rollouts_one_running ON rollouts (state) WHERE state = 'running';

CREATE TABLE rollout_devices (
    rollout_id bigint NOT NULL REFERENCES rollouts (id) ON DELETE CASCADE,
    device_id  text NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    position   integer NOT NULL,
    seen       timestamptz,
    outcome    text NOT NULL CHECK (outcome IN ('pending', 'updated', 'failed')),
    PRIMARY KEY (rollout_id, device_id)
);

-- +goose Down
DROP TABLE rollout_devices;
DROP TABLE rollouts;
DROP TABLE releases;
