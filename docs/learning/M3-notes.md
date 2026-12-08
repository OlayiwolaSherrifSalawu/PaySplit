# M3 notes: the ledger and money coming in

## What we built

| Piece | Where | One line |
|---|---|---|
| Money helpers | `internal/shared/money` | Naira text ↔ integer kobo. No floats anywhere. |
| Sealed ID | `internal/shared/sealed` | AES-256-GCM, so the BVN/NIN can wait in a job without being readable. |
| Ledger | `internal/ledger`, migration 00006 | Double-entry accounts, entries and postings. Balanced and append-only, enforced by the database. |
| Monnify adapter | `payments/adapters/monnify` | Salary accounts, bank list, name lookup, webhook signature and parsing. |
| Salary accounts | `payments/app/provision.go` | A job queued by KYC approval creates the account. Safe to run twice. |
| Money in | `payments/app/money_in.go` | Signed webhook → one ledger entry + one payment row + one email, exactly once. |
| Admin pay-in | `payments/adapters/http/money.go` | Builds and signs a Monnify-shaped event, then runs it through the same path as a real one. |
| Wallets, beneficiaries | `internal/destinations`, migration 00008 | Pots with targets and derived balances. Bank accounts whose names the bank confirms. |
| Screens | `web/src/pages/{Dashboard,Wallets,Beneficiaries}.tsx`, `admin/AdminHome.tsx` | Salary account card, wallets, beneficiaries, pay-in form. |

## 1. Money is integer kobo

- **Why not float64?** Binary floating point can't represent 0.1 exactly: `0.1 + 0.2 = 0.30000000000000004`. Over thousands of splits those errors add up, and someone's balance is wrong by a kobo. With integers, every sum is exact.
- **Parsing:**
  - `ParseNaira("5000.5")` reads the digits with a regex and `strconv.ParseInt`, giving `5000*100 + 50`.
  - It rejects `-5`, `1e3`, `1,000`, `" 5"`, `1.234` and `0`.
  - At most 13 naira digits keeps us far below int64's limit.
- **Display:** the server sends `balanceKobo` (for logic) and `balance: "5,000.50"` (for display). The browser never does money arithmetic.
- **Webhook amounts:** Monnify sends `amountPaid: 5000.50` as a JSON number. We decode it into `json.Number` (the literal text), never `float64`, then parse that text.

## 2. The double-entry ledger

- **Every money movement is one journal entry** with two or more **postings** (signed kobo) that **sum to zero**.
  - Money is never created or destroyed, only moved.
  - A salary pay-in is `provider_clearing −X`, `salary(user) +X`.
- **Balances are derived:** `SUM(amount)` over an account's postings. No `balance` column can drift from the history, because there isn't one.
- **The rule is enforced twice:**
  1. **Go:** `Entry.Validate()` requires at least 2 postings, none 0, no account twice, and a zero sum. The sum uses `big.Int`, so an overflow can't wrap round to 0.
  2. **Postgres:** a `CONSTRAINT TRIGGER … DEFERRABLE INITIALLY DEFERRED` re-checks each entry **at COMMIT**.
     - It must be deferred because the postings are inserted one by one: after the first insert the entry is briefly unbalanced.
     - The test `TestUnbalancedRejectedByDatabase` inserts raw SQL that bypasses Go, and the commit fails.
- **Append-only:** triggers refuse UPDATE and DELETE on entries, postings and salary payments. A mistake is fixed with a new **reversing entry** (M4 uses this for failed transfers), never by editing history.
- **The `reference` is unique** (e.g. `salary:monnify:MNFY|…`), so the same real-world event can't be posted twice.
- **Savepoints:** `Post` calls `Begin` on the caller's transaction, which creates a savepoint. If the insert fails as a duplicate, only the savepoint rolls back and the caller's transaction stays usable.

## 3. Salary accounts (FR-07)

1. When KYC approves, it enqueues `payments.provision_account` **in the same transaction** as the approval (transactional outbox).
2. The worker calls Monnify to reserve an account, with `accountReference` = our user ID.
3. **Monnify requires the BVN or NIN, and we don't store it.**
   - KYC puts it in the job **sealed**: AES-256-GCM, with the key derived from `ID_HASH_KEY` plus a "seal" label.
   - The job row is deleted once the account exists.
   - A test checks that the plain NIN is not in the payload.
4. **Idempotent:** the job queue is at-least-once, so the handler may run twice.
   - If we already have the account, the job is done.
   - If Monnify already made it (we crashed after its reply), it answers **422 "same reference"**, and we GET the existing account.

## 4. Money in: the webhook (FR-28)

`POST /api/webhooks/monnify`, in order:

