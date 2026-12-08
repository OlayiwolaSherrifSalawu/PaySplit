# M3 Ledger and Money In: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** a double-entry ledger, Monnify salary accounts, and an idempotent signed webhook with a simulated admin pay-in, plus lean wallets and beneficiaries.

**Architecture:**
- New `ledger` context: domain rules plus a Postgres adapter that posts on the caller's transaction.
- `payments` extended: provisioning job, webhook, pay-in, salary account view.
- New `destinations` context: wallets and beneficiaries.
- Shared stdlib-only helpers in `internal/shared/{money,sealed}`.

**Tech stack:**
- **Backend:** Go, chi, pgx/v5, sqlc v1.31.1, goose.
- **Web:** React + TS, TanStack Query, react-hook-form, Vitest.

**Spec:** `docs/superpowers/specs/2026-12-08-m3-ledger-money-in-design.md`

## Global Constraints

- **Money:** int64 kobo only, with no float64 anywhere on a money path. Naira strings are parsed with integer maths and allow at most 2 decimals.
- **Ledger:** every entry has at least 2 postings, none is 0, and they sum to 0. Entries and postings are append-only, and balances are derived.
- **Webhook:** verify `monnify-signature` (hex HMAC-SHA512 of the raw body, compared with `hmac.Equal`) before parsing. Body at most 64 KB.
- **Idempotency:** `salary_payments UNIQUE(provider, provider_reference)` and `journal_entries.reference UNIQUE`.
- **ID number:** never stored in plain text. The provision payload carries it sealed (AES-256-GCM).
- **Rules carried over:**
  - The architecture test must pass: no domain or app imports of platform, adapters or pgx.
  - Customer routes use `api.Group` plus `RequireRole`.
  - Unexpected errors are logged, then answered with a 500.
- **Tests:** `make -s test` from the repo root. The DB tests share one database, so each test creates its own users.

## Review Focus

1. A replayed webhook, and two copies arriving **at the same time**, each credit once.
2. A pay-in for a user without a salary account (not approved) is refused by the admin route. A webhook for an unknown account reference credits nobody.
3. Amount strings: `"0"`, `"-5"`, `"1.234"`, `"1e3"`, `" 5"` and a 20-digit overflow are all rejected.
4. Archiving a wallet that still holds money → 409. Saving a beneficiary uses the server-resolved name.
5. The provision job runs twice, or Monnify says "same reference": one account, and the job succeeds.

---

### Task 1: shared money and sealed helpers

**Files:** `backend/internal/shared/money/money.go` (+ test), `backend/internal/shared/sealed/sealed.go` (+ test)

- `money.ParseNaira(s string) (int64, error)`:
  - Accepts `^\d{1,13}(\.\d{1,2})?$` and rejects 0.
  - Errors: `ErrInvalidAmount`, `ErrNotPositive`.
- `money.FormatNaira(kobo int64) string` → `"5,000.50"`.
- `money.KoboToDecimal(kobo int64) string` → `"5000.50"` (provider format).
- `sealed.Seal(key []byte, plaintext string) (string, error)` and `sealed.Open(key []byte, s string) (string, error)`:
  - AES-256-GCM, with the key = SHA-256("paysplit-seal-v1" ‖ key).
  - Output: base64url(nonce ‖ ciphertext).
- **Tests:** `TestParseNaira` table (the Review Focus 3 cases, plus `"5000"`→500000, `"5000.5"`→500050, `"0.01"`→1), `TestFormatNaira`, `TestSealRoundTrip`, `TestOpenWrongKeyFails`, `TestSealIsRandomised`.

### Task 2: ledger

**Files:**
- `backend/db/migrations/00006_ledger.sql`
- `backend/db/queries/ledger/ledger.sql`
- `sqlc.yaml` entry (`ledgerdb`)
- `backend/internal/ledger/domain/entry.go`
- `backend/internal/ledger/adapters/postgres/ledger.go`
- `backend/internal/ledger/ledger_test.go`

**Schema:**
- `ledger_accounts(id uuid pk, kind text check in (salary, wallet, provider_clearing), owner_id uuid null, created_at)`.
  - Partial unique `(kind, owner_id) WHERE owner_id IS NOT NULL`, and `(kind) WHERE owner_id IS NULL`.
  - Seed one `provider_clearing` row.
- `journal_entries(id uuid pk, reference text unique, kind text, memo text, created_at)`.
- `postings(id bigserial, entry_id fk, account_id fk, amount bigint check <> 0)`, with an index on `account_id`.
- Append-only triggers on both tables.
- A deferred constraint trigger: at commit, the entry's postings must number at least 2 and sum to 0.

