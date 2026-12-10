# PaySplit architecture

This document explains how PaySplit works inside. It is written for an engineer who is new to the code. Everything here is taken from the code. Where an older doc says something different, the code wins.

Related docs: [API.md](API.md) (every endpoint), [DATA-MODEL.md](DATA-MODEL.md) (every table), [RUNBOOK.md](RUNBOOK.md) (running and operating it).

---

## 1. System overview

PaySplit is one Go process. It serves the JSON API, the React app (embedded in the binary) and a background job worker. All state lives in one PostgreSQL database.

```mermaid
flowchart LR
  B["Browser<br/>React 19 SPA"] -- "same-origin JSON<br/>+ session cookie" --> R["Go HTTP server<br/>chi router"]
  R --> DB[("PostgreSQL<br/>Neon in prod")]
  W["Job worker<br/>goroutine, same process"] -- "claims jobs<br/>FOR UPDATE SKIP LOCKED" --> DB
  R -- "inserts jobs in the<br/>same transaction" --> DB
  W --> M["Monnify<br/>reserved accounts, banks,<br/>name lookup, payouts"]
  R --> M
  R --> D["Dojah<br/>BVN/NIN, liveness,<br/>face match"]
  W --> E["Brevo<br/>email"]
  W --> P["Web push services<br/>VAPID"]
  M -- "signed webhooks<br/>POST /api/webhooks/monnify" --> R
```

Notes:

- KYC calls to Dojah happen inside the HTTP request (the user waits for the answer). Monnify name lookups and the bank list also happen in the request. Everything else that talks to a provider runs in the worker.
- Startup ([cmd/server/main.go](../backend/cmd/server/main.go)): load config, connect, run goose migrations under an advisory lock, build each context, start the worker, start the HTTP server. SIGINT/SIGTERM stops the server (10 s grace) and waits for the current job to finish.
- In development, missing provider keys switch to fakes: `kyc/adapters/fake`, `payments/adapters/fakebank`, `notifications/adapters/logmail`. Production refuses to start without the real keys ([config.go](../backend/internal/platform/config/config.go)).

---

## 2. Bounded contexts

Code lives in [backend/internal](../backend/internal). Each business area has `domain/` (pure rules), `app/` (use cases and the ports they need) and `adapters/` (Postgres, HTTP, providers).

| Context | Owns | Main tables |
|---|---|---|
| `identity` | Users, sessions, email tokens, rate limits, audit log, admin creation | `users`, `sessions`, `email_tokens`, `rate_events`, `audit_events` |
| `kyc` | Verification case and state machine, eligibility decisions | `kyc_cases`, `kyc_checks` |
| `payments` | Salary day, salary accounts, money in (webhooks, admin pay-in), money out (transfers) | `salary_schedules`, `virtual_accounts`, `salary_payments`, `transfers`, `admin_pay_ins` |
| `ledger` | Double-entry accounts, entries, postings, balances | `ledger_accounts`, `journal_entries`, `postings` |
| `destinations` | Wallets and beneficiaries, wallet withdraw | `wallets`, `beneficiaries` |
| `splitting` | Split rules, the split algorithm, executions | `split_rules`, `split_executions`, `split_lines` |
| `notifications` | In-app notices, preferences, email/push/SMS delivery, monthly summary | `notifications`, `notification_preferences`, `push_subscriptions` |
| `reporting` | Read-only views: dashboard, transactions, receipts, statements, admin pages | none (reads everything, writes nothing) |
| `platform` | Config, database and migrations, HTTP middleware, job queue, embedded UI | `jobs` |
| `shared` | `money` (kobo parsing and formatting), `mask`, `sealed` (AES-GCM) | none |

### Dependency rules

- **Layering is enforced.** [internal/architecture_test.go](../backend/internal/architecture_test.go) fails `go test` if a `domain/` package imports infrastructure (`net/http`, pgx, chi, goose, `platform/`, `db`) or its own `app/`/`adapters/`, or if an `app/` package imports infrastructure or `adapters/`.
- **App layers barely know each other.** The only cross-context import at the `app` level is `payments/app` → `ledger/domain` (to build entries). Other contexts talk through job payloads (JSON contracts, with tests pinning that the job kind strings match on both sides) or through small function ports wired in `main.go`:
  - `identity.Closure` ← `reporting.ClosureBlocker` (can this account close?)
  - `notifications.Monthly` ← reporting's monthly figures
  - payments' admin pay-in `Eligible` ← identity `IsClosed` + kyc `CheckEligibility`
  - destinations and splitting get KYC guards (`kycHTTP.RequireEligible`) as plain middleware
  - reporting gets identity's audit function for admin views
