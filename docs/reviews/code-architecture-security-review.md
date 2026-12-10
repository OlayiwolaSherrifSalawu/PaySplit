# PaySplit: code, architecture and security review

Scope: `backend/` (Go, chi, pgx, sqlc, goose) and `web/` (React 19, TS, Vite), reviewed milestone by milestone (M0 to M6).
Method: read the code paths behind every route, the SQL in `backend/db/queries` and the migrations. Each finding below was checked against the code unless it is marked **unconfirmed**.

Checks run (2026-12-10):
- `go vet ./...`: clean.
- `go test ./...` with `TEST_DATABASE_URL` set: every package passes.
- `npx vitest run`: 137/137 pass.
- `npm audit --omit=dev`: 0 vulnerabilities.
- `govulncheck`: not installed, so Go dependencies were **not** scanned for known CVEs.

---

## Status since this review

This is the review as written, before its findings were fixed. What changed afterwards, all on 2026-12-10:

| Finding | Now |
|---|---|
| A panicking job crashed the server (M4-2) | **Fixed** |
| Transfers stuck pending (M4-1) | **Fixed.** A send that gives up is checked with the provider and refunded if it never arrived |
| Simulated pay-ins with real payouts (M5-1) | **Fixed.** Refused when payouts are real. No daily cap or password re-check was added |
| Unthrottled password reset hashing (M1-1) | **Fixed.** The token is checked first |
| Unlimited account-name lookups (M4-3) | **Fixed.** 10 a minute and 60 a day per customer |
| Admin reads not audited (M5-2) | **Fixed** |
| `safeNext` and a backslash (M1-3) | **Fixed** |
| Provider status that contradicts a finished transfer | **Fixed.** Logged as needing attention |
| Closure race (M3-2) and auto-split on a closed account | **Fixed.** Both run under the salary account lock |
| No unit tests for the payments and splitting app code | **Fixed** |
| KYC provider call inside a transaction; same-ID race answers 500; sealed ID kept in a dead job; admin MFA (M1-2); HKDF; balance snapshots; `govulncheck` | **Open.** Reasons are in the build log, M6 step 19 |

## Summary

The architecture is strong for a take-home. It is closer to a production fintech backend than most submissions:

- Each bounded context has the same shape (`domain` / `app` / `adapters`) and only talks to the others through ports.
- The ledger is append-only, double-entry, and checks its balance rule twice (in Go and in a deferred Postgres trigger).
- Money movement uses a transactional outbox, per-customer row locks and idempotency keys at every boundary: the webhook transaction reference, the Run Now request ID, the withdraw request ID, the auto-split salary payment ID and the provider transfer reference.
- Auth is careful: hashed tokens, `__Host-` cookies, SameSite=Strict, Go's `CrossOriginProtection`, rate limits built on advisory locks, and protection against account enumeration and login timing leaks.

I found **no IDOR**: every customer query is scoped by `user_id` from the session, and every admin route is behind `RequireRole(admin)`. I also found **no SQL injection** (everything goes through sqlc with bound parameters) and **no XSS sink** in the React app.

The weak points are operational and edge-case:
1. **A panic in any background job crashes the whole server**, and the job is retried after restart, so the server crash-loops.
2. **A transfer whose send job runs out of retries stays `pending` forever**, with the customer's money parked in `transfers_in_flight` and nothing reconciling it.
3. **The admin "simulated pay-in" has no environment gate.** With real payouts switched on, one admin account can create unbacked ledger money and send it out of the company's Monnify wallet.
4. **Two unauthenticated or lightly authenticated endpoints have no rate limit:** password reset (it runs Argon2 before checking the token) and bank account-name lookup.
5. **Admin views of a customer's data are audited only on one route**, so most admin reads leave no audit record.

None of these is a "user A moves user B's money" bug.

---

## M0: Foundations and deploy

### Strengths
- **Explicit wiring, no globals.** `backend/cmd/server/main.go:64-273`: `run()` returns errors so deferred cleanup runs. Every adapter is chosen in one place (fake or real provider, chosen by config). Interview line: "composition root; swapping Dojah for a fake is one `if` in main, not a mock framework."
- **Config fails closed.** `backend/internal/platform/config/config.go:90-150`:
  - `APP_ENV` has no default, so a missing value can't silently mean development.
  - Production refuses to start without Brevo, Dojah, Monnify and `ID_HASH_KEY`, and requires https base URLs and a key of at least 32 characters.
  - Errors name variables but never print their values.
