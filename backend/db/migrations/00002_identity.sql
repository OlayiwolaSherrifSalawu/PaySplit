-- +goose Up
-- Identity: customers and admins, sessions, single-use email tokens,
-- rate-limit counters and the append-only audit log.

CREATE TABLE users (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    first_name        text NOT NULL,
    last_name         text NOT NULL,
    email             citext NOT NULL UNIQUE, -- citext: Ada@X.com = ada@x.com
    password_hash     text NOT NULL,          -- Argon2id PHC string, never the password
    role              text NOT NULL DEFAULT 'customer' CHECK (role IN ('customer', 'admin')),
    email_verified_at timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

-- The cookie holds a random token; we store only its SHA-256, so a
-- database leak doesn't hand out working sessions.
CREATE TABLE sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   bytea NOT NULL UNIQUE,
    role         text NOT NULL,
    created_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL,
    expires_at   timestamptz NOT NULL,
    ip           text,
    user_agent   text
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

-- Verify-email and reset-password links. Single use (consumed_at) and short-lived.
CREATE TABLE email_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose     text NOT NULL CHECK (purpose IN ('verify_email', 'reset_password')),
    token_hash  bytea NOT NULL UNIQUE,
    expires_at  timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX email_tokens_user_idx ON email_tokens (user_id, purpose);

-- One row per rate-limited event (failed login, resend, ...), counted per window.
CREATE TABLE rate_events (
    id         bigserial PRIMARY KEY,
    action     text NOT NULL,
    key        citext NOT NULL,
    created_at timestamptz NOT NULL
);
CREATE INDEX rate_events_lookup_idx ON rate_events (action, key, created_at);

-- Who did what, when, from where. No FK on actor_user_id so history
-- outlives deleted users.
CREATE TABLE audit_events (
    id            bigserial PRIMARY KEY,
    actor_user_id uuid,
    actor_role    text,
    action        text NOT NULL,
    target_type   text,
    target_id     text,
    ip            text,
    user_agent    text,
    metadata      jsonb NOT NULL DEFAULT '{}',
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- The database itself refuses to rewrite history, even if app code has a bug.
-- +goose StatementBegin
CREATE FUNCTION audit_events_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_events is append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER audit_events_append_only
    BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();

-- +goose Down
DROP TABLE audit_events;
DROP FUNCTION audit_events_append_only();
DROP TABLE rate_events;
DROP TABLE email_tokens;
DROP TABLE sessions;
DROP TABLE users;
