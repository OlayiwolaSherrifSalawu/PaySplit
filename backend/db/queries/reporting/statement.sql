-- name: StatementOpening :one
-- The customer's money (salary account plus wallets) before the period.
SELECT COALESCE(SUM(p.amount), 0)::bigint AS opening
FROM postings p
JOIN ledger_accounts la ON la.id = p.account_id
JOIN journal_entries je ON je.id = p.entry_id
WHERE ((la.kind = 'salary' AND la.owner_id = @user_id::uuid)
    OR (la.kind = 'wallet' AND la.owner_id IN (SELECT wl.id FROM wallets wl WHERE wl.user_id = @user_id::uuid)))
  AND je.created_at < @from_at::timestamptz;

-- name: StatementLines :many
-- One line per posting on the customer's accounts in [from, to), oldest
-- first. A move between their own accounts (a wallet allocation, a
-- withdrawal) is two lines: out of one, into the other.
SELECT je.created_at,
       (CASE WHEN je.kind = 'transfer_out' AND t.reference IS NOT NULL THEN t.reference ELSE je.reference END)::text AS reference,
       (CASE la.kind WHEN 'salary' THEN 'Salary account' ELSE 'Wallet: ' || COALESCE(w.name, '') END)::text AS account,
       (CASE je.kind
           WHEN 'salary_in' THEN (CASE WHEN sp.provider_reference LIKE 'SIM-%' THEN 'Salary received (test pay-in)' ELSE 'Salary received' END)
           WHEN 'split_wallet' THEN 'To ' || COALESCE(sl.destination_label, '')
           WHEN 'transfer_out' THEN 'Transfer to ' || COALESCE(t.account_name, '')
           WHEN 'transfer_failed' THEN 'Refund: transfer to ' || COALESCE(t.account_name, '') || ' failed'
           WHEN 'transfer_reversed' THEN 'Reversal: transfer to ' || COALESCE(t.account_name, '') || ' returned'
           WHEN 'wallet_withdraw' THEN 'Moved from ' || COALESCE(ew.name, '') || ' to salary'
           ELSE je.memo
       END)::text AS description,
       p.amount
FROM postings p
JOIN ledger_accounts la ON la.id = p.account_id
JOIN journal_entries je ON je.id = p.entry_id
LEFT JOIN wallets w ON la.kind = 'wallet' AND w.id = la.owner_id
LEFT JOIN transfers t ON je.kind IN ('transfer_out', 'transfer_failed', 'transfer_reversed')
    AND t.id::text = split_part(je.reference, ':', 2) AND t.user_id = @user_id::uuid
LEFT JOIN split_lines sl ON sl.entry_id = je.id
-- an admin's simulated pay-in has a SIM- reference: label it a test (FR-32)
LEFT JOIN salary_payments sp ON sp.entry_id = je.id
-- the wallet on the other side of a withdrawal, for the salary line's words
LEFT JOIN LATERAL (
    SELECT w2.name FROM postings p2
    JOIN ledger_accounts la2 ON la2.id = p2.account_id AND la2.kind = 'wallet'
    JOIN wallets w2 ON w2.id = la2.owner_id
    WHERE p2.entry_id = je.id LIMIT 1
) ew ON true
WHERE ((la.kind = 'salary' AND la.owner_id = @user_id::uuid)
    OR (la.kind = 'wallet' AND la.owner_id IN (SELECT wl.id FROM wallets wl WHERE wl.user_id = @user_id::uuid)))
  AND je.created_at >= @from_at::timestamptz AND je.created_at < @to_at::timestamptz
ORDER BY je.created_at, je.id, p.id;

-- name: CustomerName :one
SELECT (first_name || ' ' || last_name)::text AS name FROM users WHERE id = $1;