- **Security headers.** `backend/internal/platform/httpserver/security.go`: a strict CSP (`script-src 'self'`, `frame-ancestors 'none'`, `base-uri 'none'`, `object-src 'none'`), HSTS in production, `nosniff`, `Referrer-Policy: no-referrer` (protects the token links), COOP, and a Permissions-Policy that allows only the camera.
- **CSRF defence in depth:**
  1. `CrossOriginProtection` wraps the whole router (`router.go:65`, `security.go:65-71`).
  2. SameSite=Strict cookie (`cookies.go:33`).
  3. JSON-only bodies (`json.go:35-39`).
- **`DecodeJSON`** (`json.go:35-57`): 1 MiB cap, `DisallowUnknownFields` (so a mass-assignment field like `"role":"admin"` is rejected) and exactly one JSON object per body.
- **Operability basics:**
  - `/api` responses are `no-store` (`router.go:53`).
  - API 404s are JSON (`router.go:58`).
  - The panic recoverer logs the request ID (`security.go:45-60`).
  - Slowloris timeouts are set (`main.go:245-248`).
  - Graceful shutdown waits for the worker (`main.go:222`).
  - Migrations run at boot before traffic (`main.go:84`).
  - The container is distroless and runs as non-root (`Dockerfile:25-27`).
- **Transactional outbox job queue** (`backend/internal/platform/jobs/queue.go`, `worker.go`): `FOR UPDATE SKIP LOCKED`, at-least-once delivery that is documented as such, capped exponential backoff, and a worker that only claims the job kinds it has handlers for (safe during rolling deploys).

### Could do better
- **The job worker has no `recover()`.** `worker.go:56` calls the handler directly inside a goroutine started at `main.go:219`. See the security and operability section for the impact.
- **Dead jobs alert nobody.** `KillJob` (`worker.go:69`) only writes `status='dead'` and a log line. There is no metric, no admin view and no alert. For the jobs `payments.send_transfer` and `payments.provision_account` this means silent failure (see M4).
- The job handler runs while the claim transaction holds a pool connection, and the handler opens its own transactions on other connections. That is two connections per running job. It's fine with one worker, but worth noting if you scale the worker count.
- `/healthz` pings the DB but doesn't report whether the worker is alive.
- `govulncheck` isn't part of CI or the Makefile. Add it.

---

## M1: Auth

### Strengths
- **Tokens:** 256-bit `crypto/rand`, only the SHA-256 hash is stored, and every token has a purpose (`identity/domain/token.go:21-44`).
  - Reset tokens last 1 hour; verification tokens last 24 hours.
  - A token is consumed atomically by one `UPDATE ... WHERE consumed_at IS NULL AND expires_at > now RETURNING` (`db/queries/identity/tokens.sql`), so of two simultaneous clicks exactly one wins.
  - A successful reset voids all other reset tokens (`password_reset.go:76`) and deletes every session (`:82`).
- **Sessions:** server-side Postgres rows, looked up by token hash.
  - Separate absolute and idle limits per role; admin sessions are 12 h absolute / 30 min idle (`identity/domain/session.go:13-24`).
  - `last_seen_at` is written at most once a minute (`login.go:154`).
  - Logout deletes the row.
- **Cookie:** the `__Host-` prefix plus `Secure`, `HttpOnly`, `SameSite=Strict` and `Path=/` (`cookies.go:21-35`).
- **Login:**
  - Customers and admins sign in through separate doors; a role mismatch looks exactly like a wrong password (`login.go:80`).
  - A dummy Argon2 verify runs for unknown emails, so they take as long as a wrong password (`login.go:63-75`).
  - Failure slots are reserved **before** the slow hash check and released on success, so a burst of guesses gets exactly the limit (`login.go:59`, `service.go:94-119`).
  - Three limits apply (email+IP, IP, email), with advisory locks always taken in a fixed order so requests can't deadlock (`login.go:31-40`).
- **No account enumeration.** Register, forgot-password and resend-verification return the same text whether or not the account exists (`handlers.go:74-78`). A duplicate registration emails the existing owner instead (`register.go:42-58`).
- **The per-inbox cap fails silently** (`service.go:55-68`). A flood from many IPs can't email-bomb an address, and it can't lock the real owner out with 429s. This is subtle and good, and worth explaining in an interview.
- **Client IP from `X-Forwarded-For`** trusts exactly N proxy hops counted from the right, and falls back to the TCP peer (`middleware.go:110-132`).
- **Change password** (`profile.go:62-112`) and **close account** (`closure.go:26-`) both re-check the password under a per-user rate limit, keep the current session and kill the others.

