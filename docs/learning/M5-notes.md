# M5 notes: visibility, admin, notifications

## What we built

| Piece | Where | One line |
|---|---|---|
| Transactions read model | `reporting/` + `db/queries/reporting/transactions.sql` | One query over the ledger: list, filters, search, detail. No second table. |
| Receipts and statements | `reporting/app/statement.go`, `adapters/pdf` | Receipt PDF; statement CSV and PDF with opening and closing balances that reconcile. |
| Dashboard | `reporting/app/dashboard.go` | This (Lagos) month's salary and allocations, wallet total, unallocated. |
| Split history | `splitting` + `components/SplitRun.tsx` | Each run: base, available, every rule's requested → moved → outcome. |
| Wallet / beneficiary pages | `pages/WalletDetail.tsx`, `BeneficiaryDetail.tsx` | Linked rule, lifetime totals, recent activity. |
| Admin | `reporting/app/admin.go`, `payins.go`, `pages/admin/*` | Stats, users with eligibility, masked details (audited), salary payments, pay-in runs. |
| Settings | `identity/app/profile.go`, `closure.go`, `pages/Settings.tsx` | Profile, password change, account closure, notification preferences. |
| Notifications | `notifications/` | One notify job per event → in-app notice + email / push / SMS by preference. |

## 1. The read model: why there's no second table

The transactions page reads **straight from the ledger**: `journal_entries` + `postings` + `transfers`. There is no "transactions" table kept in sync.

- **One source of truth.** A second table would be a copy, and copies drift: a crash between writing the ledger and writing the copy means the screen lies about money. With one source, what the customer sees *is* what the ledger says.
- **Status is joined, not stored.** A transfer's line shows "Processing" while `transfers.status = 'pending'`. Then it shows "Successful" or "Failed / refunded" as later entries arrive. The original entry is never edited.
- **Cost:** the query is more complex (CASE on entry kind, joins), and it would need an index review or a projection table at real scale. At our size it's milliseconds.

## 2. How the statement reconciles

For a date range, the statement is:

```
opening  = balance of the customer's accounts (salary + wallets) before `from`
lines    = every posting to those accounts in [from, to)
closing  = opening + money in − money out
```

- An internal move (salary → wallet) shows **both sides**: out of Salary, into Wallet: Rent. That nets to zero, so the closing balance equals the money PaySplit holds for the customer (salary + wallets).
- `Reconciles()` checks the arithmetic: in and out are the sums of the lines, and opening + in − out = closing. A test checks it, and in the smoke test the closing was **₦90,000 = salary ₦60,000 + wallet ₦30,000**, matching the dashboard.
- Dates are **Lagos time**: a month is midnight to midnight WAT, not UTC.

## 3. Dedupe keys: notifying exactly once

Every notice has a **key** naming the event and the thing it's about:

| Event | Key |
|---|---|
| Salary received | `salary_received:<salary payment id>` |
| Split summary | `split_summary:<execution id>` |
| Transfer receipt / failed | `transfer_receipt:<transfer id>`, `transfer_failed:<transfer id>` |
| Verification result | `verification_result:<user>:<status>:<time>` |
| Monthly summary | `monthly_summary:<user>:<YYYY-MM>` |

- `notifications.key` is **UNIQUE**, and the insert is `ON CONFLICT (key) DO NOTHING`. If no row comes back, it's a replay, and the handler stops before queuing any email.
- **Same pattern as money.** Webhooks dedupe on the provider's event ID; notices dedupe on our key. Jobs are *at-least-once* (a crash after the work but before the job is deleted runs it again), so every handler must be safe to run twice.
- **The notify job is queued in the event's own transaction (outbox).** A salary that rolls back never notifies; a salary that commits always does.

## 4. Required vs optional notifications

- **Optional:** salary received, split summary, transfer receipts, monthly summary. A customer can switch each off per channel. No row in `notification_preferences` means **on**.
- **Required:** failed transfers (the money came back, and they must know) and the verification result (it decides whether they can use PaySplit at all). A saved "off" is ignored, and the API refuses to set one (409).
- **The in-app notice always exists.** Preferences only decide email, push and SMS.
- **Preferences can't touch money.** They're a separate table read only by the notify handler, and a test checks a change moves no postings and queues no jobs.

## 5. How web push works

