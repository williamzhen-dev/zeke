-- +goose Up
CREATE TABLE artists (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    name          text NOT NULL CHECK (name <> ''),
    email         text NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash text,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER set_updated_at BEFORE UPDATE ON artists
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Only hashes of session and link tokens are stored.
CREATE TABLE sessions (
    token_hash   bytea PRIMARY KEY,
    artist_id    uuid NOT NULL REFERENCES artists (id) ON DELETE CASCADE,
    last_seen_at timestamptz NOT NULL,
    expires_at   timestamptz NOT NULL
);
CREATE INDEX sessions_artist_id_idx ON sessions (artist_id);

CREATE TABLE password_tokens (
    token_hash bytea PRIMARY KEY,
    artist_id  uuid NOT NULL REFERENCES artists (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX password_tokens_artist_id_idx ON password_tokens (artist_id);

CREATE TABLE email_outbox (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind            text NOT NULL,
    artist_id       uuid NOT NULL REFERENCES artists (id) ON DELETE CASCADE,
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL,
    sent_at         timestamptz,
    failed_at       timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX email_outbox_pending_idx ON email_outbox (next_attempt_at)
    WHERE sent_at IS NULL AND failed_at IS NULL;

CREATE TABLE rate_limits (
    key        bytea PRIMARY KEY,
    hits       integer NOT NULL,
    expires_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE rate_limits;
DROP TABLE email_outbox;
DROP TABLE password_tokens;
DROP TABLE sessions;
DROP TABLE artists;
