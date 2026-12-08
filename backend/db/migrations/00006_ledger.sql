-- +goose Up

-- Double-entry ledger. Every movement of money is one journal entry with two
-- or more postings whose amounts sum to zero: money is never created or lost,
-- only moved between accounts. Balances are never stored; an account's
-- balance is the sum of its postings, so it can't drift from the history.
--
-- Sign convention: a posting's amount is signed. For a customer account
-- (salary, wallet) positive means money in. provider_clearing is the system
-- account for money that arrived through the provider; it goes negative as
-- salaries come in, mirroring what customers are owed.
CREATE TABLE ledger_accounts (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind       text NOT NULL CHECK (kind IN ('salary', 'wallet', 'provider_clearing')),
    owner_id   uuid,  -- the user (salary) or wallet (wallet); NULL for system accounts
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'provider_clearing') = (owner_id IS NULL))
);
-- One account per owner and kind, and one of each system account.
CREATE UNIQUE INDEX ledger_accounts_owner_key ON ledger_accounts (kind, owner_id) WHERE owner_id IS NOT NULL;
CREATE UNIQUE INDEX ledger_accounts_system_key ON ledger_accounts (kind) WHERE owner_id IS NULL;
INSERT INTO ledger_accounts (kind) VALUES ('provider_clearing');

CREATE TABLE journal_entries (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Unique business reference, e.g. "salary:monnify:<transaction ref>".
    -- Posting the same event twice fails here: a second layer of idempotency.
    reference  text NOT NULL UNIQUE,
    kind       text NOT NULL,
    memo       text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE postings (
    id         bigserial PRIMARY KEY,
    entry_id   uuid NOT NULL REFERENCES journal_entries (id),
    account_id uuid NOT NULL REFERENCES ledger_accounts (id),
    amount     bigint NOT NULL CHECK (amount <> 0), -- kobo, signed
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX postings_account_idx ON postings (account_id);
CREATE INDEX postings_entry_idx ON postings (entry_id);

-- History is append-only: a mistake is corrected by a new reversing entry,
-- never by editing or deleting an old one.
-- +goose StatementBegin
CREATE FUNCTION ledger_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION '% is append-only', TG_TABLE_NAME;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE TRIGGER journal_entries_append_only BEFORE UPDATE OR DELETE ON journal_entries
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();
CREATE TRIGGER postings_append_only BEFORE UPDATE OR DELETE ON postings
    FOR EACH ROW EXECUTE FUNCTION ledger_append_only();

-- The balance rule, enforced by the database at COMMIT (DEFERRABLE INITIALLY
-- DEFERRED): an entry's postings are inserted one by one, so the check can
-- only run once they are all in. Go validates first; this catches anything
-- that bypasses Go (a bug, a manual SQL fix).
-- +goose StatementBegin
CREATE FUNCTION ledger_entry_balanced() RETURNS trigger AS $$
DECLARE
    total numeric;
    n     int;
BEGIN
    SELECT COALESCE(SUM(amount), 0), COUNT(*) INTO total, n FROM postings WHERE entry_id = NEW.entry_id;
    IF n < 2 OR total <> 0 THEN
        RAISE EXCEPTION 'journal entry % is unbalanced (% postings, sum %)', NEW.entry_id, n, total;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER postings_balanced AFTER INSERT ON postings
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION ledger_entry_balanced();

-- +goose Down
DROP TABLE postings;
DROP TABLE journal_entries;
DROP TABLE ledger_accounts;
DROP FUNCTION ledger_entry_balanced();
DROP FUNCTION ledger_append_only();
