-- name: LockUserDestinations :exec
-- Serialises one customer's creates, so two at once can't both pass the
-- "at most N" count. Released at commit.
SELECT pg_advisory_xact_lock(hashtextextended('destinations|' || sqlc.arg(user_id)::text, 0));

-- name: CountActiveWallets :one
SELECT count(*) FROM wallets WHERE user_id = $1 AND archived_at IS NULL;

-- name: InsertWallet :one
INSERT INTO wallets (user_id, name, target_kobo) VALUES ($1, $2, $3)
RETURNING id, name, target_kobo;

-- name: ListWallets :many
-- Balance is the sum of the wallet's ledger postings.
SELECT w.id, w.name, w.target_kobo,
       COALESCE((SELECT SUM(p.amount) FROM ledger_accounts a JOIN postings p ON p.account_id = a.id
                 WHERE a.kind = 'wallet' AND a.owner_id = w.id), 0)::bigint AS balance_kobo
FROM wallets w
WHERE w.user_id = $1 AND w.archived_at IS NULL
ORDER BY w.created_at, w.id;

-- name: GetWalletForUpdate :one
SELECT id, name, target_kobo FROM wallets
WHERE id = $1 AND user_id = $2 AND archived_at IS NULL
FOR UPDATE;

-- name: UpdateWallet :one
UPDATE wallets SET name = $3, target_kobo = $4
WHERE id = $1 AND user_id = $2 AND archived_at IS NULL
RETURNING id, name, target_kobo;

-- name: ArchiveWallet :exec
UPDATE wallets SET archived_at = $3 WHERE id = $1 AND user_id = $2;

-- name: CountActiveBeneficiaries :one
SELECT count(*) FROM beneficiaries WHERE user_id = $1 AND archived_at IS NULL;

-- name: InsertBeneficiary :one
INSERT INTO beneficiaries (user_id, bank_code, bank_name, account_number, account_name)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, bank_code, bank_name, account_number, account_name;

-- name: ListBeneficiaries :many
SELECT id, bank_code, bank_name, account_number, account_name FROM beneficiaries
WHERE user_id = $1 AND archived_at IS NULL ORDER BY created_at, id;

-- name: ArchiveBeneficiary :execrows
UPDATE beneficiaries SET archived_at = $3 WHERE id = $1 AND user_id = $2 AND archived_at IS NULL;
