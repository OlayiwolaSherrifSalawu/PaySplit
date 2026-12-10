# PaySplit data model

Every table in the PostgreSQL schema, from the goose migrations in [backend/db/migrations](../backend/db/migrations). The SQL each context runs is in [backend/db/queries](../backend/db/queries) (sqlc generates the Go from it).

Extensions: `pgcrypto` (`gen_random_uuid()`), `citext` (case-insensitive email).

goose keeps its own table, `goose_db_version`. Migrations run at startup under an advisory lock.

---

## ER diagram

System ledger accounts (`provider_clearing`, `transfers_in_flight`, `external_payouts`) have no owner. `ledger_accounts.owner_id` points at a user (salary) or a wallet (wallet) but is not a foreign key.

```mermaid
erDiagram
  users ||--o{ sessions : has
  users ||--o{ email_tokens : has
  users ||--o| kyc_cases : has
  users ||--o{ kyc_checks : has
  users ||--o| salary_schedules : has
  users ||--o| virtual_accounts : has
  users ||--o{ salary_payments : receives
  users ||--o{ wallets : owns
  users ||--o{ beneficiaries : owns
  users ||--o{ split_rules : owns
  users ||--o{ split_executions : runs
  users ||--o{ transfers : sends
  users ||--o{ notifications : gets
  users ||--o{ notification_preferences : sets
  users ||--o{ push_subscriptions : has
  users ||--o{ admin_pay_ins : "admin or customer"
  journal_entries ||--|{ postings : contains
  ledger_accounts ||--o{ postings : "posted to"
  journal_entries ||--o| salary_payments : credits
  wallets ||--o{ split_rules : "destination of"
  beneficiaries ||--o{ split_rules : "destination of"
  salary_payments ||--o| split_executions : "split by"
  split_executions ||--|{ split_lines : contains
  split_rules ||--o{ split_lines : "result of"
  journal_entries ||--o| split_lines : "moved by"
  split_lines ||--o| transfers : "paid by"

  users {
    uuid id PK
    citext email UK
    text role
    timestamptz email_verified_at
    timestamptz closed_at
  }
  ledger_accounts {
    uuid id PK
    text kind
    uuid owner_id
  }
  journal_entries {
    uuid id PK
    text reference UK
    text kind
  }
  postings {
    bigint id PK
    uuid entry_id FK
    uuid account_id FK
    bigint amount
  }
  salary_payments {
    uuid id PK
    uuid user_id FK
    text provider
    text provider_reference
    bigint amount_kobo
    uuid entry_id FK
  }
  split_rules {
    uuid id PK
    uuid wallet_id FK
    uuid beneficiary_id FK
    text amount_kind
    int priority
    text status
  }
  split_executions {
    uuid id PK
    text trigger
    uuid salary_payment_id FK
    uuid request_id
  }
  split_lines {
    uuid id PK
    uuid execution_id FK
    uuid rule_id FK
    text outcome
    uuid entry_id FK
  }
  transfers {
    uuid id PK
    uuid split_line_id FK
    text reference UK
    text status
    bigint amount_kobo
  }
```

---

## Invariants enforced by the database

