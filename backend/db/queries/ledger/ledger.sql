-- name: EnsureOwnedAccount :one
-- Insert-or-get in one statement. DO UPDATE (a no-op) instead of DO NOTHING
-- so RETURNING also gives back the existing row.
INSERT INTO ledger_accounts (kind, owner_id) VALUES ($1, $2)
ON CONFLICT (kind, owner_id) WHERE owner_id IS NOT NULL DO UPDATE SET kind = EXCLUDED.kind
RETURNING id;

-- name: SystemAccount :one
SELECT id FROM ledger_accounts WHERE kind = $1 AND owner_id IS NULL;

-- name: OwnedAccount :one
SELECT id FROM ledger_accounts WHERE kind = $1 AND owner_id = $2;

-- name: InsertEntry :one
INSERT INTO journal_entries (reference, kind, memo) VALUES ($1, $2, $3) RETURNING id;

-- name: InsertPosting :exec
INSERT INTO postings (entry_id, account_id, amount) VALUES ($1, $2, $3);

-- name: Balance :one
SELECT COALESCE(SUM(amount), 0)::bigint FROM postings WHERE account_id = $1;

-- name: LockAccount :exec
SELECT id FROM ledger_accounts WHERE id = $1 FOR UPDATE;
