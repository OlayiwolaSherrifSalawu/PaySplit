# PaySplit HTTP API

Every endpoint the server exposes, taken from the routers in `backend/internal/*/adapters/http` and [router.go](../backend/internal/platform/httpserver/router.go). Background on auth, CSRF and eligibility is in [ARCHITECTURE.md](ARCHITECTURE.md#3-request-lifecycle-and-middleware).

## Conventions

- **Base path:** `/api`. Same origin as the web app. There is no CORS.
- **Auth:** a session cookie (`__Host-ps_session` in production, `ps_session` in development) set by the login endpoints. `HttpOnly`, `SameSite=Strict`.
- **Roles:** `public` (no session needed), `any` (signed in, either role), `customer`, `admin`. Anonymous → 401 `unauthenticated`. Wrong role → 403 `forbidden`.
- **KYC guard:** routes marked *KYC* need an approved verification. Otherwise 403:
  ```json
  {"error": "kyc_required", "message": "Verify your identity to use this feature.", "nextStep": "identity"}
  ```
- **Request bodies:** JSON with `Content-Type: application/json` (else 415 `unsupported_media_type`), at most 1 MiB (413 `body_too_large`), unknown fields rejected (400 `bad_request`), exactly one object.
- **Errors** always have this shape:
  ```json
  {"error": "validation_failed", "message": "Please fix the highlighted fields.", "fields": {"email": "Enter a valid email"}}
  ```
  `fields` appears only for field errors. Rate-limited identity calls add `"retryAfterSeconds"` and a `Retry-After` header.
- **Common errors on every route:** 403 `cross_origin` (cross-site unsafe request), 404 `not_found` (unknown path, or an ID that isn't yours), 500 `internal_error`.
- **Money:** amounts in requests are naira strings (`"5000"`, `"5000.50"`, at most 2 decimals, no commas). Responses give `xxxKobo` (integer) plus `xxx` (formatted string like `"5,000.50"`). Percentages in requests are strings like `"12.5"`. Responses give `percentBps` and `percent`.
- **Dates:** query dates are `YYYY-MM-DD` Lagos calendar days, both inclusive. Timestamps in responses are RFC 3339.
- **IDs** are UUIDs. A malformed ID in a path is a 404.
- **Caching:** every `/api` response has `Cache-Control: no-store`.

---

## Health

| Method | Path | Role | Response |
|---|---|---|---|
| GET | `/healthz` | public | 200 `{"status":"ok","db":"ok"}`, or 503 `{"status":"degraded","db":"error"}` if the database ping fails within 2 s |

---

## Auth and profile

Source: [identity/adapters/http/handlers.go](../backend/internal/identity/adapters/http/handlers.go).

User shape (`user`): `{id, firstName, lastName, email, phone, role, emailVerified, createdAt}`. `phone` is only kept for admins.

| Method | Path | Role | Body | Success | Notable errors |
|---|---|---|---|---|---|
| POST | `/auth/register` | public | `{firstName, lastName, email, password, confirmPassword}` | 202 `{message}` | 400 `validation_failed`, 429 `rate_limited` |
| POST | `/auth/verify-email` | public | `{token}` | 200 `{message}` | 400 `invalid_or_expired_token` |
| POST | `/auth/resend-verification` | public | `{email}` | 202 `{message}` | 400, 429 |
| POST | `/auth/login` | public | `{email, password, remember}` | 200 `{user}` + cookie | 401 `invalid_credentials`, 403 `email_not_verified`, 403 `account_closed`, 429 |
| POST | `/auth/forgot-password` | public | `{email}` | 202 `{message}` | 400, 429 |
| POST | `/auth/reset-password` | public | `{token, password, confirmPassword}` | 200 `{message}` | 400 `validation_failed`, 400 `invalid_or_expired_token` |
| POST | `/auth/logout` | any | none | 204, cookie cleared | 401 |
| GET | `/auth/me` | any | none | 200 `{user}` | 401 |
| PATCH | `/auth/me` | any | `{firstName, lastName, phone}` | 200 `{user}` | 400 (a customer must send `phone: ""`) |
| POST | `/auth/me/password` | any | `{currentPassword, newPassword, confirmPassword}` | 200 `{message}` | 400 (`fields.currentPassword` when wrong), 429 |
| POST | `/auth/me/close` | any (customers only) | `{password}` | 204, cookie cleared | 400 (`fields.password`, or `fields.account` when money or a pending transfer remains), 403 `forbidden` for admins, 429 |
| POST | `/admin/auth/login` | public | `{email, password, remember}` | 200 `{user}` + cookie | 401 `invalid_credentials` (also for a customer using this door), 429 |
| GET | `/admin/me` | admin | none | 200 `{user}` | 401, 403 |

Notes:

- Register, resend and forgot return the same message whether or not the account exists. A duplicate registration emails the owner instead.
- Without `remember`, the cookie has no expiry (it ends with the browser). The server-side session limits apply either way.
- Changing the password signs out every other session. Reset and closure sign out every session.
- Rate limits are listed in [ARCHITECTURE.md](ARCHITECTURE.md#rate-limits).

---

## KYC

Source: [kyc/adapters/http/handlers.go](../backend/internal/kyc/adapters/http/handlers.go). All customer-only.

Every success returns the KYC view:

```json
{"status": "in_progress", "nextStep": "selfie", "country": "NG", "phoneMasked": "…", "idType": "nin",
 "idMasked": "…6789", "attemptsLeft": 3, "lastFailure": ""}
```

- `status`: `not_started`, `in_progress`, `action_required`, `approved`, `rejected`, `pending_review`, `reverification_required`.
- `nextStep`: `profile`, `identity`, `selfie`, `done`, `support`, `wait` (under review).
- `lastFailure`: `not_found`, `name_mismatch`, `dob_mismatch`, `id_in_use`, `not_live`, `face_mismatch`, or `""`.

| Method | Path | Body | Notable errors |
|---|---|---|---|
| GET | `/kyc` | none | none |
| PUT | `/kyc/profile` | `{country, phone}` (country `NG`, Nigerian mobile) | 400, 409 `kyc_closed`, 409 `verification_in_progress` |
| POST | `/kyc/identity` | `{idType: "bvn"\|"nin", number: 11 digits, dob: "YYYY-MM-DD"}` | 400, 409 `wrong_step`, 409 `kyc_closed`, 409 `id_in_use`, 409 `verification_in_progress`, 429 `rate_limited`, 503 `provider_unavailable` |
| POST | `/kyc/selfie` | `{idType, number, image}` (`image` is base64 JPEG, no `data:` prefix, ≤ 700 KB decoded; `number` must be the ID that passed) | same as identity |
| POST | `/kyc/review` | none: a rejected customer asks for a review | 409 `kyc_not_reviewable` |

A failed identity or selfie check is still a 200. Read `status`, `attemptsLeft` and `lastFailure`. Provider errors (503) don't use an attempt.

---

## Salary schedule and account

Source: [payments/adapters/http](../backend/internal/payments/adapters/http).

| Method | Path | Role | Body | Success | Notable errors |
|---|---|---|---|---|---|
| GET | `/salary-schedule` | customer | none | 200 `{day, nextExpectedDate, awaiting, awaitingDate?}` (`day: 0` and empty date when unset) | none |
| PUT | `/salary-schedule` | customer | `{day}` (1 to 31) | 200 same shape | 400 |
| GET | `/salary-account` | customer | none | 200 `{status: "pending"\|"ready"\|"failed", bankName, accountNumber, accountName, balanceKobo, balance, recentPayments: [{reference, amountKobo, amount, paidAt}]}` (last 5) | none |
| POST | `/salary-account/retry` | customer | none | 200 same shape. Tries a `failed` account again | none |

The salary day is display only. Nothing is triggered by it. `awaiting` is true once this month's expected date has passed with no salary since.

---

## Webhooks

| Method | Path | Role |
|---|---|---|
| POST | `/webhooks/monnify` | public, authenticated by signature |

- Header `monnify-signature`: hex HMAC-SHA512 of the raw body with the Monnify secret key. Checked before parsing.
- Body at most 64 KB.
- Handles pay-ins (`SUCCESSFUL_TRANSACTION` into a `RESERVED_ACCOUNT`, `PAID`, `NGN`) and payout outcomes (`SUCCESSFUL_DISBURSEMENT`, `FAILED_DISBURSEMENT`, `REVERSED_DISBURSEMENT`).

| Status | Body | Meaning |
|---|---|---|
| 200 | `{"status":"credited"}` | Salary recorded, split queued |
| 200 | `{"status":"duplicate"}` | Already recorded, or a transfer status that can't move (replay) |
| 200 | `{"status":"ignored"}` | Not an event PaySplit acts on |
| 200 | `{"status":"transfer_updated"}` | Payout outcome applied |
| 200 | `{"status":"unknown_account"}` | No salary account with that reference. Logged as needing attention. |
| 200 | `{"status":"unknown_transfer"}` | Not one of our payout references. Logged. |
| 200 | `{"status":"amount_mismatch"}` | Payout amount differs from ours. Ignored and logged. |
| 400 | `bad_payload` | Signed but unreadable |
| 401 | `bad_signature` | Missing or wrong signature |
| 413 | `body_too_large` | Over 64 KB |
| 500 | `internal_error` | Our failure. The provider should retry. |

**Idempotency:** a pay-in's ledger reference is `salary:monnify:<transactionReference>` (unique), backed by `UNIQUE(provider, provider_reference)` on `salary_payments`. Replays, including concurrent ones, credit once. Payout outcomes are applied under a row lock and only move forward.

---

## Wallets

Source: [destinations/adapters/http/handlers.go](../backend/internal/destinations/adapters/http/handlers.go). Customer-only.

Wallet shape: `{id, name, category, description, targetKobo, target, balanceKobo, balance, progressPercent, createdAt}`. `target` is `""` and `targetKobo` is `null` with no target.

Categories: `savings`, `emergency`, `rent`, `bills`, `education`, `travel`, `investment`, `other`.

| Method | Path | Body | Success | Notable errors |
|---|---|---|---|---|
| GET | `/wallets` | none | 200 `{wallets: [...]}` (active only) | none |
| POST | `/wallets` | `{name, category, target, description}` (`target` naira or `""`) | 201 wallet | 400 (bad fields, name taken, more than 10 wallets) |
| GET | `/wallets/{id}` | none | 200 wallet | 404 |
| PATCH | `/wallets/{id}` | same as POST | 200 wallet | 400, 404 |
| DELETE | `/wallets/{id}` | none | 204 (archived, not deleted) | 404, 409 `wallet_not_empty` |
| POST | `/wallets/{id}/withdraw` | `{amount, requestId}` | 200 wallet (after the move) | 400 (`amount` over the balance, missing `requestId`), 403 `kyc_required`, 404 |
| GET | `/wallets/{id}/activity` | none | 200 `{allocatedKobo, allocated, movedBackKobo, movedBack}` (lifetime) | 404 |

**Withdraw** moves money from the wallet back to the salary account. *KYC* (`wallet_to_salary`). The browser makes `requestId` once and resends it on a retry. A request ID that already moved money returns the wallet as it is now and moves nothing. A request ID used on a different wallet is a 404.

---

## Banks and beneficiaries

Customer-only. Beneficiary shape: `{id, bankCode, bankName, accountNumber, accountName, nickname, category, narration, createdAt}`.

Categories: `family`, `personal`, `rent`, `utilities`, `education`, `bills`, `other`.

| Method | Path | Body | Success | Notable errors |
|---|---|---|---|---|
| GET | `/banks` | none | 200 `{banks: [{code, name}]}` (cached 24 h) | 503 `provider_unavailable` |
| POST | `/beneficiaries/resolve` | `{bankCode, accountNumber}` | 200 `{accountName}` | 400 (bad number, unknown bank, no such account), 503 |
| GET | `/beneficiaries` | none | 200 `{beneficiaries: [...]}` | none |
| POST | `/beneficiaries` | `{bankCode, accountNumber, nickname, category, narration}` | 201 beneficiary | 400 (incl. more than 20), 409 `beneficiary_exists`, 503 |
| GET | `/beneficiaries/{id}` | none | 200 beneficiary | 404 |
| PATCH | `/beneficiaries/{id}` | `{nickname, category, narration}` | 200 beneficiary | 400, 404 |
| DELETE | `/beneficiaries/{id}` | none | 204 (archived) | 404 |
| GET | `/beneficiaries/{id}/activity` | none | 200 `{sentKobo, sent, pendingKobo, pending}` | 404 |

There is no `accountName` field on create: the server looks the name up at the bank and saves the bank's answer. Bank and account number can't be edited.

---

## Split rules and splits

Source: [splitting/adapters/http/handlers.go](../backend/internal/splitting/adapters/http/handlers.go). Customer-only.

Rule shape: `{id, name, destinationType, destinationId, destinationLabel, destinationCategory, destinationActive, amountKind, amountKobo?, amount?, percentBps?, percent?, priority, status, createdAt}`.

| Method | Path | Body | Success | Notable errors |
|---|---|---|---|---|
| GET | `/split-rules` | none | 200 `{rules: [...]}` | none |
| POST | `/split-rules` | `{name, destinationType: "wallet"\|"beneficiary", destinationId, amountKind: "fixed"\|"percent", amount, percent, priority}` | 201 rule (status `draft`) | 400, 409 `rule_exists` |
| GET | `/split-rules/{id}` | none | 200 rule | 404 |
| GET | `/split-rules/{id}/history` | none | 200 `{runs: [{executionId, createdAt, trigger, requestedKobo, requested, allocatedKobo, allocated, availableBeforeKobo, availableBefore, outcome, reason, transferStatus?, entryId}]}` (last 20) | 404 |
| PATCH | `/split-rules/{id}` | `{name, amountKind, amount, percent, priority}` | 200 rule (status kept) | 400, 404 |
| DELETE | `/split-rules/{id}` | none | 204 (soft delete) | 404 |
| POST | `/split-rules/{id}/activate` | none | 200 rule | 403 `kyc_required`, 404, 409 `destination_unavailable` |
| POST | `/split-rules/{id}/pause` | none | 200 rule | 404 |
| GET | `/splits` | none | 200 `{executions: [...]}` (last 20) | none |
| GET | `/splits/preview` | none | 200 `{availableKobo, available, allocatedKobo, allocated, lines: [...]}` | none |
| POST | `/splits/run` | `{requestId}` | 200 execution | 400 (missing `requestId`), 403 `kyc_required`, 409 `nothing_to_split`, 409 `no_active_rules` |

Validation: `name` 1 to 60 characters. `priority` 1 (first) to 10 (last). Fixed `amount` > 0. `percent` 0.01 to 100. One rule per destination. The destination can't change after creation.

Execution shape: `{id, trigger: "auto"|"manual", status: "successful"|"partial"|"pending"|"failed", createdAt, baseKobo, base, availableKobo, available, allocatedKobo, allocated, walletsKobo, wallets, beneficiariesKobo, beneficiaries, remainingKobo, remaining, lines}`.

Line shape: `{priority, ruleId, destinationType, destinationLabel, requestedKobo, requested, allocatedKobo, allocated, outcome, reason, transferStatus?, entryId}`. `outcome` is `allocated`, `skipped_insufficient_funds`, `skipped_nothing_to_allocate` or `skipped_destination_unavailable`.

**Run Now idempotency:** the browser makes `requestId` when the preview opens. A retry with the same ID returns the first run (unique `(user_id, request_id)`). Concurrent runs for one customer are serialized by a lock on their salary account. A run splits only salary payments that no run has split yet, so Run Now after an automatic split answers 409 `nothing_to_split`; the preview then has `availableKobo: 0`.

---

## Transactions, statements, dashboard

Source: [reporting/adapters/http/handlers.go](../backend/internal/reporting/adapters/http/handlers.go). Customer-only. Read-only.

### `GET /transactions`

Query parameters, all optional:

| Param | Values |
|---|---|
| `type` | `salary`, `wallet_allocation`, `transfer`, `refund`, `reversal`, `withdrawal` |
| `status` | `successful`, `pending`, `failed`, `reversed` |
| `scope` | `wallets` (anything in or out of any wallet) |
| `walletId`, `beneficiaryId` | UUID |
| `from`, `to` | `YYYY-MM-DD` |
| `q` | search on reference or description |
| `cursor` | opaque, from `nextCursor` |
| `limit` | 1 to 100, default 25 |

Response: `{items: [{id, reference, type, description, source, destination, direction: "in"|"out"|"internal", amountKobo, amount, status, createdAt, attempts, retrying}], nextCursor}`. `nextCursor` is `""` on the last page. `id` is the journal entry ID.

Errors: 400 `validation_failed` (bad filter, `to` not after `from`, expired cursor).

### Other reporting routes

| Method | Path | Success | Notable errors |
|---|---|---|---|
| GET | `/transactions/{id}` | 200 list item plus `{providerReference, failureReason, nextStep, feeKobo: 0, fee, executionId, ruleId, trigger, receiptAvailable, lastAttemptAt}` | 404 |
| GET | `/transactions/{id}/receipt.pdf` | 200 PDF download | 404, 409 `receipt_unavailable` (only successful transactions) |
| GET | `/statements?from=&to=&format=csv\|pdf` | 200 CSV or PDF download. Defaults: this Lagos month, CSV. | 400 (bad dates, span over 366 days, bad format) |
| GET | `/dashboard` | 200 `{month, salaryReceivedKobo, salaryReceived, allocatedKobo, allocated, walletTotalKobo, walletTotal, unallocatedKobo, unallocated, activeRules, canRunSplit}` | none |
| GET | `/dashboard/cash-flow?months=1..12` | 200 `{months: [{month, label, toWalletsKobo, toWallets, toBeneficiariesKobo, toBeneficiaries}]}` (default 9, oldest first) | 400 |

Statements cover the salary account plus wallets. Opening + money in − money out = closing.

---

## Notifications and push

Source: [notifications/adapters/http/handlers.go](../backend/internal/notifications/adapters/http/handlers.go).

| Method | Path | Role | Body | Success | Notable errors |
|---|---|---|---|---|---|
| GET | `/push/key` | public | none | 200 `{publicKey}` | 404 `push_disabled` when VAPID keys aren't set |
| GET | `/notification-preferences` | customer | none | 200 `{channels: ["email", "push"?, "sms"?], events: [{event, label, required, channels: {email: true, …}}]}` | none |
| PUT | `/notification-preferences` | customer | `{event, channel, enabled}` | 200 preferences | 400 `validation_failed` (unknown event or channel), 409 `required` |
| GET | `/notifications` | customer | none | 200 `{unread, items: [{id, event, title, body, readAt, createdAt}]}` (newest 30) | none |
| POST | `/notifications/read` | customer | none | 204 (marks all read) | none |
| POST | `/push/subscriptions` | customer | `{endpoint, keys: {p256dh, auth}}` (the browser's `PushSubscription.toJSON()`) | 204 | 400 (endpoint not a known push service) |
| DELETE | `/push/subscriptions` | customer | `{endpoint}` | 204 | none |

Events: `salary_received`, `split_summary`, `transfer_receipt`, `monthly_summary`, `verification_result` (required), `transfer_failed` (required).

---

## Admin

All routes need role `admin`. Every one is read-only except the pay-in and the two KYC review actions.

| Method | Path | Query / body | Success | Notable errors |
|---|---|---|---|---|
| GET | `/admin/stats` | none | 200 `{totalUsers, verifiedUsers, unverifiedUsers, pendingUsers, salaryPaidKobo, salaryPaid, testSalaryPaidKobo, testSalaryPaid}` | none |
| GET | `/admin/users` | `?q=&kyc=verified\|unverified&page=` | 200 `{items: [user row], page, pages, total}` (25 per page) | 400 |
| GET | `/admin/users/{id}` | none | 200 user row plus `{phone, idLast4, identityPassedAt, selfiePassedAt, balanceKobo, balance, payments}` | 404 (not a customer), 500 if the audit write fails |
| GET | `/admin/users/{id}/transactions` | same filters as `/transactions` | 200 page | 400, 404 |
| GET | `/admin/users/{id}/wallets` | none | 200 `{wallets}` | none |
| GET | `/admin/users/{id}/beneficiaries` | none | 200 `{beneficiaries}` with masked account numbers | none |
| GET | `/admin/users/{id}/split-rules` | none | 200 `{rules}` | none |
| GET | `/admin/users/{id}/splits` | none | 200 `{executions}` | none |
| GET | `/admin/salary-payments` | `?q=&from=&to=&splitStatus=successful\|partial\|pending\|failed\|not_split&page=` | 200 `{items: [{id, userId, customer, email, amountKobo, amount, providerReference, paidAt, splitStatus, test}], page, pages, total}` | 400 |
| GET | `/admin/pay-ins` | none | 200 `{runs: [...]}` (latest 20) | none |
| GET | `/admin/pay-ins/{id}` | none | 200 `{id, admin, userId, customer, amountKobo, amount, reference, outcome, createdAt, salaryConfirmed, split}` (`split` is `null` until the salary has been split) | 404 |
| POST | `/admin/users/{id}/kyc/reverify` | none | 200 KYC view. The customer must verify again | 404, 409 `kyc_not_reviewable` |
| POST | `/admin/users/{id}/kyc/decline-review` | none | 200 KYC view. A review stays rejected | 404, 409 `kyc_not_reviewable` |
| POST | `/admin/pay-ins` | `{userId, amount}` | 200 `{id, outcome, reference}` | 400 (`userId` not a UUID, bad amount, over ₦10,000,000), 403 `kyc_required` (not approved, closed, unknown, or not a customer), 409 `no_salary_account` |

User row: `{id, name, email, kycStatus, closed, eligible, ineligibleReason, createdAt, country, idType, salaryAccount: {bankName, accountNumber (masked), accountName} | null, totalPaidKobo, totalPaid, salaryDay, lastSalaryKobo, lastSalary, paidThisMonth}`.

**Pay-in idempotency:** each call makes a new `SIM-<uuid>` reference, so two clicks are two pay-ins. The salary itself goes through the webhook path, so the reference can only be credited once.

**Audit:** `GET /admin/users/{id}` writes `admin_viewed_user` to `audit_events` before it answers. Reading any other part of a customer's data writes `admin_viewed_user_<what>`.
