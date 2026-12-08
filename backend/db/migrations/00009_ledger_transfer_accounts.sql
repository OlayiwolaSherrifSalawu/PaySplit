-- +goose Up

-- Money out needs two more system accounts:
--   transfers_in_flight: sent to the provider, outcome not known yet
--   external_payouts:    confirmed paid out of PaySplit to a bank account
-- A transfer moves salary -> in_flight when it starts, then in_flight ->
-- external_payouts on success, or back in_flight -> salary on failure.
ALTER TABLE ledger_accounts DROP CONSTRAINT ledger_accounts_kind_check;
ALTER TABLE ledger_accounts ADD CONSTRAINT ledger_accounts_kind_check
    CHECK (kind IN ('salary', 'wallet', 'provider_clearing', 'transfers_in_flight', 'external_payouts'));
ALTER TABLE ledger_accounts DROP CONSTRAINT ledger_accounts_check;
ALTER TABLE ledger_accounts ADD CONSTRAINT ledger_accounts_owner_check
    CHECK ((kind IN ('provider_clearing', 'transfers_in_flight', 'external_payouts')) = (owner_id IS NULL));
INSERT INTO ledger_accounts (kind) VALUES ('transfers_in_flight'), ('external_payouts');

-- +goose Down
DELETE FROM ledger_accounts WHERE kind IN ('transfers_in_flight', 'external_payouts');
ALTER TABLE ledger_accounts DROP CONSTRAINT ledger_accounts_owner_check;
ALTER TABLE ledger_accounts ADD CONSTRAINT ledger_accounts_check CHECK ((kind = 'provider_clearing') = (owner_id IS NULL));
ALTER TABLE ledger_accounts DROP CONSTRAINT ledger_accounts_kind_check;
ALTER TABLE ledger_accounts ADD CONSTRAINT ledger_accounts_kind_check CHECK (kind IN ('salary', 'wallet', 'provider_clearing'));