1. **Read at most 64 KB.** Anything bigger gets a 413.
2. **Verify `monnify-signature`:** hex HMAC-SHA512 of the **raw bytes**, with the Monnify secret, compared with `hmac.Equal` (constant time). This happens *before* parsing. Missing or wrong → **401**.
3. **Parse.** Only `SUCCESSFUL_TRANSACTION`, `RESERVED_ACCOUNT`, `PAID` and `NGN` count. Anything else → **200 "ignored"**.
4. **One transaction:**
   - Find the account. An unknown account → 200 `unknown_account`, logged as an error.
   - **Post the ledger entry.** Its unique reference is the idempotency gate.
   - Insert the `salary_payments` row: `UNIQUE(provider, provider_reference)`, a second lock on the same door.
   - Queue the "salary received" email.
5. **Replies:** 200 for credited, duplicate, ignored or unknown. **5xx only when we failed**, because then we *want* Monnify to retry.

**Why it can't double-credit, even with two deliveries at the same moment:**
- Both transactions try to insert the same `journal_entries.reference`.
- Postgres makes the second wait on the unique index until the first commits, then raises 23505.
- The second becomes `duplicate` and writes nothing.
- `TestConcurrentDuplicateWebhooksCreditOnce` fires 5 copies at once and the balance is credited exactly once.

## 5. The simulated pay-in (FR-32)

- **Why simulate?** Paystack refused virtual accounts, and Monnify's sandbox has no API to send money into a reserved account (its web simulator is blocked by Cloudflare).
- **How it works:** the admin enters an email and an amount. The server:
  1. finds the customer (404 if none);
  2. checks **KYC eligibility**: 403 `kyc_required`;
  3. checks a salary account exists: 409 `no_salary_account`;
  4. builds a Monnify-shaped event with reference `SIM-<uuid>` and **signs it with the Monnify secret**;
  5. calls `HandleWebhook`, the same function as the public route.
- So the demo exercises signature checking, parsing, idempotency, the ledger and the email, with no special-case code.

## 6. Wallets and beneficiaries (FR-09/10/12/13)

- **Wallets:**
  - Name (1–40 characters, unique per customer ignoring case), optional target. At most 10.
  - Each has a ledger account, so its balance is derived like everything else.
  - **Archive, don't delete:** a wallet that holds money can't be archived (409), so money never becomes invisible. The wallet row is locked (`FOR UPDATE`) during the check.
- **Beneficiaries:**
  - A 10-digit NUBAN and a bank from the provider's list.
  - "Check account" asks the bank for the holder's name. **Save looks it up again on the server.** The browser can't even send a name: an unknown JSON field gets 400.
  - At most 20, and each account once per customer.
- **Limits under concurrency:** a per-customer `pg_advisory_xact_lock` wraps count-then-insert, so two simultaneous creates can't both slip under the cap.
- No KYC is needed for either: they're configuration. Moving money into or out of them (M4) will need it.

## Likely interview questions

1. *Why double-entry instead of a `balance` column?* Every kobo has a source and a destination. Balances are re-derivable, history can be audited, and the sum-to-zero rule catches bugs.
2. *Why check the balance rule in the database too?* Go code can have bugs, and someone can run manual SQL. The deferred trigger is the last line of defence.
3. *Webhook delivered twice?* The unique reference makes the second a no-op. *At the same time?* The unique index serialises them, and the test proves it.
4. *Why verify the signature on raw bytes before parsing?* Re-encoding parsed JSON can change the bytes, so the signature would no longer match. And we don't want to run any parsing code on untrusted input.
5. *Why reply 200 to an event you ignored?* Anything else makes the provider retry for days. Reply 5xx only when *we* failed.
6. *Where's the NIN?* It isn't stored. It's sealed in the job only until the account is made.
7. *Could the admin pay-in be abused?* Admin role only, eligible customers only, at most ₦10m, every pay-in logged with the admin's ID, and the reference is marked `SIM-`.

## Known limits (honest list)

- **We don't confirm webhooks with Monnify's transaction API.** Simulated payments don't exist there, so the HMAC signature is our trust anchor.
  - Production would also re-query each transaction and allow-list Monnify's webhook IP.
- **Account-name lookups aren't rate-limited per customer yet**, so names could be enumerated. Add a per-user limit in M4.
- **Bank list cached in memory** (24 h) on a single instance.
- **Admin pay-in shows 404 for any lookup failure**, even a database error. Logged, but the message is misleading.
- **The M2 demo customer's provision job has no sealed ID**, so it goes dead. Demo M3 with a newly registered customer.
- **The Monnify sandbox truncates the account name** ("Joh"). We show what the bank returns.

## Quiz results

_(to be done after submission, together with the M2 quiz)_
