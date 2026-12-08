-- +goose Up

-- FR-22, FR-28: every send attempt is counted before the provider is
-- called, with a safe summary of the last failure (never a raw body).
ALTER TABLE transfers
    ADD COLUMN attempts int NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    ADD COLUMN last_attempt_at timestamptz,
    ADD COLUMN last_error text NOT NULL DEFAULT '' CHECK (char_length(last_error) <= 200);

-- +goose Down
ALTER TABLE transfers DROP COLUMN attempts, DROP COLUMN last_attempt_at, DROP COLUMN last_error;
