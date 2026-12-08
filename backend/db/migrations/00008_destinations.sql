-- +goose Up

-- Wallets (FR-09/10): named pots inside PaySplit, each with its own ledger
-- account. Its balance is derived from the ledger, never stored here.
-- Archived instead of deleted: the ledger keeps referring to it.
CREATE TABLE wallets (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id),
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 40),
    target_kobo bigint CHECK (target_kobo > 0),
    archived_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
-- Names are unique per customer, ignoring case, among active wallets.
CREATE UNIQUE INDEX wallets_user_name_key ON wallets (user_id, lower(name)) WHERE archived_at IS NULL;

-- Beneficiaries (FR-12/13): bank accounts the customer pays out to. The name
-- is what the bank returned, never what the customer typed.
CREATE TABLE beneficiaries (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id),
    bank_code      text NOT NULL,
    bank_name      text NOT NULL,
    account_number text NOT NULL CHECK (account_number ~ '^[0-9]{10}$'),
    account_name   text NOT NULL,
    archived_at    timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX beneficiaries_user_account_key ON beneficiaries (user_id, bank_code, account_number) WHERE archived_at IS NULL;

-- +goose Down
DROP TABLE beneficiaries;
DROP TABLE wallets;