**Domain:**
- `Entry{Reference, Kind, Memo string; Postings []Posting}`, `Posting{AccountID uuid.UUID; Amount int64}`.
- `Validate() error`, with errors `ErrUnbalanced`, `ErrTooFewPostings`, `ErrZeroPosting`, `ErrNoReference`.

**Adapter** (takes `DBTX`):
- `EnsureAccount(ctx, db, kind, owner *uuid.UUID) (uuid.UUID, error)`
- `ProviderClearing(ctx, db) (uuid.UUID, error)`
- `Post(ctx, db, e) (uuid.UUID, error)`: validates first. A duplicate reference → `ErrDuplicateReference`.
- `Balance(ctx, db, accountID) (int64, error)`

**Tests:** domain table test; `TestPostAndBalance`; `TestUnbalancedRejectedByDatabase` (raw inserts bypassing Go, so the commit fails); `TestPostingsAppendOnly`; `TestDuplicateReference`.

### Task 3: Monnify adapter and fake

**Files:**
- `backend/internal/payments/adapters/monnify/{client.go, accounts.go, banks.go, webhook.go}` + `monnify_test.go` (httptest)
- `backend/internal/payments/adapters/fakebank/fake.go`

**Client:**
- `New(baseURL, apiKey, secretKey, contractCode string)`.
- The token is cached until expiry minus 60 s, behind a mutex. A 401 clears it.

**Methods:**
- `ReserveAccount(ctx, paymentsapp.ReserveRequest) (paymentsapp.VirtualAccount, error)`: a 422 "same reference" → GET by reference.
- `Banks(ctx) ([]Bank, error)`: cached for 24 h.
- `ResolveAccountName(ctx, bankCode, number) (string, error)`: v2 validate. Its "Invalid account details" → `ErrAccountNotFound`.

**Webhook helpers:**
- `VerifySignature(secret, body []byte, sig string) bool`
- `ParseEvent(body) (paymentsapp.PaymentEvent, error)`: returns `ErrIgnoredEvent` for anything other than a PAID, NGN, RESERVED_ACCOUNT `SUCCESSFUL_TRANSACTION`. `amountPaid` is parsed through `json.Number` → `money.ParseNaira`.
- `BuildEvent(accountRef, txRef string, kobo int64, paidOn time.Time) []byte`

**Tests:** reserve (happy path, and duplicate → get); resolve (found, not found); token reused across calls; signature (good, bad, missing); parse (good, ignored type, bad amount); `BuildEvent` round-trips through `ParseEvent`.

### Task 4: payments use cases

**Files:**
- `backend/db/migrations/00007_payments_money_in.sql`
- `db/queries/payments/payments.sql`
- `payments/app/{ports.go, provision.go, money_in.go, account.go}`
- postgres store
- `kyc/app/selfie.go` and `kyc/app/ports.go` (Applicant gains Email; the job payload gains name, email, idType and the sealed number)
- `backend/internal/payments/money_in_test.go`

**Schema:**
- `virtual_accounts(user_id pk fk users, provider, account_reference unique, bank_name, bank_code, account_number, account_name, created_at)`
- `salary_payments(id uuid pk, user_id fk, provider, provider_reference, amount_kobo bigint check > 0, paid_at, entry_id fk journal_entries, created_at, unique(provider, provider_reference))`

**Service:**
- `NewService(store, provider AccountProvider, sealKey []byte, now)`.
- `HandleProvisionJob(ctx, payload json.RawMessage) error`
- `ReceivePayment(ctx, PaymentEvent) (Outcome, error)` where Outcome is `credited`, `duplicate` or `unknown_account`:
  - one transaction: `GetVirtualAccountByRef`, insert the salary payment, post the ledger entry `salary:monnify:<ref>`, enqueue the "salary received" email.
  - A unique violation → duplicate. The transaction rolls back and nothing is posted.
- `SalaryAccount(ctx, userID) (AccountView, error)`: `{status: pending|ready, bankName, accountNumber, accountName, balanceKobo, balance (formatted), recentPayments[5]}`.
- `PayIn(ctx, userID, amount string) (Outcome, error)`: `ErrNoSalaryAccount` if no account. It builds and signs the event, then goes through `HandleWebhook`.
- `HandleWebhook(ctx, body []byte, sig string) (Outcome, error)`: `ErrBadSignature`, or `ErrBadPayload`. An ignored event → `Outcome "ignored"`.
  - Takes a `WebhookCodec` port: Verify, Parse, Build.

