-- +goose Up

-- FR-25: a customer can close their account. Nothing is deleted (the
-- ledger, payments and audit log are records we must keep); closed_at
-- stops sign-in and new pay-ins.
ALTER TABLE users ADD COLUMN closed_at timestamptz;

-- +goose Down
ALTER TABLE users DROP COLUMN closed_at;
