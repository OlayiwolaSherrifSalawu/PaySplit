# PaySplit

PaySplit gives each verified customer a dedicated bank account for their salary. When salary lands, it is split automatically, by priority rules the customer sets, into savings wallets and bank transfers to beneficiaries. Every movement is recorded in a double-entry ledger.

- **Live app:** <https://paysplit-5kze.onrender.com> (health check: [`/healthz`](https://paysplit-5kze.onrender.com/healthz)). It runs on a free Render instance, so the first request after a quiet spell can take ~15 s.
- **Demo video:** provided separately with the submission.
- **Docs:** [Architecture](docs/ARCHITECTURE.md) · [API](docs/API.md) · [Data model](docs/DATA-MODEL.md) · [Runbook](docs/RUNBOOK.md) · [Tool choices](docs/TOOL-CHOICES.md) · [Demo script](docs/DEMO-SCRIPT.md)

---

## Contents

1. [Try it on the live site](#try-it-on-the-live-site)
2. [Features](#features)
3. [Architecture](#architecture)
4. [Run it locally](#run-it-locally)
5. [Tests](#tests)
6. [Deployment](#deployment)
7. [What's real and what's simulated](#whats-real-and-whats-simulated)
8. [Deliberate simplifications and known limits](#deliberate-simplifications-and-known-limits)
9. [Repository map](#repository-map)

---

## Try it on the live site

**As a customer**

1. Open the site and click **Get Started**. Sign up with a real email address (the verification email is real, sent by Brevo), then click the link in it.
2. **Profile Basics:** country Nigeria and a phone number.
3. **Identity:** choose the **Nigeria Identity** card, then NIN, and enter **`70123456789`** with date of birth **`1982-01-01`**. This is Dojah's sandbox test person, so **sign up as John Musa** for the name check to pass. Any other name gives a genuine "Action required" result.
   - Dojah's sandbox also knows BVN **`22222222222`** for the same person.
   - PaySplit allows **one ID per account**. If both sandbox IDs are already used on the live site, you'll see "This ID is already linked to another PaySplit account". That is the duplicate-ID guard working; use the demo customer account provided with the submission, or run the app locally.
4. **Biometrics Liveness:** allow the camera, put your face in the oval and take one shot. Dojah's sandbox runs liveness and face match on it, and **Identity Approved** opens.
5. **Setup Checklist** (from "Continue to Setup Checklist", or **Complete Onboarding** on the dashboard): set your payday, add a wallet and a beneficiary, and create a rule. These are the same forms as on the Destinations and Split Rules pages. Your **salary account** number now shows on the dashboard and in the profile popover.
6. **Salary arrives:** an admin sends a pay-in (see below). The split runs on its own within seconds. Then look at the dashboard, Split Rules (allocation and split history), Transactions, a receipt and a statement.
7. **To see a failed transfer and its refund:** make a fixed rule whose amount ends in **13 kobo** (e.g. ₦1,000.13). Its transfer fails, and the money returns to the salary account as a separate refund entry.

**As an admin:** sign in at [`/admin/login`](https://paysplit-5kze.onrender.com/admin/login). The reviewer admin credentials are provided with the submission, not in this repo. Admin accounts can't be created through the web app; they are made with a CLI that prompts for the password (`make admin`, see [Run it locally](#run-it-locally)). In **Manage Users**, open a verified customer and click **Pay salary**.

---

## Features

Mapped to the PRD's functional requirements (FR-01 to FR-33).

| FR | What's built |
|---|---|
| 01–03 | Landing page; sign up, email verification, sign in (with an optional "Remember me for 7 days"), sign out, password reset. Onboarding resumes where the customer left off. |
| 04–06 | KYC in four steps: Profile Basics, Identity (Nigeria BVN or NIN, checked by Dojah), Biometrics Liveness (selfie liveness and face match), Verification Result. Until approved, a customer can set up wallets, beneficiaries and draft rules but can't move money; the **backend** enforces this on every money route. A rejected customer can ask for a review, and an admin can ask anyone to verify again. |
| 07–08 | A dedicated salary account (Monnify reserved account) after approval, shareable from the dashboard and profile popover. Expected payday (day of month). |
| 09–13 | Wallets with category and optional savings target; moving money from a wallet back to the salary account. Beneficiaries, with the account name confirmed by a bank lookup before saving. Detail pages for each. |
| 14–20 | Split rules: fixed amount or percentage, priority 1–10, draft / active / paused, one rule per destination, a full-sentence review before activation. Splits run automatically when salary arrives or on demand with **Run now**; either way each salary payment is split once. If money runs short, a rule is **skipped, never partly paid**, with the reason shown. Split history with a per-rule breakdown. |
| 21–23 | Dashboard (balance, month figures, cash-flow chart, salary partition ring, recent activity, and a zero state with a Complete Onboarding banner for new customers). Transactions with search, filters and paging; transaction detail; PDF receipts; CSV and PDF statements for any period. |
| 24 | Notifications in the app (bell), by email and by browser push. Customers choose which they get; failed-transfer and verification notices can't be turned off. Monthly split summary email. |
| 25 | Profile & Settings: personal details, payday, notification choices, password change, account closure. |
| 26–28 | Server-side access control on every route; the double-entry ledger; idempotent webhooks, splits and transfers (see [Architecture](#architecture)). |
| 29–33 | Separate admin sign-in. Overview stats; Manage Users with search, filters and per-customer eligibility; customer detail with Transactions, Split, Wallets, Beneficiary and Profile & Verification tabs (personal data masked, views audit-logged). **Pay salary** to an eligible customer, then a page that follows the pay-in through to the split it triggered. Admin profile, password and settings. |

The web screens follow the Figma design, including the landing page, sign-in and sign-up modals, KYC steps, liveness oval, Identity Approved modal, setup checklist wizard, profile popover and admin screens. Where the design shows something PaySplit doesn't have, the control is left out or reworded rather than faked (see [limits](#deliberate-simplifications-and-known-limits)).

---

## Architecture

```mermaid
flowchart LR
  B[Browser<br/>React SPA] -- same-origin JSON + cookie --> S[Go server<br/>chi router]
  S --> DB[(PostgreSQL<br/>Neon)]
  S -- jobs table<br/>SKIP LOCKED --> W[Worker<br/>same process]
  W --> M[Monnify sandbox<br/>accounts · names · payouts]
  W --> D[Dojah sandbox<br/>BVN/NIN · liveness]
  W --> E[Brevo email<br/>+ web push]
  M -- signed webhooks --> S
```

- **One deployable.** The React 19 + TypeScript app (Vite) is built and embedded in the Go binary, so one container serves the UI and the API from the same origin: no CORS, strict `SameSite` cookies, one URL.
- **Code organised by business area:** `identity`, `kyc`, `ledger`, `destinations`, `splitting`, `payments`, `notifications`, `reporting`. Each has `domain/` (pure rules), `app/` (use cases and ports) and `adapters/` (Postgres, HTTP, providers). Contexts don't import each other; `cmd/server/main.go` wires them, and `internal/architecture_test.go` fails the build if a dependency points the wrong way.
- **Money is integer kobo** (`int64` / `BIGINT`), percentages are basis points, and percentage shares round down, so allocations can never exceed the salary. The browser never does money arithmetic.
- **Double-entry ledger.** Every movement is a journal entry whose postings sum to zero, checked in Go and again by a deferred database trigger. Balances are summed from postings, never stored; history is never edited, and a failed transfer gets a new reversing entry.
- **Never twice.** Replayed webhooks, a double auto split, a double-clicked "Run now" and a retried transfer each pay once (unique keys, row locks, fixed transfer references, forward-only statuses). A reconciliation job asks Monnify for the status of anything a webhook didn't settle.
- **Background work** uses a Postgres job queue (`FOR UPDATE SKIP LOCKED`, retries with backoff). Jobs are inserted in the same transaction as the change that caused them, so a provider or email outage never loses or duplicates work.
- **Security.** Argon2id passwords with lockout; hashed session tokens in `__Host-` cookies; Go's cross-origin protection plus `SameSite=Strict` against CSRF; a strict CSP; HMAC-SHA512 webhook signatures checked before parsing; another customer's IDs return 404. BVN/NIN are never stored (only a keyed fingerprint and the last 4 digits) and the selfie isn't kept.

More detail: [ARCHITECTURE.md](docs/ARCHITECTURE.md), [API.md](docs/API.md), [DATA-MODEL.md](docs/DATA-MODEL.md), [RUNBOOK.md](docs/RUNBOOK.md). Why each tool was picked, and what was rejected: [TOOL-CHOICES.md](docs/TOOL-CHOICES.md).

---

## Run it locally

**Needs:** Go 1.27+, Node 22+, Docker (for Postgres).

```bash
make dev-db        # Postgres 16 in Docker (docker-compose.yml), with the dev and test databases
make run           # builds the web app, then serves everything on http://localhost:8080
```

No provider keys are needed locally. With them left empty in development:

- KYC uses a fake that approves the demo identity (John Musa, NIN `70123456789`, DOB `1982-01-01`);
- the bank is a fake, and webhooks are signed with a development-only secret;
- emails are printed to the server log (verification links included).

**Hot reload for the frontend:** keep the Go server running on :8080, then `cd web && npm install && npm run dev` and open <http://localhost:5173>. Vite forwards `/api` to Go, so the browser still sees one origin.

**Create an admin** (the password is prompted, never passed as a flag):

```bash
make admin-local ARGS="create -email admin@example.com -first Ada -last Obi"   # local Docker Postgres
make admin       ARGS="create -email ops@example.com -first Ada -last Obi"     # DATABASE_URL from ./.env (e.g. Neon)
```

Other targets: `make test`, `make web` (build the frontend into the Go embed directory), `make docker` (production image), `make sqlc` (regenerate Go from `db/queries`).

**Using real sandboxes locally:** copy `.env.example` to `.env`, fill in the values it describes (Monnify, Dojah and Brevo sandbox accounts are free), and export them before `make run`. Variable names:

| Group | Variables |
|---|---|
| App | `PORT`, `APP_ENV`, `DATABASE_URL`, `APP_BASE_URL`, `TRUSTED_PROXY_HOPS` |
| KYC (Dojah) | `DOJAH_APP_ID`, `DOJAH_SECRET_KEY`, `DOJAH_BASE_URL`, `ID_HASH_KEY` |
| Email (Brevo) | `BREVO_API_KEY`, `MAIL_FROM` |
| Bank (Monnify) | `MONNIFY_API_KEY`, `MONNIFY_SECRET_KEY`, `MONNIFY_CONTRACT_CODE`, `MONNIFY_WALLET_ACCOUNT`, `MONNIFY_BASE_URL`, `PAYOUTS_SIMULATED` |
| Optional | `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` (web push; generate with `go run ./cmd/vapidkeys`), `SMS_ENABLED` |
| Spike only | `PAYSTACK_SECRET_KEY` (the early Paystack spike; not used by the app) |

Production refuses to start without its required keys.

---

## Tests

```bash
make test          # Go (unit + database integration tests), then the web tests
```

Or separately:

```bash
cd backend && TEST_DATABASE_URL='postgres://paysplit:paysplit@localhost:5432/paysplit_test?sslmode=disable' go test -count=1 ./...
cd web && npm test     # vitest run
```

- **Go: 397 test functions across 39 packages** (more with subtests), all passing.
  - The split algorithm is a pure function with its own unit tests.
  - Database tests run against real Postgres, not mocks: postings always balance, a replayed webhook creates one payment and one split, concurrent "Run now" calls allocate once, a timeout then retry pays once, a failed transfer restores the salary balance, another customer's IDs return 404, statements reconcile (opening + in − out = closing).
- **Web: 148 tests in 13 files** (Vitest and Testing Library), all passing. They cover every screen, loading, empty and error states, modals and focus, and keyboard behaviour.
- **CI** (GitHub Actions) runs `go vet`, checks the generated sqlc code is current, runs the Go and web tests, and builds the web app on every push.
- **Opt-in contract tests** (`go test -tags sandbox`) call the real Dojah and Monnify sandboxes. They're kept out of CI so it doesn't depend on a third-party sandbox.

---

## Deployment

- **Render** (free web service) builds the `Dockerfile`: Node builds the web app, Go compiles it into the binary, and the binary runs on a distroless, non-root image.
- **Neon** provides PostgreSQL (free tier). Migrations (goose) run at startup under a Postgres advisory lock.
- Configuration is in `render.yaml`; secrets are set in the Render dashboard.
- A GitHub Actions job is scheduled to ping `/healthz` every 10 minutes, but GitHub delays and drops scheduled runs, so the free instance can still be asleep: allow ~15 s for the first request.
- Operating the live service (deploys, rollback, secrets, checks): [RUNBOOK.md](docs/RUNBOOK.md).

---

## What's real and what's simulated

| Area | Provider | Status |
|---|---|---|
| Email | Brevo | **Real**: verification, reset, receipts, summaries |
| Identity (BVN/NIN) | Dojah sandbox | **Real** sandbox calls |
| Liveness and face match | Dojah sandbox | **Real** sandbox calls |
| Salary account | Monnify sandbox | **Real** reserved account per verified customer |
| Bank list and account-name lookup | Monnify sandbox | **Real** |
| Incoming salary (pay-in) | Monnify-shaped webhook | **Simulated** by the admin pay-in |
| Payouts to beneficiaries | Monnify-shaped webhook | **Simulated** outcome |

- **Why the pay-in is simulated:** Monnify's sandbox has no API to pay into a reserved account, and its web simulator is blocked by Cloudflare. The admin pay-in builds a Monnify-shaped webhook, **signs it with the Monnify secret**, and sends it through the **same handler** as a real one: signature check, idempotency, ledger and auto split. It is labelled as a test pay-in (`SIM-` reference) everywhere.
- **Why payout outcomes are simulated:** Monnify's sandbox holds every transfer for a one-time code emailed to the merchant, even with OTP switched off, and an automatic split can't type that code. So on the live site (`PAYOUTS_SIMULATED=true`), after a transfer is "sent", the server signs a Monnify-shaped result webhook and runs it through the real handler. Locking, forward-only status, ledger entries, refunds and notifications are all the real code.
- The real Monnify payout adapter exists and is covered by the opt-in contract test (call accepted, repeated reference refused, status lookup works).
- **Paystack** was tried first; its test mode refused dedicated virtual accounts for a new business, so Monnify was used instead. Details in [TOOL-CHOICES.md](docs/TOOL-CHOICES.md).

---

## Deliberate simplifications and known limits

- **Nigeria only for KYC.** The design's "International ID (Passport / Driver's License)" card is shown, but it can't be chosen and a line under it says why. The brief asks Nigerian candidates for Nigerian KYC.
- **No account tiers.** The design's "Tier 1" / "upgrade to Tier 2" become a plain status (Verified, Under review, Not verified).
- **Salary amount isn't asked for up front.** PaySplit stores only the expected payday (FR-08); the amount comes from each salary that arrives. So the design's Employer and Monthly Salary Amount fields are left out, the admin table shows "Last Salary" (received) rather than an expected salary, and the Split Rules allocation panel uses the last real split, not a forecast.
- **No profile photos** (initials instead), and **one admin role** ("Admin", not "Super Admin").
- **Admins only read customer data.** They can't edit customer wallets, beneficiaries or rules, and see account numbers masked.
- **SMS** is built up to the sending step but has no provider (none is free). Messages are only logged, with the number masked. In-app, email and push work. **Web push** needs VAPID keys; without them the option is hidden.
- **"Remember me" lasts 7 days**, not the design's 30, because customer sessions end after 7 days (24 h idle).
- **Provider fees** (e.g. ₦35 per transfer) aren't charged to the customer or recorded in the ledger; the platform absorbs them.
- **Closed accounts:** money that arrives after closure is credited to nobody. The provider is answered, and the log flags it so a person can refund it. Reopening is a support action.
- **Design fidelity:** screens were rebuilt from the Figma frames and checked by screenshot, not pixel-diffed. Buttons use the Figma blue, where white text is about 2.6:1 contrast, below WCAG AA; the `cta` colour token in `web/src/index.css` switches it back to the darker accessible blue. Mobile is responsive web, not a separate app.
- The full list of decisions and deferred items is in [`docs/learning/`](docs/learning/) (one file per milestone, plus `build-log.md`).

---

## Repository map

```text
backend/
  cmd/server/          main: config, wiring, HTTP server + job worker
  cmd/admin/           create an admin (password prompted)
  cmd/vapidkeys/       generate web-push keys
  cmd/spike/           throwaway provider spikes from the tool-choice phase
  internal/<context>/  domain/ app/ adapters/  (identity, kyc, ledger, destinations,
                       splitting, payments, notifications, reporting)
  internal/platform/   config, database + migrations, HTTP server, job queue, embedded UI
  db/migrations/       goose SQL migrations
  db/queries/          SQL for sqlc (type-safe Go is generated from these)
web/                   React 19 + TypeScript, Vite, TanStack Query, React Router, React Hook Form, Tailwind
docs/                  architecture, API, data model, runbook, tool choices, demo script,
                       design specs and plans (superpowers/), milestone notes (learning/)
Dockerfile  render.yaml  docker-compose.yml  Makefile  .github/workflows/
```
