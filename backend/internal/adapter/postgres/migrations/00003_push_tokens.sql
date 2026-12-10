-- +goose Up
-- One phone per session. Signing out deletes the session and its token.
CREATE TABLE push_tokens (
    session_id text PRIMARY KEY REFERENCES sessions (id) ON DELETE CASCADE,
    token      text NOT NULL UNIQUE CHECK (length(token) BETWEEN 1 AND 1024)
);

-- +goose Down
DROP TABLE push_tokens;
