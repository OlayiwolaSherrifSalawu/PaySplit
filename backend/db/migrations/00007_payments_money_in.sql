-- +goose Up

-- Each verified customer's own salary account at the provider (FR-07).
-- account_reference is our user ID, so the provider can't make two.
CREATE TABLE virtual_accounts (
    user_id           uuid PRIMARY KEY REFERENCES users (id),
    provider          text NOT NULL,
    account_reference text NOT NULL UNIQUE,
    bank_name         text NOT NULL,
    bank_code         text NOT NULL,
    account_number    text NOT NULL,
    account_name      text NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now()
);

-- Every salary payment received, once. UNIQUE(provider, provider_reference)
-- is the idempotency key: a webhook delivered twice (providers retry) can
-- only ever be recorded once. entry_id is the ledger entry that credited it.
CREATE TABLE salary_payments (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            uuid NOT NULL REFERENCES users (id),
    provider           text NOT NULL,
    provider_reference text NOT NULL,
    amount_kobo        bigint NOT NULL CHECK (amount_kobo > 0),
    paid_at            timestamptz NOT NULL,
    entry_id           uuid NOT NULL UNIQUE REFERENCES journal_entries (id),
    created_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_reference)
);
CREATE INDEX salary_payments_user_idx ON salary_payments (user_id, paid_at DESC);

CREATE TRIGGER salary_payments_append_only BEFORE UPDATE OR DELETE ON salary_payments
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

-- +goose Down
DROP TABLE salary_payments;
DROP TABLE virtual_accounts;