| Invariant | How |
|---|---|
| Every journal entry balances (≥ 2 postings, sum 0) | Deferred constraint trigger `postings_balanced`, checked at COMMIT |
| A posting is never 0 | `CHECK (amount <> 0)` |
| Ledger history is never edited | `BEFORE UPDATE OR DELETE` triggers raising an error on `journal_entries`, `postings`, `salary_payments`, `split_executions`, `split_execution_payments`, `split_lines`, `admin_pay_ins` |
| Audit and KYC history are never edited | Same kind of trigger on `audit_events`, `kyc_checks` |
| A business event is posted once | `journal_entries.reference UNIQUE` |
| A provider payment is recorded once | `salary_payments UNIQUE (provider, provider_reference)` and `entry_id UNIQUE` |
| One automatic split per salary payment | Partial unique index `split_executions (salary_payment_id) WHERE trigger = 'auto'` |
| A salary payment is split once, by the automatic split or Run Now | `split_execution_payments.salary_payment_id` is the primary key |
| One Run Now per request ID | Partial unique index `split_executions (user_id, request_id) WHERE request_id IS NOT NULL` |
| A transfer reference is sent once | `transfers.reference UNIQUE`, `transfers.split_line_id UNIQUE` |
| A notice is created once | `notifications.key UNIQUE` |
| One ID verifies one account | Unique index on `kyc_cases.id_fingerprint` (the sandbox's two test IDs are fingerprinted per customer, so they can be reused) |
| One ledger account per owner and kind, one of each system account | Partial unique indexes on `ledger_accounts` |
| Split never allocates more than available | `CHECK (allocated_kobo <= available_kobo)` on `split_executions` |

Things the database does **not** enforce (the Go code does): forward-only transfer status, the salary account lock order, KYC state transitions, and that a withdraw request ID is reused only on the same wallet.

---

## Identity

### `users`
Customers and admins.

| Column | Notes |
|---|---|
| `id` | uuid PK |
| `first_name`, `last_name` | text |
| `email` | `citext UNIQUE` (case-insensitive) |
| `password_hash` | Argon2id PHC string |
| `role` | `CHECK IN ('customer', 'admin')`, default `customer` |
| `phone` | admins only, `CHECK (phone ~ '^\+?[0-9]{10,15}$')`. A customer's phone is in `kyc_cases`. |
| `email_verified_at` | null until verified |
| `closed_at` | set when a customer closes the account. Blocks sign-in and pay-ins. Nothing is deleted. |
| `created_at`, `updated_at` | |

### `sessions`
One row per signed-in browser. `token_hash bytea UNIQUE` (SHA-256 of the cookie token, never the token), `role`, `created_at`, `last_seen_at`, `expires_at`, `ip`, `user_agent`. FK to `users` with `ON DELETE CASCADE`.

### `email_tokens`
Verify-email and reset-password links. `purpose CHECK IN ('verify_email', 'reset_password')`, `token_hash bytea UNIQUE`, `expires_at` (24 h verify, 1 h reset), `consumed_at` (single use).

### `rate_events`
One row per counted event: `action`, `key citext`, `created_at`. Indexed on `(action, key, created_at)`. See the rate limits in [ARCHITECTURE.md](ARCHITECTURE.md#rate-limits).

### `audit_events`
Append-only. `actor_user_id` (no FK, so history outlives users), `actor_role`, `action`, `target_type`, `target_id`, `ip`, `user_agent`, `metadata jsonb`, `created_at`. Actions include `user.registered`, `auth.login_succeeded`, `auth.login_failed`, `admin.login_succeeded`, `auth.logout`, `password_changed`, `account_closed`, `admin.created`, `admin_viewed_user`, and the KYC actions `kyc.profile_saved`, `kyc.identity_passed`, `kyc.identity_failed`, `kyc.selfie_passed`, `kyc.selfie_failed`, `kyc.approved`, `kyc.rejected`, `kyc.review_requested`, `kyc.review_declined`, `kyc.reverification_required`. A customer's own changes: `beneficiary.added`, `.updated`, `.removed` and `rule.created`, `.updated`, `.activated`, `.paused`, `.deleted`.

---

## Jobs

### `jobs`
The Postgres job queue ([ARCHITECTURE.md](ARCHITECTURE.md#8-job-queue)).

| Column | Notes |
|---|---|
| `id` | bigserial PK |
| `kind` | e.g. `payments.send_transfer` |
| `payload` | jsonb |
| `status` | `CHECK IN ('pending', 'dead')`. Finished jobs are deleted. |
| `attempts`, `max_attempts` | max defaults to 8 |
| `run_at` | not claimed before this time |
| `last_error` | first 500 characters |

Index: `jobs_pending_idx (run_at) WHERE status = 'pending'`. There is no uniqueness on jobs. Handlers are idempotent instead.

---

## KYC

### `kyc_cases`
One per customer (`user_id` PK). Only outcomes are stored: never the full ID number, date of birth, selfie or provider record.

| Column | Notes |
|---|---|
| `country`, `phone` | phone in E.164 |
| `status` | `CHECK IN ('not_started', 'in_progress', 'action_required', 'pending_review', 'approved', 'rejected', 'reverification_required')` |
| `id_type` | `CHECK IN ('bvn', 'nin')` |
| `id_last4` | `CHECK (id_last4 ~ '^[0-9]{4}$')` |
| `id_fingerprint` | HMAC-SHA256 of `type:number` with `ID_HASH_KEY`. Unique index. |
| `identity_passed_at`, `selfie_passed_at`, `approved_at` | the facts the next step is derived from |
| `identity_attempts`, `selfie_attempts` | 3 failures on a step rejects |
| `last_failure` | reason code shown to the user |

### `kyc_checks`
Append-only record of every provider call. `kind CHECK IN ('identity', 'selfie')`, `id_type`, `outcome CHECK IN ('passed', 'failed', 'error')`, `reason`, `scores jsonb` (liveness probability, match confidence). Counted for the per-user call cap.

### `salary_schedules`
`user_id` PK, `day CHECK (day BETWEEN 1 AND 31)`. Display only. Owned by payments, created in the KYC migration.

---

## Ledger

### `ledger_accounts`

| Column | Notes |
|---|---|
| `id` | uuid PK |
| `kind` | `CHECK IN ('salary', 'wallet', 'provider_clearing', 'transfers_in_flight', 'external_payouts')` |
| `owner_id` | user ID for `salary`, wallet ID for `wallet`, null for the three system kinds. `CHECK` ties owner presence to the kind. |

Unique indexes: `(kind, owner_id) WHERE owner_id IS NOT NULL` and `(kind) WHERE owner_id IS NULL`. The system rows are inserted by migrations 00006 and 00009. A customer's salary row is also the lock every spend takes.

### `journal_entries`
`id`, `reference text UNIQUE`, `kind`, `memo`, `created_at`. Append-only. References and kinds:

| Kind | Reference |
|---|---|
| `salary_in` | `salary:<provider>:<provider txn ref>` |
| `split_wallet` | `split:<execution id>:<rule id>` |
| `transfer_out` | `transfer-out:<transfer id>` |
| `transfer_paid` | `transfer-paid:<transfer id>` |
| `transfer_failed` | `transfer-failed:<transfer id>` |
| `transfer_reversed` | `transfer-reversed:<transfer id>` |
| `wallet_withdraw` | `withdraw:<request id>` |

### `postings`
`id bigserial`, `entry_id` FK, `account_id` FK, `amount bigint CHECK (amount <> 0)` (signed kobo; positive is money into the account), `created_at`. Append-only. Indexed by account and by entry. An account's balance is `SUM(amount)`.

---

## Payments

### `virtual_accounts`
The customer's Monnify reserved account. `user_id` PK, `provider`, `account_reference UNIQUE` (our user ID, so the provider can't make two), `bank_name`, `bank_code`, `account_number`, `account_name`.

### `salary_payments`
Every pay-in, once. `user_id`, `provider`, `provider_reference`, `amount_kobo CHECK (> 0)`, `paid_at`, `entry_id UNIQUE` FK to `journal_entries`. `UNIQUE (provider, provider_reference)`. Append-only. Simulated pay-ins have a `SIM-` reference.

### `transfers`
Money out to a beneficiary. Written by splitting, settled by payments.

| Column | Notes |
|---|---|
| `id` | uuid PK, made in Go |
| `split_line_id` | `UNIQUE` FK to `split_lines` |
| `reference` | `UNIQUE`, `PS-<id without dashes>`, sent to Monnify |
| `amount_kobo` | `CHECK (> 0)` |
| `bank_code`, `bank_name`, `account_number`, `account_name`, `narration` | snapshot of the beneficiary when the split ran |
| `status` | `CHECK IN ('pending', 'success', 'failed', 'reversed')`. Forward-only in code. |
| `failure_reason`, `provider_reference` | from the outcome |
| `attempts`, `last_attempt_at`, `last_error` | send attempts. `last_error` ≤ 200 characters, a safe summary. |

Index: `transfers_pending_idx (created_at) WHERE status = 'pending'`.

### `admin_pay_ins`
Audit record of each simulated pay-in. `admin_id`, `user_id`, `amount_kobo CHECK (> 0)`, `reference UNIQUE` (the `SIM-` reference), `outcome` (what the webhook path answered). Append-only.

---

## Destinations

### `wallets`

| Column | Notes |
|---|---|
| `user_id` | FK |
| `name` | `CHECK (char_length BETWEEN 1 AND 40)`. Unique per user, case-insensitive, among active wallets: `UNIQUE (user_id, lower(name)) WHERE archived_at IS NULL`. |
| `category` | `CHECK IN ('savings', 'emergency', 'rent', 'bills', 'education', 'travel', 'investment', 'other')` |
| `description` | ≤ 200 characters |
| `target_kobo` | `CHECK (> 0)`, nullable |
| `archived_at` | archived, never deleted. Only an empty wallet can be archived. |

The balance is not stored. It is the sum of the wallet's ledger postings. At most 10 active wallets (checked in Go under an advisory lock).

### `beneficiaries`

| Column | Notes |
|---|---|
| `bank_code`, `bank_name` | from the provider's bank list |
| `account_number` | `CHECK (account_number ~ '^[0-9]{10}$')` |
| `account_name` | the bank's answer to the name lookup, never typed by the user |
| `nickname` (≤ 60), `category`, `narration` (≤ 100) | category `CHECK IN ('family', 'personal', 'rent', 'utilities', 'education', 'bills', 'other')` |
| `archived_at` | delete archives |

`UNIQUE (user_id, bank_code, account_number) WHERE archived_at IS NULL`. At most 20 active.

---

## Splitting

### `split_rules`

| Column | Notes |
|---|---|
| `wallet_id`, `beneficiary_id` | exactly one is set: `CHECK ((wallet_id IS NULL) <> (beneficiary_id IS NULL))` |
| `name` | ≤ 60 characters |
| `amount_kind` | `CHECK IN ('fixed', 'percent')`. A CHECK requires `amount_kobo` for fixed and `percent_bps` for percent, never both. |
| `amount_kobo` | `CHECK (> 0)` |
| `percent_bps` | `CHECK (BETWEEN 1 AND 10000)` |
| `priority` | `CHECK (BETWEEN 1 AND 999)`. The API only accepts 1 to 10; older rules may be higher. |
| `status` | `CHECK IN ('draft', 'active', 'paused')` |
| `deleted_at` | soft delete (past lines still reference the rule) |

One rule per destination: `UNIQUE (wallet_id) WHERE deleted_at IS NULL AND wallet_id IS NOT NULL`, and the same for `beneficiary_id`.

### `split_executions`
One run of the rules. Append-only.

| Column | Notes |
|---|---|
| `trigger` | `CHECK IN ('auto', 'manual')` |
| `salary_payment_id` | set if and only if `auto` (CHECK). Unique for auto runs. |
| `request_id` | Run Now's browser-made ID. Unique per user. |
| `base_kobo`, `available_kobo`, `allocated_kobo` | all ≥ 0, `allocated ≤ available` |

### `split_execution_payments`
Which salary payments a run split: `salary_payment_id` (PK, so once ever) and `execution_id`. Append-only. A run that allocated nothing adds no row.

### `split_lines`
Each rule's result in a run. Append-only.

| Column | Notes |
|---|---|
| `execution_id`, `position` | `UNIQUE (execution_id, position)` |
| `rule_id` | FK |
| `priority` | the rule's priority at run time, `CHECK (BETWEEN 1 AND 999)` |
| `destination_kind`, `destination_label` | snapshot, so history reads right after a rename |
| `requested_kobo`, `allocated_kobo` | ≥ 0 |
| `outcome` | `CHECK IN ('allocated', 'skipped_insufficient_funds', 'skipped_nothing_to_allocate', 'skipped_destination_unavailable')` |
| `entry_id` | FK to the ledger entry. `CHECK ((outcome = 'allocated') = (allocated_kobo > 0 AND entry_id IS NOT NULL))` |

---

## Notifications

### `notifications`
In-app notices. `user_id`, `event`, `key text UNIQUE` (e.g. `transfer_failed:<transfer id>`), `title`, `body`, `read_at`, `created_at`. Inserted with `ON CONFLICT (key) DO NOTHING`.

### `notification_preferences`
`PRIMARY KEY (user_id, event, channel)`, `enabled`. No row means on. Required events ignore it.

### `push_subscriptions`
One per browser. `endpoint UNIQUE` (signing in as someone else on that browser moves it), `p256dh`, `auth`.
