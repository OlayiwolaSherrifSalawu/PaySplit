-- +goose Up

-- FR-32: every simulated pay-in, with who sent it, to whom, how much, its
-- reference (the SIM- transaction reference the salary payment carries)
-- and what the webhook path answered. This table is the audit record for
-- pay-ins; it is append-only like the ledger.
CREATE TABLE admin_pay_ins (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id    uuid NOT NULL REFERENCES users (id),
    user_id     uuid NOT NULL REFERENCES users (id),
    amount_kobo bigint NOT NULL CHECK (amount_kobo > 0),
    reference   text NOT NULL UNIQUE,
    outcome     text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX admin_pay_ins_created_idx ON admin_pay_ins (created_at DESC);

CREATE TRIGGER admin_pay_ins_append_only BEFORE UPDATE OR DELETE ON admin_pay_ins
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

-- A pay-in finds its salary payment by reference alone.
CREATE INDEX salary_payments_reference_idx ON salary_payments (provider_reference);

-- +goose Down
DROP INDEX salary_payments_reference_idx;
DROP TABLE admin_pay_ins;
