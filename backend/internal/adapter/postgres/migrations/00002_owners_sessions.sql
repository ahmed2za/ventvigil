-- +goose Up
CREATE TABLE owners (
    id            bigserial PRIMARY KEY,
    email         text NOT NULL UNIQUE CHECK (email = lower(email) AND length(email) <= 254),
    password_hash text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id          text PRIMARY KEY,
    secret_hash bytea NOT NULL CHECK (length(secret_hash) = 32),
    owner_id    bigint NOT NULL REFERENCES owners (id) ON DELETE CASCADE,
    expires_at  timestamptz NOT NULL
);

-- +goose Down
DROP TABLE sessions;
DROP TABLE owners;