- **Adapters do import other contexts.** Every HTTP adapter imports `identity/adapters/http` (the session middleware and `Principal`) and `identity/domain` (roles). The Postgres adapters of payments, splitting and destinations call `ledger/adapters/postgres` with their own open transaction, so a business row and its ledger entry commit together. `destinations/adapters/bankdir` adapts the payments provider for bank lookups.
- **Reporting only reads.** It joins across all tables in SQL but has no INSERT, UPDATE or DELETE.

---

## 3. Request lifecycle and middleware

Built in [router.go](../backend/internal/platform/httpserver/router.go) and the context `Mount` functions. Order, outermost first:

1. **Cross-origin protection** (`http.NewCrossOriginProtection`): rejects unsafe methods (POST, PUT, PATCH, DELETE) that a browser marks as cross-site, using `Sec-Fetch-Site` and falling back to Origin vs Host. Answer: 403 `cross_origin`. Server-to-server calls (the Monnify webhook) send neither header and pass.
2. **Request ID** (chi `middleware.RequestID`).
3. **Request logger:** one JSON line per request (see [RUNBOOK.md](RUNBOOK.md#log-fields)).
4. **Recoverer:** a panic becomes a JSON 500 `internal_error` and is logged with the request ID.
5. **Security headers** on every response:
   - `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`
   - `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, `Cross-Origin-Opener-Policy: same-origin`, `Permissions-Policy: camera=(self), microphone=(), geolocation=()`
   - `Strict-Transport-Security` in production only.
6. **Under `/api`:** `Cache-Control: no-store`, then **Authenticate** (added by identity's `Mount`). Unknown `/api` paths return JSON 404 `not_found`, never `index.html`.
7. **Per route group:** `RequireAuth` (401 `unauthenticated`) or `RequireRole(customer|admin)` (401 if anonymous, 403 `forbidden` for the wrong role).
8. **Per money route:** `RequireEligible(action)` from kyc (403 `kyc_required` with `nextStep`).
9. **Handler.** JSON bodies go through `DecodeJSON`: `Content-Type: application/json` required (415), 1 MiB limit (413), unknown fields rejected (400), exactly one object.

Everything else (`/`, `/dashboard`, `/assets/...`) is the embedded React app. Real files are served directly. Missing files under `assets/` are 404. Any other path gets `index.html` with `Cache-Control: no-cache`. `/healthz` pings the database with a 2 s timeout.

### Authentication

- Login creates a 32-byte random token. The cookie holds the token. The `sessions` table holds only its SHA-256.
- Cookie: `__Host-ps_session` in production (`ps_session` in development), `HttpOnly`, `Secure` (prod), `SameSite=Strict`, `Path=/`. Without "Remember me" it is a browser-session cookie.
- Session lifetime ([session.go](../backend/internal/identity/domain/session.go)): customers 7 days absolute, 24 hours idle. Admins 12 hours absolute, 30 minutes idle. `last_seen_at` is written at most once a minute.
- `Authenticate` never rejects on its own. A stale, expired or closed-account session is deleted, the cookie is cleared, and the request continues anonymous.
- Customers and admins log in through separate endpoints. A role mismatch looks exactly like a wrong password.
- Unknown emails are checked against a dummy Argon2id hash, so they take as long as a wrong password. Argon2id parameters: 19 MiB, t=2, p=1, PHC format.
- Password change deletes every other session. Password reset and account closure delete all sessions.
- Admins exist only through the CLI [cmd/admin](../backend/cmd/admin/main.go). There is no HTTP route that creates one.

### CSRF

Three layers: `SameSite=Strict` cookies, the cross-origin middleware, and the JSON content-type requirement (an HTML form on another site can't send it without a CORS preflight).

### Authorization

- Every customer query is scoped by `user_id` from the session. Another customer's IDs return **404**, never 403.
- Admin routes need role `admin`. A customer gets 403.
- Opening a customer's detail (`GET /api/admin/users/{id}`) writes `admin_viewed_user` to the audit log first. If the audit write fails, the admin gets a 500 and no data.

### Eligibility (KYC gate)

`kyc/app.CheckEligibility` is the only place that decides. Today the rule is simple: allowed if and only if the KYC case is `approved`. The action is passed for future use.

| Action | Where it's checked |
|---|---|
| `activate_rule` | `POST /api/split-rules/{id}/activate` |
| `run_split` | `POST /api/splits/run` |
| `wallet_to_salary` | `POST /api/wallets/{id}/withdraw` |
| `receive_salary` | Admin pay-in (plus "account not closed") |
| `transfer_out` | Defined, not used by a route. Transfers only start from a split, which needs an active rule. |

Creating wallets, beneficiaries and draft rules, editing, pausing and deleting are configuration and need no KYC. The automatic split runs from a job. It only happens for a salary that arrived, and only approved customers get a salary account.

### Rate limits

Stored in `rate_events` and counted per sliding window, under a Postgres advisory lock so a burst can't slip past ([identity/app/service.go](../backend/internal/identity/app/service.go), [login.go](../backend/internal/identity/app/login.go)).

| Action | Key | Limit | Over the limit |
|---|---|---|---|
| Register, resend verification, forgot password | email + IP | 1/min and 5/h | 429 `rate_limited`, `Retry-After` |
| Same actions | email (inbox) | 10/h | 202 as usual, but no email sent |
| Login failures | email + IP | 5 per 15 min | 429 |
| Login failures | IP | 20 per 15 min | 429 |
| Login failures | email | 30 per hour | 429 |
| Change password | user | 5 per 15 min (every attempt counts) | 429 |
| Close account | user | 5 per 15 min | 429 |
| KYC provider calls | user | 10/h and 20/24h (from `kyc_checks`, errors included) | 429 `rate_limited` |

Login reserves a slot before the password check and releases it when the password is right, so only failures count. The client IP comes from `X-Forwarded-For`, trusting exactly `TRUSTED_PROXY_HOPS` entries from the right.

Account-name lookup (`/api/beneficiaries/resolve`) is not rate limited.

---

## 4. The money model

### Units

- **Amounts are integer kobo** (`int64` in Go, `BIGINT` in SQL). ₦1 = 100 kobo. There are no floats in the money path.
- Text in and out goes through [shared/money](../backend/internal/shared/money/money.go): `ParseNaira("5000.5") = 500050`. It rejects signs, exponents, commas and more than 2 decimals. Provider amounts are read as `json.Number` text, never `float64`.
- **Percentages are basis points**: 1 bp = 0.01%, 10000 = 100%. `ParsePercent("12.5") = 1250`.
- The API sends both `xxxKobo` (integer) and `xxx` (formatted string, e.g. `"5,000.50"`). The browser never does money arithmetic.

### Double-entry ledger

Every money movement is one `journal_entries` row with two or more `postings`. Postings are signed kobo and sum to zero.

- **Checked twice.** In Go, `ledger/domain.Entry.Validate` requires a reference and kind, at least 2 postings, no zero amount, no account twice, and a zero sum (computed with `big.Int`). In Postgres, a `DEFERRABLE INITIALLY DEFERRED` constraint trigger re-checks each entry at COMMIT.
- **Append-only.** Triggers reject UPDATE and DELETE on `journal_entries`, `postings`, `salary_payments`, `split_executions`, `split_lines` and `admin_pay_ins`. A failure is corrected by a new entry.
- **Unique `reference`.** The same business event can't be posted twice. `ledger/adapters/postgres.Post` runs inside a savepoint, so a duplicate (`ErrDuplicateReference`) doesn't poison the caller's transaction.
- **Balances are derived**: `SUM(postings.amount)` for the account. No balance column exists.

### Accounts

| Kind | Owner | Meaning |
|---|---|---|
| `salary` | user | The customer's unallocated money |
| `wallet` | wallet | Money set aside in a wallet |
| `provider_clearing` | none (one row) | Money that arrived through the provider. Goes negative as salaries arrive. |
| `transfers_in_flight` | none (one row) | Sent to the provider, outcome unknown |
| `external_payouts` | none (one row) | Confirmed paid out to a bank |

Owned accounts are created on first use (`EnsureOwnedAccount`, insert-or-get). The three system accounts are seeded by migrations.

Real money sits in one pooled provider balance. Wallets exist only in the ledger. Only beneficiaries receive real bank transfers.

### Posting rules

| Event | Reference | Entry kind | Postings |
|---|---|---|---|
| Salary in | `salary:<provider>:<provider txn ref>` | `salary_in` | clearing −x, salary +x |
| Split to wallet | `split:<execution id>:<rule id>` | `split_wallet` | salary −x, wallet +x |
| Split to beneficiary | `transfer-out:<transfer id>` | `transfer_out` | salary −x, in_flight +x |
| Transfer succeeded | `transfer-paid:<transfer id>` | `transfer_paid` | in_flight −x, external_payouts +x |
| Transfer failed | `transfer-failed:<transfer id>` | `transfer_failed` | in_flight −x, salary +x |
| Transfer reversed by bank | `transfer-reversed:<transfer id>` | `transfer_reversed` | external_payouts −x, salary +x |
| Wallet back to salary | `withdraw:<request id>` | `wallet_withdraw` | wallet −x, salary +x |

The balance of `transfers_in_flight` always equals the sum of pending transfers.

### Locks

Every operation that spends from a customer's salary account first locks that customer's `ledger_accounts` row (`SELECT … FOR UPDATE`). Lock order is always **salary account, then the wallet or transfer row**. Split execution, wallet withdraw, wallet archive and beneficiary delete all follow it, so they serialize per customer and can't deadlock.

---

## 5. Salary in

Entry point: `payments/app.HandleWebhook` ([money_in.go](../backend/internal/payments/app/money_in.go)). The public webhook route and the admin pay-in both call it.

1. **Read** at most 64 KB of the raw body (413 if bigger).
2. **Verify** the `monnify-signature` header: hex HMAC-SHA512 of the raw bytes with `MONNIFY_SECRET_KEY`, compared with `hmac.Equal`. This happens before any parsing. Bad → 401 `bad_signature`.
3. **Parse.** Only `SUCCESSFUL_TRANSACTION` + product `RESERVED_ACCOUNT` + `PAID` + `NGN` is a pay-in. If not, try it as a disbursement event (section 7). Anything else → 200 `ignored`. Unreadable signed body → 400 `bad_payload`.
4. **One transaction:**
   - Find the virtual account by `product.reference` (our user ID). Unknown → 200 `unknown_account`, logged as an error.
   - Post the `salary_in` entry. A duplicate reference → 200 `duplicate`, nothing else written. This is the main idempotency gate. Two concurrent deliveries collide on the unique index. The second waits for the first, then gets the duplicate error.
   - Insert `salary_payments`. `UNIQUE(provider, provider_reference)` is a second gate.
   - Enqueue `splitting.auto_split` with `{userId, salaryPaymentId, amountKobo}`.
   - Enqueue `notifications.notify` (`salary_received`).
5. **Reply** 200 `{status}` for every handled outcome, so the provider stops retrying. 5xx only when we failed, because then a retry is wanted.

A closed account still gets its money recorded (the webhook does not check closure). The admin pay-in refuses closed accounts.

### Admin pay-in (simulated)

`POST /api/admin/pay-ins` with `{userId, amount}`. The customer must be eligible (approved, not closed) and have a salary account. The server builds a Monnify-shaped event with reference `SIM-<uuid>`, signs it with the same secret, and calls `HandleWebhook`. It then records an `admin_pay_ins` row with the outcome. Transactions show it as "Salary received (test pay-in)". Max ₦10,000,000 per pay-in.

### Sequence: salary webhook → automatic split

```mermaid
sequenceDiagram
  autonumber
  participant M as Monnify (or admin pay-in)
  participant H as Webhook handler
  participant DB as Postgres
  participant W as Job worker
  participant S as Splitting
  M->>H: POST /api/webhooks/monnify + monnify-signature
  H->>H: HMAC-SHA512 over raw body
  alt bad signature
    H-->>M: 401 bad_signature
  end
  H->>DB: BEGIN
  H->>DB: find virtual account by reference
  H->>DB: INSERT journal entry salary:monnify:ref (unique)
  alt reference already exists
    H->>DB: ROLLBACK to savepoint, COMMIT nothing new
    H-->>M: 200 duplicate
  end
  H->>DB: INSERT salary_payments
  H->>DB: INSERT job splitting.auto_split
  H->>DB: INSERT job notifications.notify salary_received
  H->>DB: COMMIT
  H-->>M: 200 credited
  W->>DB: claim auto_split (FOR UPDATE SKIP LOCKED)
  W->>S: HandleAutoSplit
  S->>DB: lock salary account row, read balance
  S->>DB: load active rules, run Plan
  S->>DB: INSERT split_executions ON CONFLICT (salary_payment_id) DO NOTHING
  S->>DB: per allocated line, post entry and insert split_lines
  S->>DB: beneficiary lines also insert transfers + job payments.send_transfer
  S->>DB: INSERT job notifications.notify split_summary
  W->>DB: COMMIT and delete the job
```

---

## 6. The split algorithm

Pure function `splitting/domain.Plan(base, available, rules)` ([plan.go](../backend/internal/splitting/domain/plan.go)). No database or clock, fully unit tested.

1. **Order:** priority ascending (1 runs first), then older `created_at`, then rule ID. The order is total, never random.
2. **Requested amount:** a fixed rule asks for `amount_kobo`. A percent rule asks for `base × bps / 10000`, **rounded down** (integer division, `big.Int` to avoid overflow). Percentages can therefore never add up to more than the base.
3. **Allocate or skip:**
   - requested ≤ 0 → `skipped_nothing_to_allocate`
   - requested > available → `skipped_insufficient_funds`
   - otherwise allocated in full, and `available` goes down.
   A rule is never partly paid. A later, smaller rule can still fit after a skip.
4. Whatever is left stays in the salary account.

The executor ([execute.go](../backend/internal/splitting/app/execute.go)) adds one more outcome: `skipped_destination_unavailable` when the rule's wallet was archived or beneficiary removed. Those rules are left out of `Plan`, so they consume nothing.

**Base and available:**

| Trigger | base | available |
|---|---|---|
| `auto` (salary arrived) | that salary payment's amount | the whole salary balance under the lock (can include earlier leftovers) |
| `manual` (Run Now) | the salary payments no run has split yet, added up (never more than the balance) | the same |

Example: 33.33% of ₦100.01 = `10001 × 3333 / 10000` = 3333 kobo.

**Execution, in one transaction under the salary lock:**

1. Lock the salary account and read its balance.
2. Run Now only: if the request ID already made a run, return that run (before any balance check). If no salary payment is left unsplit → 409 `nothing_to_split`. Auto only: if its payment was already split, stop.
3. If the account is closed, or the customer has been asked to verify again, nothing moves: the auto job ends quietly and the salary waits for Run Now.
4. Load active rules. None → `no_active_rules` (409 for Run Now, a silent no-op for the auto job).
5. Insert `split_executions` first. For `auto`, the partial unique index on `salary_payment_id` makes a repeated job insert nothing, so it stops before any money moves. Then record which salary payments this run split (`split_execution_payments`, one row per payment ever), unless it allocated nothing.
6. For each line in order: post the entry (wallet or in-flight), insert `split_lines` (with the destination label and priority as snapshots), and for beneficiaries insert a `transfers` row with reference `PS-<transfer id without dashes>` and enqueue `payments.send_transfer`.
7. Enqueue the `split_summary` notice.

**Run status** is derived when read, from the lines and their transfers: `pending` if any transfer is pending, `failed` if nothing landed, `partial` if something was skipped or a transfer failed or was reversed, otherwise `successful`.

**Preview** (`GET /api/splits/preview`) runs the same plan without a lock and without writing.

### Sequence: Run Now

```mermaid
sequenceDiagram
  autonumber
  participant U as Browser
  participant A as API
  participant K as KYC guard
  participant DB as Postgres
  U->>A: GET /api/splits/preview
  A->>DB: balance + active rules, Plan (no lock)
  A-->>U: lines with requested, allocated, outcome
  Note over U: browser makes a requestId (UUID) when the preview opens
  U->>A: POST /api/splits/run {requestId}
  A->>K: CheckEligibility run_split
  alt not approved
    K-->>U: 403 kyc_required + nextStep
  end
  A->>DB: BEGIN, lock salary account row FOR UPDATE
  A->>DB: execution with this requestId already?
  alt yes (a retry or double click)
    A-->>U: 200 the first run
  end
  A->>DB: Plan over the unsplit salary (none left → 409 nothing_to_split)
  A->>DB: INSERT split_executions (request_id unique per user)
  A->>DB: post entries, insert lines, transfers, jobs
  A->>DB: COMMIT
  A-->>U: 200 ExecutionView
```

A second concurrent click waits on the row lock, then finds the first run by request ID. A concurrent auto split waits too, then finds its salary already split and stops: a salary is split once, by whichever run comes first (FR-18).

---

## 7. Money out

Code: [transfers.go](../backend/internal/payments/app/transfers.go), [monnify/payouts.go](../backend/internal/payments/adapters/monnify/payouts.go).

### Sending (`payments.send_transfer`)

1. Load the transfer. Not `pending` → done.
2. Count the attempt (`attempts`, `last_attempt_at`) in its own commit, before calling the provider.
3. `Disburse` with our reference, amount, bank, account, name and narration (the beneficiary's narration, or "PaySplit salary split").
4. Results:
   - **Rejected** (Monnify 400/422 with `requestSuccessful=false`): final. Settle as `failed`.
   - **Network error, timeout, 5xx, 429:** return the error, the job retries with backoff. A safe summary goes in `last_error`. The retry sends the **same reference**. Monnify answers `D05` (duplicate reference) and we read the existing payout's status instead. A retry can never pay twice.
   - **Final status** in the response: settle it.
   - **Still pending:** with `PAYOUTS_SIMULATED`, build and sign a disbursement webhook and run it through `HandleWebhook` (amount ending in 13 kobo → failure, otherwise success). Otherwise schedule `payments.check_transfer`.

### Settling (`settleTransfer`)

Both webhooks and reconciliation call it. In one transaction:

1. Lock the transfer row by our reference. Unknown → `unknown_transfer`.
2. If the event carries an amount and it differs from ours → `amount_mismatch`, nothing done, logged.
3. Status only moves forward:
   - `pending → success`: in_flight → external_payouts, `transfer_receipt` notice.
   - `pending → failed` (a `reversed` on a pending transfer counts as failed): in_flight → salary, `transfer_failed` notice.
   - `success → reversed`: external_payouts → salary, `transfer_failed` notice.
   - Anything else (replay, FAILED after SUCCESS) → `duplicate`, nothing done.
4. The entry reference (`transfer-<step>:<id>`) is unique, a second gate.

The original `transfer_out` entry is never edited. A refund is a separate entry, shown in history as a `refund` or `reversal`. A failed transfer is not retried. The money is back in salary and the next split uses it.

### Reconciliation (`payments.check_transfer`)

For lost webhooks. It asks Monnify for the payout by our reference after 30 s, then doubles the delay up to 1 hour. A final status is settled. "Not found" (send still retrying) or pending schedules the next check. After 24 hours from `created_at` it stops quietly and the transfer stays `pending` for a person to look at. Each send attempt that ends pending starts its own check chain, which is harmless because settling is idempotent.

### Sequence: failed transfer and refund

```mermaid
sequenceDiagram
  autonumber
  participant W as Job worker
  participant P as Payments
  participant M as Monnify
  participant DB as Postgres
  W->>P: payments.send_transfer {transferId}
  P->>DB: attempts = attempts + 1 (own commit)
  P->>M: POST /api/v2/disbursements/single (reference PS-...)
  alt timeout or 5xx
    P-->>W: error, job retries with backoff
    W->>P: retry, same reference
    P->>M: POST again
    M-->>P: D05 duplicate reference
    P->>M: GET /api/v2/disbursements/single/summary?reference=PS-...
  end
  M-->>P: pending
  P->>DB: enqueue payments.check_transfer at now + 30s
  M->>P: webhook FAILED_DISBURSEMENT (signed)
  P->>DB: BEGIN, lock transfer row
  P->>P: pending to failed is allowed
  P->>DB: entry transfer-failed:id, in_flight -x, salary +x
  P->>DB: transfers.status = failed, failure_reason
  P->>DB: enqueue notify transfer_failed (required, cannot be turned off)
  P->>DB: COMMIT
  W->>P: later check_transfer
  P->>DB: status is failed, nothing to do
```

---

## 8. Job queue

Code: [platform/jobs](../backend/internal/platform/jobs). Table `jobs`.

- **Outbox.** Producers insert a job with their own transaction. A rolled-back change never has a job. A committed change always does.
- **Worker.** One goroutine per process. It polls every 2 s when idle and loops immediately when it found work. It claims one due job of a kind it has a handler for (`FOR UPDATE SKIP LOCKED`, oldest `run_at` first) and runs the handler inside the claiming transaction, with a 30 s timeout.
- **Outcome.** Success deletes the row. An error increments `attempts`, stores the first 500 characters in `last_error` and sets `run_at = now + 2^attempts s` (capped at 1 h). At `max_attempts` (default 8, about 4 minutes of retries in total) the job becomes `dead` and stays in the table.
- **At-least-once.** If the process dies mid-job, the transaction rolls back and the job is pending again. Every handler is safe to run twice.

| Kind | Queued by | Does |
|---|---|---|
| `email.send` | identity, notifications | Render an HTML template and send via Brevo (or the log mailer) |
| `notifications.notify` | kyc, payments, splitting, monthly job | Insert the in-app notice (unique key), queue deliveries allowed by preferences |
| `notifications.push` | notify | Send web push to each of the user's browsers. 404/410 deletes the subscription. |
| `notifications.sms` | notify | Log the SMS with the number masked (no provider) |
| `notifications.monthly_summaries` | startup, itself | On the 1st at 08:00 Lagos, summarise last month, then book next month |
| `payments.provision_account` | kyc approval | Create the Monnify reserved account |
| `splitting.auto_split` | salary in | Run the automatic split |
| `payments.send_transfer` | splitting | Send one payout |
| `payments.check_transfer` | payments | Reconcile one pending payout |

Idempotency per handler: provisioning stops if the account exists, and Monnify's 422 "same reference" falls back to fetching the account. Auto split relies on the unique execution per salary payment. Transfers rely on status checks and forward-only settling. Notify relies on the unique notice key. Email and push are best effort and can repeat after a crash.

---

## 9. KYC

Code: [kyc/domain/case.go](../backend/internal/kyc/domain/case.go), [kyc/app](../backend/internal/kyc/app).

Steps, each decided on the server:

1. **Profile** `PUT /api/kyc/profile`: country (only `NG` is enabled) and a Nigerian mobile number, stored in E.164.
2. **Identity** `POST /api/kyc/identity`: BVN or NIN (11 digits) and date of birth. Dojah returns the record. PaySplit compares the name (case and spacing ignored, first/last swap allowed, middle names ignored) and the date of birth. The full number is never stored: only the last 4 digits and a keyed fingerprint `HMAC-SHA256(ID_HASH_KEY, "type:number")`, unique across all cases (one ID, one account). Exception: while KYC runs on Dojah's sandbox, its two published test IDs include the customer ID in the fingerprint, so many accounts can verify with them.
3. **Selfie** `POST /api/kyc/selfie`: one JPEG frame (≤ 700 KB) plus the same ID again (its fingerprint must match). Dojah liveness must say live with probability ≥ 50, and face match must say match with confidence ≥ 80. The image is not stored.

On approval, the same transaction enqueues `payments.provision_account` with the ID number sealed (AES-256-GCM, key derived from `ID_HASH_KEY`). The job row is deleted once the account exists.

Rules:

- Each step allows 3 failed attempts. The third failure rejects the case.
- An ID already used by another account counts as a failed identity attempt (`id_in_use`) without calling Dojah.
- Provider problems (timeouts, 401/403/429/5xx, unexpected bodies) are 503 `provider_unavailable`. They don't count as attempts and don't change the status. An `error` row is still written to `kyc_checks` and counts toward the call cap.
- The case row is locked with `FOR UPDATE NOWAIT`. A second submission while one is waiting on Dojah gets 409 `verification_in_progress`.
- Every call's outcome goes in `kyc_checks` (append-only, no personal data). Each outcome (approved, action_required, rejected) queues a required `verification_result` notice.

### State machine

```mermaid
stateDiagram-v2
  [*] --> not_started
  not_started --> in_progress: profile saved
  in_progress --> in_progress: identity passed / profile edited
  in_progress --> action_required: identity or selfie failed, tries left
  action_required --> action_required: failed again, tries left
  action_required --> in_progress: identity passed
  in_progress --> approved: selfie passed
  action_required --> approved: selfie passed
  in_progress --> rejected: 3rd failure on a step
  action_required --> rejected: 3rd failure on a step
  rejected --> pending_review: customer asks for a review
  pending_review --> rejected: admin declines
  pending_review --> reverification_required: admin asks to verify again
  rejected --> reverification_required: admin asks to verify again
  approved --> reverification_required: admin asks to verify again
  reverification_required --> in_progress: identity passed
  reverification_required --> action_required: identity failed
```

In `approved`, `rejected` and `pending_review` the profile and both steps return 409 `kyc_closed`. A rejected customer can ask for a review (`pending_review`). An admin can then decline it (`rejected`) or, from any of the three, ask the customer to verify again (`reverification_required`): both checks reset with fresh attempts, and no money moves until they pass.

`nextStep` is derived from the facts: `support` (rejected), `done` (approved), `profile` (no country), `identity` (identity not passed), otherwise `selfie`.

### Sequence: sign-up → verify email → KYC

```mermaid
sequenceDiagram
  autonumber
  participant U as Browser
  participant A as API
  participant DB as Postgres
  participant W as Worker
  participant B as Brevo
  participant D as Dojah
  U->>A: POST /api/auth/register
  A->>DB: rate limits, Argon2id hash, INSERT users
  A->>DB: email_tokens verify_email (24h, hash only)
  A->>DB: job email.send verify_email
  A-->>U: 202 same message whether or not the email exists
  W->>B: send verification link
  U->>A: POST /api/auth/verify-email {token}
  A->>DB: consume token, set email_verified_at, job email.send welcome
  A-->>U: 200
  U->>A: POST /api/auth/login
  A-->>U: 200 + session cookie
  U->>A: PUT /api/kyc/profile {country, phone}
  A-->>U: in_progress, nextStep identity
  U->>A: POST /api/kyc/identity {idType, number, dob}
  A->>DB: lock case NOWAIT, check cap, fingerprint not in use
  A->>D: BVN or NIN lookup
  D-->>A: record
  A->>A: compare name and date of birth
  A->>DB: save case, kyc_checks, audit, notify
  A-->>U: in_progress, nextStep selfie
  U->>A: POST /api/kyc/selfie {idType, number, image}
  A->>D: liveness, then face match vs ID photo
  A->>DB: approved + job payments.provision_account (sealed ID) + notify
  A-->>U: approved
  W->>A: provision_account job
  A->>A: Monnify reserve account (reference = user id)
  A->>DB: virtual_accounts + salary ledger account
```

---

## 10. Notifications

Code: [notifications/app](../backend/internal/notifications/app).

- Contexts queue one `notifications.notify` job per event, in the event's own transaction. The payload carries the notice title and body and a ready email job.
- The handler inserts the in-app notice with `ON CONFLICT (key) DO NOTHING`. No row back means a replay, and it stops.
- It then queues deliveries the preferences allow: email always available, push only when VAPID keys are set, SMS only when `SMS_ENABLED=true` (logged, masked, never sent).
- No preference row means on. Required events ignore preferences and can't be switched off: `transfer_failed` and `verification_result`.

| Event | Key | Queued by |
|---|---|---|
| `salary_received` | `salary_received:<salary payment id>` | payments |
| `split_summary` | `split_summary:<execution id>` | splitting |
| `transfer_receipt` | `transfer_receipt:<transfer id>` | payments |
| `transfer_failed` | `transfer_failed:<transfer id>` | payments |
| `verification_result` | `verification_result:<user>:<status>:<unix time>` | kyc |
| `monthly_summary` | `monthly_summary:<user>:<YYYY-MM>` | monthly job |

Account emails (`verify_email`, `already_registered`, `welcome`, `reset_password`, `password_changed`, `account_closed`) go straight to `email.send` from identity. They are not in-app notices and have no preferences.

The monthly job is booked at startup with `INSERT … WHERE NOT EXISTS` (one pending future run). It covers customers with a salary payment or split run in the previous Lagos month.

Push endpoints are accepted only for known push services over https (FCM, Mozilla, Windows, Apple), to avoid SSRF.

---

## 11. Admin

All admin routes need role `admin` (see [API.md](API.md#admin)).

- **Home:** platform stats (users, verified, unverified, pending, salary paid, test pay-ins) and the 20 most recent pay-in runs.
- **Users:** list with search (`q` on name or email), filter by verified/unverified, 25 per page, eligibility and reason. Detail is audited and shows masked data: account numbers as `******1234`, the ID as last 4 digits.
- **A customer's wallets, beneficiaries (masked), rules, split history and transactions**, all read-only.
- **Salary payments** across the platform, filterable by date, search and split status.
- **Pay-in** and a run page that follows the pay-in: salary confirmed, then the split with its lines.
- **Profile, password, phone** through the shared `/api/auth/me` endpoints.

Admins are created only by [cmd/admin](../backend/cmd/admin/main.go) with a prompted password. See [RUNBOOK.md](RUNBOOK.md#create-an-admin).