**Tests:**
- `TestProvisionCreatesAccountOnce` (twice → one row, the provider is called once).
- `TestProvisionOpensSealedID` (the fake sees the real number).
- `TestWebhookCreditsOnce`.
- `TestConcurrentDuplicateWebhooksCreditOnce` (2 goroutines → balance = X).
- `TestUnknownAccountCreditsNobody`.
- `TestBadSignatureRejected`.
- `TestPayInRequiresSalaryAccount`.
- `TestPayInCreditsThroughWebhookPath`.
- `TestSalaryReceivedEmailQueued`.
- Pin test: the KYC payload's JSON keys match `ProvisionAccountJob`.

### Task 5: HTTP and wiring

**Files:**
- `payments/adapters/http/{handlers.go, webhook.go, admin.go}`
- `identity/app` (`CustomerByEmail`)
- `cmd/server/main.go`
- `platform/config/config.go` (MONNIFY_* required in production)
- `.env.example`, `render.yaml`
- `payments/http_test.go`

**Routes:**
- `POST /api/webhooks/monnify`: public, 64 KB limit. Replies 401, 400 or 200.
- `GET /api/salary-account`: customer.
- `POST /api/admin/pay-ins {email, amount}`: admin role, and requires KYC eligibility (`receive_salary`) for that customer. Replies:
  - 404 `customer_not_found`
  - 403 `kyc_required`
  - 409 `no_salary_account`
  - 400 validation
  - 200 `{outcome, reference}`
- The worker registers `KindProvisionAccount`.

**Tests:** webhook over HTTP (bad sig 401, good 200, then replay 200 with the balance unchanged); admin pay-in as a customer → 403; pay-in for an unverified customer → 403 `kyc_required`; salary account pending, then ready.

### Task 6: destinations (wallets and beneficiaries)

**Files:**
- `backend/db/migrations/00008_destinations.sql`
- `db/queries/destinations/destinations.sql`
- `sqlc.yaml`
- `backend/internal/destinations/{domain, app, adapters/postgres, adapters/http}`
- `destinations_test.go`

**Wallets:**
- `wallets(id uuid, user_id, name, target_kobo null check > 0, archived_at null, created_at)`, unique `(user_id, lower(name)) WHERE archived_at IS NULL`.
- Rules: name 1–40 characters after trimming; at most 10 active wallets.
- Routes:
  - `GET /api/wallets` → `[{id, name, targetKobo, balanceKobo, balance, target, progressPercent}]`
  - `POST /api/wallets {name, target?}`
  - `PATCH /api/wallets/{id} {name, target?}`
  - `DELETE /api/wallets/{id}` → 409 `wallet_not_empty` when the balance is above 0.

**Beneficiaries:**
- `beneficiaries(id uuid, user_id, bank_code, bank_name, account_number, account_name, created_at, unique(user_id, bank_code, account_number))`; at most 20.
- Routes:
  - `GET /api/banks`
  - `POST /api/beneficiaries/resolve {bankCode, accountNumber}` → `{accountName}`
  - `POST /api/beneficiaries {bankCode, accountNumber}`: the server resolves the name.
  - `GET` and `DELETE`.
- Port: `BankDirectory{Banks, ResolveAccountName}`.
- Errors:
  - account number not exactly 10 digits → 400
  - unknown bank code → 400
  - account not found → 400 `fields.accountNumber`
  - duplicate → 409 `beneficiary_exists`
  - provider down → 503

**Tests:** wallet create/list/archive (empty succeeds, funded → 409 after a raw ledger post); duplicate name → 400; limit of 10; beneficiary save uses the resolved name and ignores the client's; duplicate → 409; another user's wallet → 404.

### Task 7: web

**Files:**
- `web/src/api/{money.ts, salaryAccount.ts, wallets.ts, beneficiaries.ts, admin.ts}`
- `pages/Dashboard.tsx` (salary account card with balance and recent payments, wallets summary)
- `pages/Wallets.tsx`, `pages/Beneficiaries.tsx`
- `pages/admin/AdminHome.tsx` (pay-in form)
- `App.tsx` routes and nav links
- `pages/money.test.tsx`

**Tests:** the dashboard shows account number and ₦ balance once ready, and "being set up" while pending; wallet create sends `{name, target}` and the list shows the progress; beneficiary lookup shows the resolved name before save, and save sends no name; admin pay-in posts `{email, amount}` and shows success; `kyc_required` shows the message.

### Task 8: docs and finish

- `docs/learning/M3-notes.md`: what was built, why, interview Q&A, limits, quiz section.
- Build-log entries; ledger; final review (one reviewer agent only if the user asks).
- Branch → user confirmation → push and PR.
