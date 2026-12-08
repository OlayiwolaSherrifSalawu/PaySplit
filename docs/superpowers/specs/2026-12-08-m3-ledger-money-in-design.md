# M3 design: ledger and money coming in

**Status:** scope approved by the user on 2026-12-08 ("go ahead with that scope"). Provider chosen by the user: **Monnify, with a simulated pay-in**.

## Why

Money correctness is what the brief grades most heavily: *"a smaller, correct, well-built slice"*. M3 builds the core that every later money feature stands on:

- a double-entry ledger that cannot be unbalanced;
- a salary account for each verified customer;
- a webhook that records each salary payment **exactly once**.

Wallets and beneficiaries come in lean, so M4's split engine has somewhere to send money.

## Goals

1. **Ledger:** accounts, journal entries and postings.
   - Every entry's postings sum to 0. This is checked in Go *and* enforced by a deferred database trigger at commit.
   - Entries and postings are append-only. Balances are always derived (`SUM(amount)`) and never stored.
2. **Salary account (FR-07):** when KYC approves, the `payments.provision_account` job (already queued by M2) creates a Monnify reserved account. The dashboard shows the bank, account number and balance.
3. **Money in (FR-28):**
   - `POST /api/webhooks/monnify` checks the `monnify-signature` (hex HMAC-SHA512 of the raw body with the Monnify secret key) **before parsing**.
   - It records a salary payment and a ledger entry in one transaction.
   - Duplicates are no-ops, because `salary_payments UNIQUE(provider, provider_reference)` and the entry's `reference` are both unique.
   - In the same transaction it queues a "salary received" email (FR-24).
4. **Admin pay-in (FR-32):** an admin enters a customer email and an amount.
   - Allowed only for an eligible customer (KYC approved, with a salary account).
   - The server builds a Monnify-shaped `SUCCESSFUL_TRANSACTION` body, signs it with the same secret, and passes it through **the same function the webhook route calls**. Signature check, parsing, deduplication and posting are therefore exactly the real path.
   - Reference: `SIM-<uuid>`.
5. **Wallets (FR-09/10):**
   - Create, list (with derived balance and target progress), rename or change the target, and archive (only when the balance is 0).
   - At most 10 per user. Each wallet has its own ledger account.
6. **Beneficiaries (FR-12/13):**
   - A bank list, plus an account-name lookup through Monnify (`GET /api/v2/disbursements/account/validate`; the v1 endpoint is deprecated).
   - Save re-resolves the name on the server, never trusting a name sent by the client. List and delete. At most 20 per user, and each (bank, account) once per user.

## Non-goals (M3)

- Splits, transfers out, the in-flight and payout accounts, and wallet → salary moves: M4.
- Transactions page, receipts, CSV and full admin pages: M5.
- Confirming each webhook with Monnify's transaction API before crediting. Simulated pay-ins don't exist at Monnify, so the HMAC signature is our trust anchor. Noted as a limit.

## Anti-goals

- **No floats for money anywhere.** Store kobo as `BIGINT`. Naira strings are parsed with integer maths: `"5000.5"` → 500050, and more than 2 decimals, a negative or a zero is rejected.
- **No stored balances.**
- **No credit without a verified signature.**
- **No full ID number stored in plain text** (see "ID for Monnify").

## Decisions

- **Contexts:**
  - `ledger`: a domain package with the entry rules, plus a Postgres adapter that posts entries using the caller's transaction.
  - `payments` (extended): salary account, webhook, pay-in.
  - `destinations` (new): wallets and beneficiaries.
  - Other contexts use the ledger through their own store ports, inside their own transactions, so a salary payment row and its ledger entry commit together.
- **Sign convention:** posting amounts are signed and sum to 0 per entry. A pay-in posts `provider_clearing −X` and `salary(user) +X`. A customer account's balance is the sum of its postings. `provider_clearing` is the system account for money held at the provider, and goes negative as money arrives.
- **Accounts:** `ledger_accounts(kind, owner_id)`. Kinds are `salary` (owner = user), `wallet` (owner = wallet) and `provider_clearing` (system, seeded). Partial unique indexes give one account per (kind, owner) and a single system account.
- **ID for Monnify:**
  - Monnify requires the BVN or NIN to reserve an account, but we keep only a keyed fingerprint.
  - KYC passes the number in the provision job's payload **sealed** with AES-256-GCM. The key comes from `ID_HASH_KEY` via SHA-256 with a "seal" label, which keeps it separate from the fingerprint key.
  - The job row is deleted when it succeeds. A dead job holds only ciphertext.
  - The shared stdlib-only package is `internal/shared/sealed`.
- **Provisioning is idempotent:**
  - `accountReference` = user ID. If we already have the account, the job is done.
  - Monnify answers a repeat reference with 422 "same reference", so we then `GET` the account.
  - The first account in Monnify's list is the one shown.
- **Webhook replies:**
  - 401 for a bad or missing signature.
  - 400 for an unparsable signed body.
  - 200 for everything else: processed, duplicate, ignored event type, or unknown account (logged as an error). The provider stops retrying either way.
  - Body limit is 64 KB.
- **Provider selection:** Monnify when `MONNIFY_API_KEY`, `MONNIFY_SECRET_KEY` and `MONNIFY_CONTRACT_CODE` are set (required in production). Otherwise a fake provider with deterministic account numbers and a fixed development webhook secret.

## Known limits (to say in the interview)

- No per-user cap on account-name lookups yet, so names could be enumerated. Rate-limit this in M4.
- Bank list is cached in memory for 24 h on a single instance.
- Webhooks aren't confirmed against Monnify's transaction API.