### Could do better
- Argon2 parameters are hidden behind `argon2.Default()`. Document them in M1 notes; the comment in `register.go:27` says about 19 MiB and 40 ms.
- `ChangePassword` reads the hash with `UserByEmail(actor.Email)` (`profile.go:82`) instead of by ID. It works, but looking up by ID is more robust.
- There is no MFA for admins. The PRD may not require it, but it's the first thing a reviewer will ask about for a role that can trigger pay-ins.
- `VerifyEmail` is unthrottled. The tokens are 256-bit, so brute force is not a risk; this is only noise.

### Security findings
| # | Severity | Finding |
|---|---|---|
| M1-1 | **Medium** | **Unthrottled Argon2 on `/api/auth/reset-password`.** `ResetPassword` hashes the new password (`identity/app/password_reset.go:62`) *before* the token is checked (`:68`), and the route has no rate limit (`identity/adapters/http/handlers.go:39`). **Exploit:** an anonymous client loops `POST /api/auth/reset-password {"token":"x","password":"abcdefg1","confirmPassword":"abcdefg1"}`. Each request costs about 19 MiB and 40 ms of CPU, so a few dozen parallel clients can saturate a small Render instance. Login and register are throttled *before* hashing; this path isn't. **Fix:** consume the token first and hash after (the validation-first ordering already keeps typos from burning the token). Or add a per-IP `allow()` window before the hash. |
| M1-2 | Low | **No MFA or step-up for admins** (`handlers.go:46-49`). An admin session can trigger pay-ins (see M5-1). Add TOTP for admins, or at least re-check the password on `POST /admin/pay-ins`. |
| M1-3 | Low | **`safeNext` edge case** (`web/src/auth/useMe.ts:27-29`). It accepts `/\evil.com`. Browsers normalise `\` to `/` in URLs, but the value is used via React Router `navigate`, which treats it as an in-app path. Exploitability is **unconfirmed**. Hardening: also reject a leading `/\`. |

---

## M2: Onboarding, KYC and eligibility

### Strengths
- **PII minimisation is real:**
  - The schema stores only `id_last4` and a keyed fingerprint `HMAC(ID_HASH_KEY, type:number)` (`db/migrations/00004_kyc.sql`, `00005_kyc_id_fingerprint.sql`). It never stores the full BVN/NIN, the date of birth, the selfie or the provider's response.
  - The unique index on the fingerprint means one ID verifies only one account.
  - The full number needed to open the Monnify account rides in the job payload sealed with AES-256-GCM under a derived key (`shared/sealed/sealed.go`), and the job row is deleted on success (`selfie.go:79-91`).
  - In the browser, the ID number lives only in React state (`web/src/pages/onboarding/Onboarding.tsx:44`), never in local or session storage.
- **The selfie is bound to the verified ID** by comparing fingerprints, not the last 4 digits (`kyc/app/selfie.go:48`). We apply our own 80% face-match bar even when Dojah says "match" (`selfie.go:18-21`).
- **Paid-call caps:**
  - Every provider call counts, errors included: 10 per hour and 20 per day (`kyc/app/service.go:35-54`).
  - Provider errors are recorded with `context.WithoutCancel` so a client that hangs up still uses up the cap (`identity.go:116-118`).
  - A duplicate ID fails without calling Dojah and counts as an attempt (`identity.go:41-55`).
- **One eligibility decision point** (`kyc/app/eligibility.go:34`), applied as route middleware (`kyc/adapters/http/eligibility.go:16-39`) on activate-rule, run-split and withdraw, and checked in the pay-in path (`main.go:139-145`).
- **Selfie input is checked before it costs anything:** size cap, base64 and JPEG magic bytes (`kyc/adapters/http/handlers.go:116-130`).
- The Monnify client never logs response bodies (`monnify/client.go:5-6`).

### Could do better
- **The provider HTTP call runs inside a DB transaction that holds `kyc_cases ... FOR UPDATE`** (`identity.go:21-80`, `selfie.go:34-98`), for up to 20 s (`service.go:16`).
  - It's deliberate: it serialises one user's submissions.
  - But each in-flight KYC request pins a pool connection for the whole provider round-trip. Twenty concurrent selfies would exhaust a default-sized pool and stall every other route.
  - Alternative: a "submission in progress" state committed before the call, with the result written in a second transaction.
- **Two users submitting the same ID at the same moment** both pass `FingerprintInUse` (each locks only their own case). The second then fails at commit on `kyc_cases_id_fingerprint_key` and gets a generic 500, after a second paid Dojah call. **Fix:** map that unique violation to `ErrIDInUse`, or take a `pg_advisory_xact_lock(hash(fingerprint))` before checking.
- **The seal key is derived as `sha256(label || key)`** (`sealed.go:25`). HKDF is the textbook construction. Not exploitable here, but say so if asked.
- **A dead `payments.provision_account` job keeps the sealed BVN in `jobs.payload` indefinitely.** It's sealed, but it's still retained PII. Purge or redact payloads on `KillJob`.

---

## M3: Ledger and money in

### Strengths
- **Ledger invariants are enforced in depth:**
  - In Go, `Entry.Validate` (`ledger/domain/entry.go:48-73`) requires at least two non-zero postings on distinct accounts that sum to zero. The sum uses `big.Int`, so int64 overflow can't wrap an unbalanced entry round to zero (there is a test for this).
  - In the DB (`db/migrations/00006_ledger.sql`): `amount <> 0` CHECK, `UNIQUE(reference)`, append-only triggers on `journal_entries` and `postings`, and a `DEFERRABLE INITIALLY DEFERRED` constraint trigger that rejects unbalanced entries at COMMIT.
  - Balances are never stored; a balance is always `SUM(postings)`.
- **Integer money only.** `shared/money/money.go:20-41` parses with a regex: at most 13 digits, at most 2 decimals, no sign or exponent, and the result must be greater than zero. The webhook amount goes `json.Number` → string → kobo (`monnify/webhook.go:69`).
- **Webhook:**
  - Verified as HMAC-SHA512 over the **raw** body with `hmac.Equal`, before any parsing (`monnify/webhook.go:47-55`, `payments/app/money_in.go:56`).
  - The body is capped at 64 KiB (`payments/adapters/http/money.go:16,23`).
  - Status codes are chosen so the provider retries only when we actually failed (`money.go:18-52`).
- **Replay and duplicate safety:**
  - The ledger reference `salary:monnify:<transactionReference>` (`money_in.go:104`) hits `UNIQUE(reference)`, so a second delivery becomes `OutcomeDuplicate`.
  - `Post` runs in a savepoint, so the duplicate doesn't poison the outer transaction (`ledger/adapters/postgres/ledger.go:18-24,61-85`).
  - The payment row, the auto-split job and the notification are all written after that point, in the same transaction.
- **Admin simulated pay-in goes through the same code path as real money:** it builds, signs and verifies a webhook (`money_in.go:162-193`).

### Could do better
- **Balances are recomputed by `SUM` over all postings on every read and under every lock** (`ledger.sql: Balance`). That's O(history) per operation. Fine at take-home scale; a per-account running-balance snapshot (or a `balance` column maintained in the same transaction) is the standard next step. Know the trade-off.
- **The balance constraint trigger runs `FOR EACH ROW`**, so an entry with N postings re-sums N times. That's trivial for 2-way entries.
- **Non-negative customer balances are an app-level invariant only** (locks plus a check). No DB constraint stops a buggy future path from overdrawing. You can explain why (a deferred per-account check is expensive), but it is a gap.
- **There is no defensive "verify transaction" call to Monnify** before crediting. With HMAC that's acceptable, but if the secret key leaked, forged credits would be accepted. Optional hardening.

### Security findings
| # | Severity | Finding |
|---|---|---|
| M3-1 | Low | **The webhook secret is the Monnify API secret key** (`main.go:122`). That's how Monnify works, but it means one leaked secret allows both API calls and forged webhooks. Keep it only in Render's secret store (already done) and consider an IP allow-list for `/api/webhooks/monnify`. |
| M3-2 | Low | **The closure check runs outside the closing transaction.** `identity/app/closure.go:49` checks that balances are zero, then `:57` closes the account in a new transaction. A pay-in or wallet withdraw landing between the two leaves a closed account holding money (the owner can no longer sign in). **Fix:** take the salary account lock (`LockOwnedAccount`) and re-check inside the closing transaction. |

---

## M4: Split engine and money out

### Strengths
- **`domain.Plan` is a pure function** (`splitting/domain/plan.go:75-92`):
  - Total order: priority, then created-at, then ID.
  - A rule is paid in full or skipped, never partially paid.
  - Percentages use basis points and `big.Int` (`:63-70`) and round down, so allocations can never exceed the base.
  - `ParsePercent` uses integer maths.
  - It is easy to unit-test and easy to whiteboard.
- **Concurrency:** `execute` (`splitting/app/execute.go:224-272`) takes the salary ledger account row lock first. Every path that debits a customer's money takes the same lock in the same order (salary, then wallet):
  - Run Now and auto-split
  - Withdraw (`destinations/app/wallets.go:185-190`)
  - Archive wallet (`:153-158`)
  - Delete beneficiary (`beneficiaries.go:165-171`)

  So concurrent Run Now clicks, an auto-split racing Run Now, and a withdraw racing a split all serialise, and the second one sees the first one's postings.
- **Idempotency at every entry point:**
  - Run Now: a `requestId` from the browser, checked under the lock before the balance check, with a unique `(user_id, request_id)` index as backstop (`execute.go:231-240`).
  - Auto-split: `ON CONFLICT (salary_payment_id) DO NOTHING` (`splitting.sql: InsertExecution`).
  - Withdraw: `withdraw:<requestId>`, with a check that the request ID belongs to this wallet (`wallets.go:193-203`).
  - Transfers: the provider reference `PS-<uuid>`, and Monnify's D05 "duplicate reference" answer is read as "fetch status" (`monnify/payouts.go:63-65`).
- **The transfer state machine moves forward only, under `FOR UPDATE OF t`** (`payments/app/transfers.go:164-228`):
  - pending → success
  - pending → failed (money back to salary)
  - success → reversed (money back to salary)

  Replays become `OutcomeDuplicate`. Webhook amounts are compared with our record (`:175`).
- **Destination ownership** is checked when a rule is created (`splitting/app/rules.go:147`, SQL `OwnedWallet` / `OwnedBeneficiary` with `user_id`). Beneficiary names come from the bank lookup, never from the client (`destinations/app/beneficiaries.go:92-120`).
- **Snapshotted labels and priority on split lines** keep history correct after a rename or delete (`splitting.sql: LinesOf`).
- **Failure summaries are safe to show:** never a raw body, URL or key (`transfers.go:232-248`).

### Could do better
- `splitting/app` and `payments/app` have **no unit tests** (`go test` reports `[no test files]`). They're covered by the integration tests in `internal/splitting` and `internal/payments`. Still, `settleTransfer`'s transition table and `checkDelay` deserve table tests.
- `ListRules` joins wallets and beneficiaries on ID only (`splitting.sql`), not on `user_id = r.user_id`. Ownership is guaranteed when the rule is created and the destination of a rule never changes, so it's safe. A composite FK `(wallet_id, user_id)` would make it impossible to break.
- **The auto-split doesn't re-check eligibility or closure** (`execute.go:194-204`). If a real salary arrives for a closed account, its active rules still send money out. Decide whether that's intended. If not, check `identity.IsClosed` in `HandleAutoSplit`, or pause rules on closure.
- **A late provider SUCCESS after we recorded FAILED is ignored as a duplicate** (`transfers.go:191-193`). If Monnify ever reports FAILED and then SUCCESS, the customer was refunded *and* paid. Log it at error level as `OutcomeNeedsAttention` instead of `duplicate`.

### Security and correctness findings
| # | Severity | Finding |
|---|---|---|
| M4-1 | **High** | **A transfer can get stuck in `pending` with nothing reconciling it.** `HandleSendTransfer` returns the provider error on a timeout, 5xx or 429 (`payments/app/transfers.go:88-90`), so the job queue retries. After `max_attempts = 8` (`db/migrations/00003_jobs.sql:11`, roughly 8.5 minutes of backoff) the job is marked `dead` (`worker.go:68-69`). A `check_transfer` is only scheduled after a *successful* non-final send (`transfers.go:99`). **Failure scenario:** a Monnify outage of about 10 minutes during a salary-day split. Every beneficiary transfer's send job dies. The transfers stay `pending` forever, the customer's money sits in `transfers_in_flight`, the split shows "pending", the account can't be closed, and no alert fires. Worse, Monnify might actually have accepted the first attempt (the timeout came after acceptance), so the money left but our books still say in flight. **Fix:** make a failed send also schedule `check_transfer` (or treat send and reconcile as one job that never dies while the transfer is pending). On `KillJob` for `send_transfer`, enqueue a check. Add a periodic sweep for `pending` transfers older than N minutes with no queued job. |
| M4-2 | **High** (availability) | **A panic in any job handler crashes the process, and it repeats.** `jobs.Worker.RunOnce` (`platform/jobs/worker.go:56`) has no `recover()` and runs in a bare goroutine (`cmd/server/main.go:219`). The HTTP `recoverer` doesn't cover it. A nil dereference on an unexpected payload (any handler, including ones that decode third-party data) kills the server. The claim transaction rolls back, the job is `pending` again, and the process crashes again after restart: a poison-pill crash loop that takes the API down with it. **Fix:** `defer func(){ if v := recover(); v != nil { herr = fmt.Errorf("panic: %v", v) } }()` around the handler call, so a panic becomes an ordinary retryable error and eventually a dead job. |
| M4-3 | Medium | **Account-name lookup has no rate limit.** `POST /api/beneficiaries/resolve` (`destinations/adapters/http/handlers.go:43,169-176`) needs only a verified-email customer session (no KYC, no limit). Each call is a paid or quota-limited Monnify name enquiry. **Exploit:** a scripted account walks `bankCode × accountNumber` and harvests the account holder names of real Nigerian bank accounts (a PII oracle), and burns the Monnify quota for everyone. **Fix:** a per-user `allow()` window (for example 10/min, 50/day) reusing identity's rate-limit pattern, and optionally require KYC. |

---

## M5: Visibility and admin

### Strengths
- **Every customer read is scoped by `user_id` taken from the session**, never from the URL:
  - The transactions query filters postings to the user's salary account or the user's wallets (`db/queries/reporting/transactions.sql`), and the transfers join adds `t.user_id = @user_id`.
  - Detail, receipt and the wallet/beneficiary filters go through the same query.
  - Wallet and beneficiary activity return an `owned` flag (`reporting/destinations.sql`).
- **Admin routes** are grouped behind `RequireRole(admin)` in every context:
  - `reporting/adapters/http/handlers.go:51-61`
  - `payments/adapters/http/handlers.go:52-55`
  - `destinations/adapters/http/handlers.go:51-56`
  - `splitting/adapters/http/handlers.go:55-59`

  They are read-only, except pay-in. Beneficiary account numbers are masked for admins (`destinations/adapters/http/handlers.go:82-93`).
- **CSV injection is neutralised** (`reporting/app/statement.go:150-155`). Statement span is capped at 366 days (`:75`). The download filename is sanitised (`handlers.go: safeName`). Receipts are refused until a transaction succeeds.
- **Email is built with `html/template`** and `missingkey=error` (`notifications/app/email.go:54-57`), so customer-supplied names are escaped.
- **Web push is protected against SSRF:** an allow-list of push-service hosts, https only, no IP literals, no ports, no userinfo (`notifications/app/push.go:39-58`). Redirects are not followed (`webpush/sender.go`).
- **Notifications are deduplicated by a unique key**, so a retried job never notifies twice (`notify.go:143-149`).

### Could do better
- **The transactions query builds the user's whole history in a derived table and then filters and pages it** (`transactions.sql`). Keyset paging can't be pushed below the `GROUP BY`, so each page costs O(all of the user's postings). It's acceptable now; index-backed paging on `journal_entries(created_at, id)` with a semi-join would scale.
- The `q` search goes into `ILIKE` patterns. Check that `%` and `_` from the user are escaped in `reporting/app/transactions.go` (not a security issue, only a correctness one; **unconfirmed**).
- **Admin pay-ins aren't written to `audit_events`.** The only record is the `admin_pay_ins` row written *after* the money is recorded (`money_in.go:186-191`) and a log line. If that insert fails, there's a credited salary with no admin attribution.

### Security findings
| # | Severity | Finding |
|---|---|---|
| M5-1 | **High** (in a live deployment) | **The admin simulated pay-in has no environment gate.** `POST /api/admin/pay-ins` (`payments/adapters/http/handlers.go:54`, `payments/app/money_in.go:162-193`) signs a webhook with the real Monnify secret and credits the customer's salary account, with no backing money. With `MONNIFY_WALLET_ACCOUNT` set and `PAYOUTS_SIMULATED` unset (the configuration `config.RealPayouts()` describes), the auto-split then sends **real** bank transfers out of the company's Monnify wallet. **Exploit:** a phished admin password, or an insider, verifies a customer they control and posts pay-ins up to ₦10,000,000 each with no daily cap, and the money leaves through beneficiaries. **Fix:** enable pay-in only when `cfg.PayoutsSimulated` (or a sandbox Monnify base URL), and return 404 otherwise. Also: a daily cap, a re-check of the admin's password, and an `audit_events` row written in the same transaction as the credit. |
| M5-2 | Medium | **Admin reads of customer data are mostly unaudited.** Only `GET /api/admin/users/{id}` writes `admin_viewed_user` (`reporting/adapters/http/admin.go:59-70`). These routes return the same customer data with **no** audit row: `/admin/users/{id}/transactions` (`admin.go:42`, whose comment assumes "the page around it already logged the view"), `/admin/users/{id}/wallets`, `/beneficiaries`, `/split-rules` and `/splits`. A curl client skips the page. **Fix:** audit inside each admin handler, or in one admin-group middleware keyed on `{id}`. |
| M5-3 | Low | **Admin user search** (`/admin/users?q=`) has no cap on the length of `q`. That's harmless with sqlc parameters, but cap it at about 100 characters. |

---

## M6: UI rebuild to Figma and polish

### Strengths
- **No `dangerouslySetInnerHTML`, `innerHTML`, `eval` or `localStorage`/`sessionStorage`** anywhere in `web/src`. React escapes all server strings, and the strict CSP is the backstop.
- **Token links are scrubbed from the address bar** after they're read (`web/src/pages/ResetPassword.tsx:21`, `VerifyEmail.tsx:18`), together with `Referrer-Policy: no-referrer`.
- `RequireAuth` sends users to sign-in with an encoded `next` path, and `safeNext` refuses absolute and protocol-relative URLs (`useMe.ts:25-29`).
- The production dependency surface is small (React, React Router, TanStack Query, react-hook-form, Tailwind), and `npm audit --omit=dev` reports nothing.

### Could do better
- The client-side role gating is cosmetic, which is fine because every admin route is enforced on the server, as noted in `middleware.go:64-66`.
- See M1-3 for `safeNext`.

---

## Cross-cutting checks

| Area | Result |
|---|---|
| AuthN / session | Strong (M1). |
| Cookie flags | `__Host-`, Secure, HttpOnly, SameSite=Strict. |
| CSRF | Three layers. The webhook is exempt in practice: server-to-server requests carry no `Sec-Fetch-Site` or `Origin`. |
| Reset and verify tokens | Hashed, expiring, single-use, purpose-bound; other reset tokens voided. |
| Rate limiting | Login, register, forgot, resend, change and close password, KYC checks. **Missing:** reset-password (M1-1), account resolve (M4-3). |
| IDOR | None found. Every customer query uses the session `user_id`, and every `{id}` route re-scopes by owner. |
| Admin-only routes | All behind `RequireRole(admin)`. |
| Webhook signature and replay | HMAC-SHA512 over the raw body, constant-time compare; replay deduplicated by reference. No timestamp window, which is acceptable because the deduplication makes a replay harmless. |
| Money races | Serialised by the salary row lock; idempotency keys everywhere. |
| Ledger invariants | Balanced and append-only, enforced by the DB. Non-negative balances are app-only. |
| Integer money | Yes, end to end. |
| SQL injection | None (sqlc, bound parameters). |
| PII | BVN/NIN never stored in full; the sealed copy only lives in the job. Phone and ID masked in views. |
| Secrets | From env only; config errors never echo values; no secrets logged. |
| Error leakage | Every `writeErr` / `reply` logs internally and returns a generic 500. |
| Audit | Auth and KYC events are audited. Gaps: M5-1, M5-2. |
| Dependencies | npm clean; Go not scanned (`govulncheck` absent). |

---

## Overall architecture assessment

**Grade: strong.** The design choices are the right ones for money, and almost all of them are explained in the code comments:

- Hexagonal contexts with ports.
- Ledger as the source of truth, with no stored balances.
- Transactional outbox instead of a broker.
- Row locks plus idempotency keys instead of distributed locks.
- A pure split function.
- Separate admin and customer doors.

An interviewer will mostly probe the edges:

- What happens when retries run out (M4-1)?
- What happens when a background goroutine panics (M4-2)?
- Who can mint money (M5-1)?
- How does `SUM(postings)` scale?

Have answers ready for those four.

---

## Prioritised fix list

### Critical / High (fix first)
1. **High.** A job handler panic crashes the server and crash-loops. `backend/internal/platform/jobs/worker.go:56`. Wrap the handler call in a `recover()` that turns the panic into `herr`, so it is retried and eventually marked dead.
2. **High.** A transfer whose send job runs out of retries stays `pending` forever, with the money in `transfers_in_flight` and nothing reconciling it. `backend/internal/payments/app/transfers.go:88-99` together with `backend/internal/platform/jobs/worker.go:68-69`. Schedule `check_transfer` on every send failure, not only after a successful send. Add a sweep job for stale `pending` transfers. Alert on dead `send_transfer` and `provision_account` jobs.
3. **High** (live deployments). The admin simulated pay-in mints unbacked money that real payouts can send out. `backend/internal/payments/adapters/http/handlers.go:54` and `backend/internal/payments/app/money_in.go:162`. Register the route only when payouts are simulated or Monnify is the sandbox. Add a daily cap and an admin password re-check, and write an `audit_events` row in the credit transaction.

### Important
4. **Medium.** `/auth/reset-password` runs Argon2 before checking the token, with no rate limit (CPU denial of service). `backend/internal/identity/app/password_reset.go:62-68`. Consume and validate the token first, then hash; or add a per-IP `allow()` window before hashing.
5. **Medium.** `/beneficiaries/resolve` has no rate limit: a bank account-name harvesting oracle that also burns the Monnify quota. `backend/internal/destinations/adapters/http/handlers.go:43,169`. Add a per-user rate limit (for example 10/min, 50/day); consider requiring KYC.
6. **Medium.** Admin reads of a customer's transactions, wallets, beneficiaries, rules and splits leave no audit row. `backend/internal/reporting/adapters/http/admin.go:42`, `backend/internal/destinations/adapters/http/handlers.go:70,82`, `backend/internal/splitting/adapters/http/handlers.go:72,82`. Audit in each admin handler, or in one admin middleware keyed on `{id}`.
7. **Medium.** KYC provider calls run inside a DB transaction that holds a row lock for up to 20 s, which can exhaust the pool. `backend/internal/kyc/app/identity.go:21-80` and `selfie.go:34-98`. Commit an "in progress" state, call the provider outside the transaction, and write the result in a second transaction.
8. **Medium.** The `splitting/app` and `payments/app` packages have no unit tests. Add table tests for the `settleTransfer` transitions, `checkDelay`, `Status()` and `AttemptSummary`.
9. **Low-Medium.** Closing an account checks for money outside the closing transaction (TOCTOU), so a closed account can end up holding money. `backend/internal/identity/app/closure.go:49-57`. Lock the salary account and re-check inside the closing transaction.

### Minor
10. **Low.** Two users submitting the same BVN at once: the loser gets a 500 and costs a second Dojah call. `backend/internal/kyc/app/identity.go:41`. Take an advisory lock on the fingerprint, or map the unique violation to `ErrIDInUse`.
11. **Low.** A FAILED → SUCCESS provider sequence is silently ignored as a duplicate (possible double payout). `backend/internal/payments/app/transfers.go:191-193`. Return a needs-attention outcome and log at error level.
12. **Low.** The auto-split ignores closure and eligibility. `backend/internal/splitting/app/execute.go:194-204`. Check `IsClosed` or eligibility, or pause rules when an account closes.
13. **Low.** A dead provisioning job keeps the sealed BVN in `jobs.payload`. `backend/internal/platform/jobs/worker.go:69`. Redact the payload when killing that kind of job.
14. **Low.** No MFA for admins. `backend/internal/identity/adapters/http/handlers.go:46-49`. Add TOTP for the admin role.
15. **Low.** The seal key is derived with `sha256(label||key)`. `backend/internal/shared/sealed/sealed.go:25`. Switch to HKDF-SHA256 (keep v1 for existing sealed payloads).
16. **Low.** `safeNext` accepts `/\…`. `web/src/auth/useMe.ts:27-29`. Also reject a leading `/\`.
17. **Low / performance.** Balances are `SUM` over all postings, and the transactions page computes the full history every time. `db/queries/ledger/ledger.sql: Balance`, `db/queries/reporting/transactions.sql`. Plan balance snapshots and index-driven keyset paging.
18. **Low / operability.** Add `govulncheck` to CI and worker liveness to `/healthz`.