1. **VAPID keys:** we generate an EC key pair (`go run ./cmd/vapidkeys`). The public key goes to the browser; the private key signs a short JWT on every send, proving the message is from us. No third-party account is needed.
2. **Subscribe:** the Settings switch asks permission, registers `/sw.js` (the service worker), and calls `pushManager.subscribe({userVisibleOnly: true, applicationServerKey})`. The browser returns an **endpoint** (a URL at Google/Mozilla/Apple) plus two keys, which we store.
3. **Send:** `webpush-go` encrypts the message with the browser's keys (the push service can't read it) and POSTs it to the endpoint with the VAPID JWT.
4. **Show:** the push service wakes the service worker, which shows the notification. Clicking it opens a path in the app.
5. **404 / 410 Gone** means the browser unsubscribed, so we delete that subscription. Other errors retry.

**Security:** the endpoint is a URL a client gives us that our server then calls (an SSRF risk). So we only accept https on the known push services' hosts, never follow redirects, and time out after 10 s.

## 6. Masking

| Data | Shown as | Where |
|---|---|---|
| Account numbers (admin views) | `******7890` | `shared/mask`: admins see enough to match, not to pay |
| Phone in SMS logs | `***4567` | `logsms`: logs never hold a full number or the message body |
| BVN / NIN | last 4 only, never in notices | KYC stores a keyed fingerprint, not the number |
| Notice bodies | no account numbers at all | they can show on a lock screen |

An admin opening a customer's details is **audited** (`admin_viewed_user`) and **fails closed**: if the audit write fails, the admin sees nothing.

## 7. Why reporting may read every table but never writes

- Reporting **joins across contexts** in SQL (ledger, splits, transfers, users), because screens need joined data, and doing those joins in Go across five services would be slow and fragile.
- It **never writes**. Its queries contain no INSERT, UPDATE or DELETE, so it can't break an invariant it doesn't own. Money moves only in payments, splitting and destinations, each under its own locks.
- **Ports run the other way:** identity asks reporting "is this account empty?" (closure) and notifications asks it for monthly figures, through interfaces wired in `main.go`. No context imports another (the architecture test fails the build if one does).

## 8. Account closure (FR-25)

- Only an **empty** account closes: no money in salary or wallets, no transfer in flight. Otherwise money would be stranded, or a failed transfer would refund into a closed account.
- **Nothing is deleted.** Ledger, payments and audit are records the law makes us keep. `closed_at` stops sign-in (403 `account_closed`), kills every session (checked again on every request), and blocks admin pay-ins.

## Likely interview questions

1. *Why no transactions table?* One source of truth; a copy drifts. Status comes from joins, and history is never edited.
2. *A webhook and its retry both fire the notify job. What does the customer get?* One notice: the unique key makes the second insert a no-op, and no email is queued.
3. *Why queue the notify job inside the money transaction instead of after it?* Outbox: there's no window where money moved but the notice was lost, or a notice went out for money that rolled back.
4. *How do you know the statement is right?* Opening + in − out = closing is checked in code and tests, and the closing equals salary + wallets from the ledger.
5. *Why can't a customer turn off failed-transfer emails?* It's about their money coming back; silence there causes real harm. It's required, enforced on the server.
6. *What's VAPID, and what does the push service see?* Our signing key pair. The push service sees only an encrypted blob and our JWT.
7. *What's the SSRF risk in web push?* The endpoint is client-supplied. We allowlist push service hosts, refuse redirects and set a timeout.
8. *Why does reporting read other contexts' tables?* Read-only joins for screens. Writes stay with the owner, and ports carry questions the other way.
9. *An admin views a customer and the audit insert fails. What happens?* 500: no data without an audit row (fail closed).
10. *How do you run a monthly job without cron?* It books itself in the job queue for the 1st at 08:00 Lagos. Startup books it with `INSERT … WHERE NOT EXISTS`, so restarts don't double it, and keys stop a re-run from double-sending.

## Known limits (honest list)

- **Push** works only once the user sets VAPID keys; no real delivery was tested in development.
- **SMS** has no provider: messages are logged (masked), never sent.
- **Closure** doesn't deactivate the Monnify reserved account. Money still arriving is recorded against the closed account.
- **Push retries** may repeat a message to a browser that already got it (best effort, by design).
- **The read model** is one big query. At real scale it would need index work or a projection table.
- **Monthly summary** is only as timely as the worker: if the server sleeps (Render free tier) at 08:00 on the 1st, it runs when the server wakes.

## Quiz results

Deferred until after submission (M2–M5 quizzes).
