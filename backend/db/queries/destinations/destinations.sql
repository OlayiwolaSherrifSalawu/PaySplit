-- name: LockUserDestinations :exec
-- Serialises one customer's creates, so two at once can't both pass the
-- "at most N" count. Released at commit.
SELECT pg_advisory_xact_lock(hashtextextended('destinations|' || sqlc.arg(user_id)::text, 0));

-- name: CountActiveWallets :one
SELECT count(*) FROM wallets WHERE user_id = $1 AND archived_at IS NULL;

-- name: InsertWallet :one
INSERT INTO wallets (user_id, name, target_kobo, category, description) VALUES ($1, $2, $3, $4, $5)
RETURNING id, name, target_kobo, category, description, created_at;

-- name: ListWallets :many
-- Balance is the sum of the wallet's ledger postings.
SELECT w.id, w.name, w.target_kobo, w.category, w.description, w.created_at,
       COALESCE((SELECT SUM(p.amount) FROM ledger_accounts a JOIN postings p ON p.account_id = a.id
                 WHERE a.kind = 'wallet' AND a.owner_id = w.id), 0)::bigint AS balance_kobo
FROM wallets w
WHERE w.user_id = $1 AND w.archived_at IS NULL
ORDER BY w.created_at, w.id;

-- name: GetWalletForUpdate :one
SELECT id, name, target_kobo, category, description, created_at FROM wallets
WHERE id = $1 AND user_id = $2 AND archived_at IS NULL
FOR UPDATE;

-- name: UpdateWallet :one
UPDATE wallets SET name = $3, target_kobo = $4, category = $5, description = $6
WHERE id = $1 AND user_id = $2 AND archived_at IS NULL
RETURNING id, name, target_kobo, category, description, created_at;

-- name: ArchiveWallet :exec
UPDATE wallets SET archived_at = $3 WHERE id = $1 AND user_id = $2;

-- name: CountActiveBeneficiaries :one
SELECT count(*) FROM beneficiaries WHERE user_id = $1 AND archived_at IS NULL;

-- name: InsertBeneficiary :one
INSERT INTO beneficiaries (user_id, bank_code, bank_name, account_number, account_name, nickname, category, narration)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, bank_code, bank_name, account_number, account_name, nickname, category, narration, created_at;

-- name: ListBeneficiaries :many
SELECT id, bank_code, bank_name, account_number, account_name, nickname, category, narration, created_at FROM beneficiaries
WHERE user_id = $1 AND archived_at IS NULL ORDER BY created_at, id;

-- name: ArchiveBeneficiary :execrows
UPDATE beneficiaries SET archived_at = $3 WHERE id = $1 AND user_id = $2 AND archived_at IS NULL;

-- name: UpdateBeneficiary :one
-- Bank and account number never change here: a different account is a new
-- beneficiary, so the bank lookup always runs for it.
UPDATE beneficiaries SET nickname = $3, category = $4, narration = $5
WHERE id = $1 AND user_id = $2 AND archived_at IS NULL
RETURNING id, bank_code, bank_name, account_number, account_name, nickname, category, narration, created_at;

-- name: WithdrawWallet :one
-- Which wallet a withdraw reference moved money out of, if it exists
-- (FR-11 retries). The wallet's ledger account is owned by the wallet id.
SELECT la.owner_id::uuid AS wallet_id FROM journal_entries je
JOIN postings p ON p.entry_id = je.id
JOIN ledger_accounts la ON la.id = p.account_id
WHERE je.reference = $1 AND la.kind = 'wallet';
