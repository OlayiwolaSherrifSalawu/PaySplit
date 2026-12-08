-- name: WalletActivity :one
-- A wallet's lifetime totals (FR-10): allocated in by splits, moved back
-- to salary. owned is false when the wallet isn't this customer's.
SELECT
    EXISTS (SELECT 1 FROM wallets w WHERE w.id = @wallet_id::uuid AND w.user_id = @user_id::uuid) AS owned,
    (SELECT COALESCE(SUM(p.amount), 0) FROM postings p
     JOIN ledger_accounts la ON la.id = p.account_id AND la.kind = 'wallet' AND la.owner_id = @wallet_id::uuid
     JOIN journal_entries je ON je.id = p.entry_id AND je.kind = 'split_wallet')::bigint AS allocated,
    (SELECT COALESCE(-SUM(p.amount), 0) FROM postings p
     JOIN ledger_accounts la ON la.id = p.account_id AND la.kind = 'wallet' AND la.owner_id = @wallet_id::uuid
     JOIN journal_entries je ON je.id = p.entry_id AND je.kind = 'wallet_withdraw')::bigint AS moved_back;

-- name: BeneficiaryActivity :one
-- What has reached a beneficiary, and what is still on its way (FR-13).
-- Transfers reach a beneficiary through the split rule that made them.
SELECT
    EXISTS (SELECT 1 FROM beneficiaries b WHERE b.id = @beneficiary_id::uuid AND b.user_id = @user_id::uuid) AS owned,
    COALESCE(SUM(t.amount_kobo) FILTER (WHERE t.status = 'success'), 0)::bigint AS sent,
    COALESCE(SUM(t.amount_kobo) FILTER (WHERE t.status = 'pending'), 0)::bigint AS pending
FROM transfers t
JOIN split_lines l ON l.id = t.split_line_id
JOIN split_rules r ON r.id = l.rule_id
WHERE r.beneficiary_id = @beneficiary_id::uuid AND t.user_id = @user_id::uuid;
