-- name: Transactions :many
-- The customer's transaction history (FR-21 to FR-23), read from the
-- ledger: one row per journal entry with a posting on their salary account
-- or one of their wallets, newest first. Labels come from snapshots
-- (split_lines.destination_label, transfers.account_name), so history
-- still reads right after a wallet or beneficiary is renamed or removed.
-- Keyset paging on (created_at, id). entry_id narrows to one row (detail).
SELECT x.* FROM (
    SELECT je.id, je.reference AS entry_reference, je.kind, je.created_at,
           m.amount_kobo, w.id AS wallet_id,
           COALESCE(w.name, '')::text AS wallet_name,
           COALESCE(sl.destination_label, '')::text AS line_label,
           sl.execution_id, sl.rule_id,
           COALESCE(se.trigger, '')::text AS run_trigger,
           COALESCE(sr.beneficiary_id, tl.beneficiary_id) AS beneficiary_id,
           t.id AS transfer_id,
           COALESCE(t.reference, '')::text AS transfer_reference,
           COALESCE(t.account_name, '')::text AS account_name,
           COALESCE(t.bank_name, '')::text AS bank_name,
           COALESCE(t.account_number, '')::text AS account_number,
           COALESCE(t.status, '')::text AS transfer_status,
           COALESCE(t.failure_reason, '')::text AS failure_reason,
           COALESCE(t.provider_reference, '')::text AS transfer_provider_reference,
           COALESCE(sp.provider_reference, '')::text AS salary_provider_reference,
           COALESCE(t.attempts, 0)::int AS attempts,
           t.last_attempt_at,
           (CASE
               WHEN je.kind <> 'transfer_out' THEN 'successful'
               WHEN t.status = 'success' THEN 'successful'
               ELSE COALESCE(t.status, 'pending')
           END)::text AS status,
           (CASE je.kind
               WHEN 'salary_in' THEN (CASE WHEN sp.provider_reference LIKE 'SIM-%' THEN 'Salary received (test pay-in)' ELSE 'Salary received' END)
               WHEN 'split_wallet' THEN 'To ' || COALESCE(sl.destination_label, '')
               WHEN 'transfer_out' THEN 'Transfer to ' || COALESCE(t.account_name, '')
               WHEN 'transfer_failed' THEN 'Refund: transfer to ' || COALESCE(t.account_name, '') || ' failed'
               WHEN 'transfer_reversed' THEN 'Reversal: transfer to ' || COALESCE(t.account_name, '') || ' returned'
               WHEN 'wallet_withdraw' THEN 'Moved from ' || COALESCE(w.name, '') || ' to salary'
               ELSE je.kind
           END)::text AS description
    FROM (
        SELECT p.entry_id, MAX(abs(p.amount))::bigint AS amount_kobo,
               (array_agg(la.owner_id) FILTER (WHERE la.kind = 'wallet'))[1]::uuid AS wallet_id
        FROM postings p
        JOIN ledger_accounts la ON la.id = p.account_id
        WHERE (la.kind = 'salary' AND la.owner_id = @user_id::uuid)
           OR (la.kind = 'wallet' AND la.owner_id IN (SELECT wl.id FROM wallets wl WHERE wl.user_id = @user_id::uuid))
        GROUP BY p.entry_id
    ) m
    JOIN journal_entries je ON je.id = m.entry_id
    LEFT JOIN wallets w ON w.id = m.wallet_id
    -- transfer-out|failed|reversed:<transfer id>
    LEFT JOIN transfers t ON je.kind IN ('transfer_out', 'transfer_failed', 'transfer_reversed')
        AND t.id::text = split_part(je.reference, ':', 2) AND t.user_id = @user_id::uuid
    LEFT JOIN split_lines sl ON sl.entry_id = je.id
    LEFT JOIN split_lines tsl ON tsl.id = t.split_line_id
    LEFT JOIN split_rules tl ON tl.id = tsl.rule_id
    LEFT JOIN split_executions se ON se.id = COALESCE(sl.execution_id, tsl.execution_id)
    LEFT JOIN split_rules sr ON sr.id = sl.rule_id
    LEFT JOIN salary_payments sp ON sp.entry_id = je.id
    WHERE je.kind IN ('salary_in', 'split_wallet', 'transfer_out', 'transfer_failed', 'transfer_reversed', 'wallet_withdraw')
) x
WHERE (sqlc.narg('entry_id')::uuid IS NULL OR x.id = sqlc.narg('entry_id')::uuid)
  AND (sqlc.narg('kind')::text IS NULL OR x.kind = sqlc.narg('kind')::text)
  AND (sqlc.narg('status')::text IS NULL OR x.status = sqlc.narg('status')::text)
  AND (sqlc.narg('wallet_id')::uuid IS NULL OR x.wallet_id = sqlc.narg('wallet_id')::uuid)
  -- wallets_only: anything in or out of any of the customer's wallets.
  AND (sqlc.narg('wallets_only')::bool IS NULL OR x.wallet_id IS NOT NULL)
  AND (sqlc.narg('beneficiary_id')::uuid IS NULL OR x.beneficiary_id = sqlc.narg('beneficiary_id')::uuid)
  AND (sqlc.narg('from_at')::timestamptz IS NULL OR x.created_at >= sqlc.narg('from_at')::timestamptz)
  AND (sqlc.narg('to_at')::timestamptz IS NULL OR x.created_at < sqlc.narg('to_at')::timestamptz)
  AND (sqlc.narg('pattern')::text IS NULL OR x.entry_reference ILIKE sqlc.narg('pattern')::text
       OR x.transfer_reference ILIKE sqlc.narg('pattern')::text OR x.description ILIKE sqlc.narg('pattern')::text)
  AND (sqlc.narg('after_at')::timestamptz IS NULL
       OR (x.created_at, x.id) < (sqlc.narg('after_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY x.created_at DESC, x.id DESC
LIMIT @row_limit::int;
