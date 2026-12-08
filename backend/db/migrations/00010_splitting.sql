-- +goose Up

-- Split rules (FR-14 to FR-17): send a fixed amount or a percentage of each
-- salary to ONE destination, a wallet or a beneficiary.
CREATE TABLE split_rules (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id),
    wallet_id      uuid REFERENCES wallets (id),
    beneficiary_id uuid REFERENCES beneficiaries (id),
    amount_kind    text NOT NULL CHECK (amount_kind IN ('fixed', 'percent')),
    amount_kobo    bigint CHECK (amount_kobo > 0),
    percent_bps    bigint CHECK (percent_bps BETWEEN 1 AND 10000), -- 1 bp = 0.01%
    priority       int NOT NULL CHECK (priority BETWEEN 1 AND 999),
    status         text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'paused')),
    deleted_at     timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CHECK ((wallet_id IS NULL) <> (beneficiary_id IS NULL)),
    CHECK ((amount_kind = 'fixed' AND amount_kobo IS NOT NULL AND percent_bps IS NULL)
        OR (amount_kind = 'percent' AND percent_bps IS NOT NULL AND amount_kobo IS NULL))
);
-- One rule per destination (deleted rules don't count).
CREATE UNIQUE INDEX split_rules_wallet_key ON split_rules (wallet_id) WHERE deleted_at IS NULL AND wallet_id IS NOT NULL;
CREATE UNIQUE INDEX split_rules_beneficiary_key ON split_rules (beneficiary_id) WHERE deleted_at IS NULL AND beneficiary_id IS NOT NULL;
CREATE INDEX split_rules_user_idx ON split_rules (user_id) WHERE deleted_at IS NULL;

-- One run of the rules (FR-18/20). An automatic run belongs to exactly one
-- salary payment: the unique index makes a repeated job a no-op.
CREATE TABLE split_executions (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           uuid NOT NULL REFERENCES users (id),
    trigger           text NOT NULL CHECK (trigger IN ('auto', 'manual')),
    salary_payment_id uuid REFERENCES salary_payments (id),
    base_kobo         bigint NOT NULL CHECK (base_kobo >= 0),
    available_kobo    bigint NOT NULL CHECK (available_kobo >= 0),
    allocated_kobo    bigint NOT NULL CHECK (allocated_kobo >= 0 AND allocated_kobo <= available_kobo),
    created_at        timestamptz NOT NULL DEFAULT now(),
    CHECK ((trigger = 'auto') = (salary_payment_id IS NOT NULL))
);
CREATE UNIQUE INDEX split_executions_auto_key ON split_executions (salary_payment_id) WHERE trigger = 'auto';
CREATE INDEX split_executions_user_idx ON split_executions (user_id, created_at DESC);

-- Each rule's result in a run. The destination label is a snapshot, so
-- history still reads right after a wallet is renamed or archived.
CREATE TABLE split_lines (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    execution_id      uuid NOT NULL REFERENCES split_executions (id),
    position          int NOT NULL,
    rule_id           uuid NOT NULL REFERENCES split_rules (id),
    destination_kind  text NOT NULL CHECK (destination_kind IN ('wallet', 'beneficiary')),
    destination_label text NOT NULL,
    requested_kobo    bigint NOT NULL CHECK (requested_kobo >= 0),
    allocated_kobo    bigint NOT NULL CHECK (allocated_kobo >= 0),
    outcome           text NOT NULL CHECK (outcome IN ('allocated', 'skipped_insufficient_funds',
                          'skipped_nothing_to_allocate', 'skipped_destination_unavailable')),
    entry_id          uuid REFERENCES journal_entries (id),
    UNIQUE (execution_id, position),
    CHECK ((outcome = 'allocated') = (allocated_kobo > 0 AND entry_id IS NOT NULL))
);

CREATE TRIGGER split_executions_append_only BEFORE UPDATE OR DELETE ON split_executions
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();
CREATE TRIGGER split_lines_append_only BEFORE UPDATE OR DELETE ON split_lines
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

-- Money out to a beneficiary (owned by the payments context). reference is
-- OUR idempotency key, sent to the provider, which refuses a repeat. Status
-- only moves forward: pending -> success | failed, success -> reversed.
CREATE TABLE transfers (
    id                 uuid PRIMARY KEY,
    user_id            uuid NOT NULL REFERENCES users (id),
    split_line_id      uuid UNIQUE REFERENCES split_lines (id),
    reference          text NOT NULL UNIQUE,
    amount_kobo        bigint NOT NULL CHECK (amount_kobo > 0),
    bank_code          text NOT NULL,
    bank_name          text NOT NULL,
    account_number     text NOT NULL,
    account_name       text NOT NULL,
    status             text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'success', 'failed', 'reversed')),
    failure_reason     text NOT NULL DEFAULT '',
    provider_reference text NOT NULL DEFAULT '',
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX transfers_pending_idx ON transfers (created_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE transfers;
DROP TABLE split_lines;
DROP TABLE split_executions;
DROP TABLE split_rules;
