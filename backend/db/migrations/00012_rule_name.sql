-- +goose Up

-- FR-14: every rule has a name. Existing rules are named after their
-- destination so nothing is left blank.
ALTER TABLE split_rules ADD COLUMN name text NOT NULL DEFAULT '' CHECK (char_length(name) <= 60);
UPDATE split_rules r SET name = left(COALESCE(
    (SELECT w.name FROM wallets w WHERE w.id = r.wallet_id),
    (SELECT b.account_name FROM beneficiaries b WHERE b.id = r.beneficiary_id),
    'Rule'), 60);

-- +goose Down
ALTER TABLE split_rules DROP COLUMN name;
