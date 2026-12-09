# PaySplit

PaySplit receives a user's salary into a dedicated collection account and splits it automatically, using rules the user sets, into savings wallets and bank transfers to other people. Every movement is recorded in a double-entry ledger.

- **Live app:** <https://paysplit-5kze.onrender.com> (free Render instance; the first request after a quiet spell can take ~15 s)
- **Demo video:** _link added at submission_
- **Tool-choice write-up:** [docs/TOOL-CHOICES.md](docs/TOOL-CHOICES.md)

---

## Contents

1. [What it does](#what-it-does)
2. [Try it on the live site](#try-it-on-the-live-site)
3. [How it works](#how-it-works)
4. [Run it locally](#run-it-locally)
5. [Tests](#tests)
6. [Deployment](#deployment)
7. [What's real and what's simulated](#whats-real-and-whats-simulated)
8. [Limits and simplifications](#limits-and-simplifications)
9. [Repository map](#repository-map)

---

## What it does

**Customer**
- Sign up, verify email, sign in and sign out. Reset a password, change a password, edit profile, close the account.
- Identity verification (Nigeria): **BVN or NIN** checked with Dojah, then a **selfie liveness and face match**. Until verification is approved, a user can set things up (wallets, beneficiaries, draft rules) but can't move money. The **backend** enforces this on every money route.
- A **dedicated salary account** (a Monnify reserved account) is created after approval, plus an expected salary date.
- **Wallets** with optional savings targets. Money can be moved from a wallet back to the salary account.
- **Beneficiaries**, with the account name confirmed by a bank lookup before saving.
- **Split rules**: a fixed amount or a percentage, a priority from 1 to 10, and a status of draft, active or paused. One rule per destination.
- **Splits** run **automatically when salary arrives**, once per payment, and can also be run on demand ("Run now", with a preview first).
- If the money runs short, a rule is **skipped, never partly paid**, and the reason is shown. Whatever is left stays in the salary account.
- **Dashboard**, **transaction history** with filters and search, **transaction detail**, **PDF receipts**, and **CSV/PDF statements** for any period.
- **Notifications** in the app, by email and by browser push (optional). Users choose which ones they get; failed-transfer and verification notices can't be turned off.

**Admin** (a separate login area)
- User list with stats and user detail. Personal data is masked, and opening a customer's details is audit-logged.
- Pay-in to an eligible customer's salary account (sandbox), then a page that follows that pay-in through to the split it triggered.
- Admin profile, password and settings.

---

## Try it on the live site

1. **Register** with a real email address (the verification email is real, sent by Brevo) and verify it.
2. **Identity:** choose Nigeria and **NIN `70123456789`**. Dojah's sandbox only knows its own test person, so register as **John Musa**, date of birth **1982-01-01**, for the check to pass. Any other name gives a genuine "Action required" result.
3. **Selfie:** allow the camera and take one photo. Dojah's sandbox runs the liveness and face-match check on it.
4. Your **salary account** appears on the dashboard.
5. Add a **wallet** and a **beneficiary**, create **rules** and activate them.
6. An admin sends a **pay-in** (admin credentials are provided with the submission). The split runs on its own within seconds. Then look at the dashboard, the split history, the transactions, a receipt and the statement.
7. **To see a failed transfer and its refund:** make a fixed rule whose amount ends in **13 kobo** (e.g. ₦1,000.13). Its transfer fails, and the money comes back to the salary account as a separate refund entry.

---

## How it works

```mermaid
flowchart LR
  B[Browser<br/>React SPA] -- same-origin JSON + cookie --> S[Go server<br/>chi router]
  S --> DB[(PostgreSQL<br/>Neon)]
  S -- jobs table<br/>SKIP LOCKED --> W[Worker<br/>same process]
  W --> M[Monnify sandbox<br/>accounts · names · payouts]
  W --> D[Dojah sandbox<br/>BVN/NIN · liveness]
  W --> E[Brevo<br/>email]
  M -- signed webhooks --> S
```

**One deployable.** The React app is built and embedded in the Go binary, so one container serves the UI and the API from the same origin. That means no CORS, strict `SameSite` cookies, and one URL to deploy.

**Code organised by business area** (lightweight domain-driven design):
- `identity`, `kyc`, `ledger`, `destinations`, `splitting`, `payments`, `notifications`, `reporting`.
- Each has `domain/` (pure rules), `app/` (use cases and the interfaces it needs) and `adapters/` (Postgres, HTTP, providers).
- Contexts don't import each other. They are wired together in `cmd/server/main.go`.
- `internal/architecture_test.go` fails the build if a dependency points the wrong way.

### Money

- **Amounts are integer kobo** (`int64` / `BIGINT`). There are no floats anywhere in the money path, and the browser never does money arithmetic.
- **Percentages are basis points** (1 bp = 0.01%). A percentage share is `salary × bps / 10000`, **rounded down**, so allocations can never add up to more than the salary.
- **Double-entry ledger:** every movement is a journal entry whose postings **sum to zero**. This is checked in Go and again by a deferred database trigger at commit.
- **Balances are never stored.** They are summed from postings, so a balance can't drift from its history, and history is never edited. A failed transfer gets a **new reversing entry**; the original stays.
- Accounts are the user's salary account, one per wallet, *transfers in flight*, *external payouts* and *provider clearing*.
- Real money sits in one pooled provider balance. Wallets exist only in the ledger, and only beneficiaries receive real bank transfers.

### Never twice

| Risk | Protection |
|---|---|
| A webhook delivered twice | `UNIQUE(provider, provider_reference)` on salary payments, so a replayed pay-in posts nothing new. For transfers, the status can only move forward, so a replayed result changes nothing |
| The automatic split running twice for one salary | `UNIQUE(salary_payment_id) WHERE trigger = 'auto'` on split executions |
| "Run now" clicked twice, or racing the auto split | The user's salary ledger row is locked (`SELECT … FOR UPDATE`), and each click carries a request ID protected by a unique index |
| A transfer retried after a timeout | A fixed reference per transfer, also sent to Monnify. A repeat is rejected (`D05`), so we read the status instead of sending again |
| A lost or late webhook | A reconciliation job asks Monnify for the status by reference, backing off from 30 s to an hour, for 24 h |
| Status going backwards (late webhook) | Status changes only move forward; a finished transfer can't be reopened |
| A notification sent twice | One notify job per event, with a unique key (`ON CONFLICT DO NOTHING`), queued in the same transaction as the event |

**Background work** uses a Postgres-backed job queue: `FOR UPDATE SKIP LOCKED`, retries with backoff, and jobs inserted in the **same transaction** as the change that caused them (the outbox pattern). An email or provider outage never loses or duplicates work.

### Security

- **Passwords:** Argon2id, in PHC format. Login takes the same time whether or not the account exists (a dummy hash is checked), and repeated failures lock the account.
- **Sessions:** a random token in a `__Host-` cookie (`HttpOnly`, `Secure`, `SameSite=Strict`). Only its **hash** is stored. Sessions are deleted on password change and account closure.
- **CSRF** is blocked twice: by the strict SameSite cookie, and by Go's built-in cross-origin protection, which rejects cross-site POST, PUT and DELETE requests (`Sec-Fetch-Site`, falling back to Origin vs Host). A strict **Content-Security-Policy** (`default-src 'self'`) and security headers are on every response.
- **Authorization** is checked on the server for every route:
  - another customer's IDs return **404**, so they can't be probed;
  - a customer on an admin route gets **403**;
  - verification-based eligibility is decided only in the `kyc` context.
- **Webhooks** are verified with HMAC-SHA512 over the raw body, before any parsing.
- **Personal data:**
  - BVN/NIN are never stored: only a keyed hash (to stop one ID being used for two accounts) and the last 4 digits;
  - account and phone numbers are masked in the UI and the logs;
  - the selfie is not kept.
- **Input** is validated on the server with field-level messages, and sign-in, resend, reset and verification calls are rate limited.
- **Secrets** live only in environment variables, never in the repo. Production refuses to start without its required keys.

---

## Run it locally

**Needs:** Go 1.27+, Node 22+, Docker (for Postgres).

```bash
make dev-db        # Postgres 16 in Docker, with the dev and test databases
make run           # builds the web app, then serves everything on http://localhost:8080
```

No provider keys are needed locally. With keys left empty in development:
- KYC uses a fake that approves the demo identity (John Musa, NIN `70123456789`, DOB `1982-01-01`);
- the bank is a fake;
- emails are printed to the server log (verification links included).

Production refuses to start without real keys.

**Hot reload for the frontend:** keep the Go server running on :8080, then `cd web && npm install && npm run dev` and open <http://localhost:5173>. Vite forwards `/api` to Go, so the browser still sees one origin.

**An admin account** (the password is prompted, never passed as a flag):

```bash
make admin-local ARGS="create -email admin@example.com -first Ada -last Obi"
```

**Using real sandboxes locally:** copy `.env.example` to `.env`, fill in the keys it describes (Monnify, Dojah and Brevo sandbox accounts are all free), and export them before `make run`.

---

## Tests

```bash
make test          # Go (unit + database integration tests) and the web tests
```

- **Go: about 360 tests.**
  - The split algorithm is a pure function with its own unit tests.
  - Database tests run against real Postgres, not mocks. They cover: postings always balance, a replayed webhook creates one payment and one split, concurrent "Run now" calls allocate once, a timeout then retry pays once, a failed transfer restores the salary balance, another customer's IDs return 404, and statements reconcile (opening + in − out = closing).
- **Web: 88 tests** (Vitest and Testing Library). They cover screens, loading, empty and error states, and keyboard behaviour.
- **CI** (GitHub Actions) runs `go vet`, checks that the generated sqlc code is current, and runs the Go and web tests and the web build on every push.
- **Opt-in contract tests** (`go test -tags sandbox`) call the real Dojah and Monnify sandboxes. They're kept out of CI so it doesn't depend on a third-party sandbox.

---

## Deployment

- **Render** (free web service) builds the `Dockerfile`:
  1. Node builds the web app;
  2. Go compiles it into the binary;
  3. the binary runs on a distroless, non-root image.
- **Neon** provides PostgreSQL (free tier). Migrations (goose) run at startup, under a Postgres advisory lock.
- Configuration is in `render.yaml`; secrets are set in the Render dashboard.
- A GitHub Actions job pings `/healthz` every 10 minutes, so the free instance stays awake for webhooks and the demo.

---

## What's real and what's simulated

| Area | Provider | Status |
|---|---|---|
| Email | Brevo | **Real**: verification, reset, receipts, summaries |
| Identity (BVN/NIN) | Dojah sandbox | **Real** sandbox calls |
| Liveness and face match | Dojah sandbox | **Real** sandbox calls |
| Salary account | Monnify sandbox | **Real** reserved account per verified user |
| Bank list and account-name lookup | Monnify sandbox | **Real** |
| Incoming salary (pay-in) | Monnify-shaped webhook | **Simulated** by the admin pay-in |
| Payouts to beneficiaries | Monnify-shaped webhook | **Simulated** outcome |

- **Why the pay-in is simulated:** Monnify's sandbox has no API to pay into a reserved account; its web simulator exists but is blocked by Cloudflare. The admin pay-in instead builds a Monnify-shaped webhook, **signs it with the Monnify secret**, and sends it through the **same handler** as a real one: signature check, idempotency, ledger and auto split. It is marked as a test pay-in (`SIM-` reference) everywhere.
- **Why payout outcomes are simulated:** Monnify's sandbox holds every transfer for a one-time code sent to the merchant's email, even with OTP switched off. An automatic split can't type that code. So on the live site (`PAYOUTS_SIMULATED=true`), after a transfer is "sent", the server signs a Monnify-shaped result webhook and runs it through the real handler. Locking, the forward-only status, the ledger entries, refunds and notifications are all the real code.
- The real Monnify payout adapter exists and is covered by the opt-in contract test against the sandbox. That test checks the call is accepted, a repeated reference is refused, and a status lookup works.
- **Paystack** was tried first. Its test mode refused dedicated virtual accounts for a new business, so Monnify was used instead. The details are in the tool-choice write-up.

---

## Limits and simplifications

- **Nigeria only** for identity verification. The country setup is data-driven, but no international provider is wired up (the brief asks Nigerian candidates for Nigerian KYC).
- **SMS** is built up to the sending step but has no provider (none is free). Messages are logged with the number masked. In-app, email and push work.
- **Web push** needs VAPID keys in the environment. Without them the option is hidden.
- **Provider fees** (e.g. ₦35 per transfer) aren't charged to the user or recorded in the ledger; the platform absorbs them.
- **Closed accounts:** money that arrives after closure is still recorded, and the owner is notified. Reopening is a support action.
- The screens follow the Figma designs for web. They were not compared pixel by pixel, and mobile is responsive rather than a separate app.
- The full list of decisions, known limits and deferred items is in `docs/learning/` (one file per milestone, plus `build-log.md`).

---

## Repository map

```text
backend/
  cmd/server/          main: config, wiring, HTTP server + job worker
  cmd/admin/           create an admin (password prompted)
  cmd/vapidkeys/       generate web-push keys
  internal/<context>/  domain/ app/ adapters/  (identity, kyc, ledger, destinations,
                       splitting, payments, notifications, reporting)
  internal/platform/   config, database + migrations, HTTP middleware, job queue, embedded UI
  db/migrations/       goose SQL migrations
  db/queries/          SQL for sqlc (type-safe Go is generated from these)
web/                   React 19 + TypeScript, Vite, TanStack Query, React Router, Tailwind
docs/                  design specs, plans, milestone notes, tool-choice write-up
Dockerfile  render.yaml  docker-compose.yml  Makefile  .github/workflows/
```
