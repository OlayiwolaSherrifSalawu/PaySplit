# PaySplit — Design & Milestone Plan

## Context

The repo contains only two PDFs: the **PaySplit PRD v1.2** (33 functional requirements, FR-01 to FR-33) and the **Talent Nation Full Stack assessment brief**. The task is to build PaySplit end to end (web app, backend, real sandbox integrations), deploy it to a free host, and deliver a README, a live URL, a 3–5 minute demo video and a tool-choice write-up.

The user has **3–5 days left** and will be **interviewed on the build**. Goal: build it so the user can defend every decision, including why each tool was chosen, how each part works and what happens when things fail. Work proceeds in **milestones**. Each milestone ends with a **quiz**, and we only continue once the user scores **80% or more**.

The brief says: *"We would rather see a smaller, correct, well-built slice than a large, broken one."* So correctness of money handling comes before covering every feature.

**User profile:** strong in Go and SQL, learning TypeScript, rusty in React. The stack below follows from that.

## Decisions made in conversation

| Decision | Choice | Why |
|---|---|---|
| Stack | **Go backend + PostgreSQL + React/TypeScript**, shipped as **one deployment** | Money-critical code is in the user's strongest language. React is only used for screens. |
| Hosting | One Docker image on **Render** (free), **Neon** PostgreSQL (free, doesn't expire), React build embedded in the Go program with `embed` | One URL. App and API share an address, so no cross-site setup (CORS) and `SameSite=Strict` cookies. A GitHub Action pings the server every 10 minutes to stop Render sleeping. |
| Auth | **Built in-house**: Argon2id hashes, sessions stored in PostgreSQL, `HttpOnly` cookie | Fully defensible. Real emails go through Brevo. The write-up explains why we didn't use an auth service. |

Rejected: Next.js full-stack (too much new at once, and background jobs are awkward on serverless) and Supabase (hides the logic the interview will probe).

## Approaches considered

- **A. Go + Postgres + React, one deploy (chosen).** Strongest money-handling story, natural background workers, int64 kobo. Cost: Render's cold start (handled by the keep-alive ping) and writing TS types for the frontend by hand.
- **B. Next.js on Vercel.** One language, smooth hosting. Cost: learning TS, React, Next.js and an ORM at the same time, and Vercel's free plan limits background jobs.
- **C. Supabase + React.** Fastest. Rejected because it hides the auth and ledger logic the interview will ask about.

## Architecture: lightweight domain-driven design

The code is organised by **bounded context** (a business area), not by technical layer. Each context owns its own words, rules and database tables.

| Context | Owns | Key invariants |
|---|---|---|
| `identity` | users, sessions, email verification, admins, audit log | unique email; tokens expire; admins are separate from customers |
| `kyc` | verification attempts, KYC status, eligibility | Approved only when every required check has passed; eligibility is decided only here |
| `ledger` | accounts, journal entries, postings, balances | each entry's postings sum to 0; amounts are int64 kobo; history is never overwritten |
| `destinations` | wallets (with target), beneficiaries | one split rule per destination; removing a destination keeps its history |
| `splitting` | split rules, executions, the split algorithm | priority order; skip a rule rather than partially fill it; never allocate the same money twice |
| `payments` | salary accounts (DVA), pay-ins, transfers, provider webhooks | idempotent references; finished statuses never move backwards |
| `notifications` | email outbox, in-app notifications | never notify twice for the same event |

```
paysplit/
  backend/
    cmd/server/main.go           # composition root: builds adapters, injects them into app services
    internal/
      architecture_test.go       # enforces the dependency rule below
      platform/                  # shared technical plumbing, no business rules
        config/  database/  httpserver/ (router, middleware)  webui/ (embedded React)  jobs/ (Postgres queue)
      <context>/                 # identity, kyc, ledger, destinations, splitting, payments, notifications
        domain/                  # entities, value objects, invariants. Pure Go only.
        app/                     # use cases; declares the ports (interfaces) it needs, e.g. EntryRepository, TransferGateway
        adapters/
          postgres/              # implements repository ports (sqlc)
          http/                  # JSON handlers that call app/
          paystack/ dojah/ brevo/   # provider adapters (anti-corruption layer), where relevant
    db/migrations/ (goose)   db/queries/<context>/ (sqlc)   sqlc.yaml
  web/                           # Vite + React + TS, React Router, TanStack Query, react-hook-form + zod, Tailwind
  Dockerfile                     # node build → go build (embeds web build) → distroless
  render.yaml  .github/workflows/{ci.yml,keepalive.yml}
  docs/learning/build-log.md  docs/learning/M<n>-notes.md
```

**Dependency rule:** `adapters → app → domain`, pointing inward only.
- `domain/` imports no database, HTTP, framework, provider, `platform`, `app` or `adapters` code.
- `app/` never imports `adapters/`.
- `internal/architecture_test.go` enforces this in CI.

**How far we take DDD:** we go as far as it pays and no further.
- `ledger`, `splitting` and `payments` get the full domain/app/adapters treatment, because the money invariants live there.
- Simpler contexts (`notifications`, admin read views) may stay thin.
- No separate read and write models, and no event sourcing.
- Contexts talk to each other through `app/` interfaces called in-process, or through the jobs queue. They never reach into another context's tables.

**Go libraries:** chi, pgx/v5, sqlc, goose, `golang.org/x/crypto/argon2`, `log/slog`. Keep it minimal.

### Money model (the core of the interview)
- **Amounts** are stored as `BIGINT` kobo, never floats. **Percentages** are stored as basis points (1 bp = 0.01%). `requested = salary_kobo * bps / 10000`, rounded down, so allocations can never exceed the salary.
- **Provider note (M0 spikes):** Paystack virtual accounts are unavailable for this business, and Monnify's sandbox pay-in simulator is blocked. The payment provider is decided in M3, with Flutterwave payout subaccounts as the leading candidate. Below, "Paystack" means "the payment provider": it sits behind the `payments` ports, so the model is unchanged. See `docs/learning/M0-spike-findings.md`.
- **Operating model:** all real money sits in PaySplit's pooled Paystack balance. Each user has a Paystack dedicated virtual account (DVA) for receiving salary. Wallets are **internal ledger accounts**, not bank accounts. Payments to beneficiaries are real Paystack Transfers made from the pooled balance.
- **Double-entry ledger:** tables `ledger_accounts` (user_salary, user_wallet, transfers_in_flight, external_payouts, provider_clearing), `journal_entries` (one per movement, with a unique `reference`, `type` and `status`) and `postings` (signed amounts, which must sum to 0 per journal entry, enforced in code and checked by a test query). Balances are **derived** from the postings.
- **Beneficiary transfer lifecycle:** salary → `transfers_in_flight` when the transfer starts. On success, in-flight → `external_payouts`. On failure or reversal, a **reversing entry** moves the money from in-flight back to salary. History is never overwritten.

### Idempotency and duplicate prevention
- `webhook_events UNIQUE(provider, event_id)`. The webhook signature is checked first (HMAC-SHA512 with the Paystack secret).
- `salary_payments UNIQUE(provider_reference)`.
- `split_executions UNIQUE(salary_payment_id) WHERE trigger='auto'`. Run Now locks the user's salary ledger account (`SELECT … FOR UPDATE`) and only uses *unallocated, uncommitted* funds.
- Each transfer gets a deterministic `reference = execution_id + rule_id`, which is also sent to Paystack. Paystack rejects a duplicate reference, which gives a second layer of protection.
- A pending or uncertain transfer is **checked with Paystack** (status check by reference) before any retry, by a reconciliation job.
- Status changes only move forward. A late or out-of-order webhook can't take a finished transaction back to an earlier status.

### Split algorithm (FR-15, FR-19)
Take the active rules ordered by `(priority ASC, created_at ASC)`, with `base = original salary` and `available = unallocated`. For each rule: compute `requested` (a fixed amount, or `base*bps/10000` rounded down). If `requested <= available`, post the allocation and decrease `available`. Otherwise record **Skipped — Insufficient Funds** with the requested and available amounts. The overall status is Successful, Partially Completed, Failed or Pending. Whatever is left stays in the salary account. Written as a **pure function** so it can be fully unit tested.

### Eligibility (FR-06)
A single eligibility check in the `kyc` context (`kyc/app`, `CheckEligibility(user, action)`) is called by backend middleware on every restricted route: activating a rule, Run Now, transfers and moving money out of a wallet. Before KYC approval, configuration-only actions are allowed. The frontend just shows the reason the backend returns.

## Scope for 3–5 days

**Build (Must-haves graded by the brief):**
- FR-01/02/03: register, email verification, login, resume onboarding.
- FR-04/05: Nigeria BVN-or-NIN check plus liveness through Dojah, with the 7 KYC statuses.
- FR-06: eligibility enforced on the backend.
- FR-07/08: Paystack DVA, expected salary date.
- FR-09/10/12/13: wallets (with target) and beneficiaries (with Paystack account-name lookup).
- FR-14–20: split rules, priorities, draft/active/paused, auto split plus Run Now, skip handling, split history.
- FR-21–23: dashboard, transactions with filter and search, transaction detail, PDF receipt, CSV statement.
- FR-24: email and in-app notifications for verification, salary received, split summary and failed transfer.
- FR-26/27/28: access control, ledger, idempotency.
- Admin FR-29/30/32: admin login, user list and stats, eligible-only salary pay-in, run inspection.

**Simplify or stretch (cut first if time runs short, and say so in the README):**
- International KYC: a config-driven structure, but only Nigeria wired up.
- PDF statements: CSV first.
- FR-11 wallet → salary move: simple, since it's ledger-internal, so likely kept.
- Admin password reset and settings (FR-33): basic version.
- SMS and push notifications: out.
- Mobile-perfect Figma match: aim for parity, desktop first.

## Milestones (each ends with a quiz gate of 80% or more)

| # | Milestone | Time | Key learning topics |
|---|---|---|---|
| **M0** | Foundations and test runs: repo, Go server serving the embedded React app, Neon, migrations, Dockerfile, **deployed to Render on day 1**, keep-alive. **Test runs:** Paystack test-mode DVA plus a simulated pay-in (fall back to Monnify if impossible), Dojah sandbox BVN/NIN and liveness, a Brevo test email | ½ day | The request lifecycle; why each tool; how deployment works |
| **M1** | Auth: register, verify email (hashed tokens, expiry, resend rate limit), login and logout, sessions, CSRF, roles, audit log | ½ day | Password hashing, sessions vs JWT, CSRF, cookie flags, rate limiting |
| **M2** | Onboarding and KYC: profile, Dojah BVN/NIN plus liveness, KYC state machine, eligibility middleware, Paystack DVA provisioning on approval, salary date (with end-of-month clamping) | ½–¾ day | State machines, authority of provider results, masking personal data |
| **M3** | Ledger and money in: double-entry schema, webhook (signature, idempotency), salary confirmation, derived balances, wallet and beneficiary CRUD with account lookup | ¾ day | Double-entry accounting, idempotency, why floats are banned for money |
| **M4** | Split engine and money out: rules (one per destination enforced by a UNIQUE constraint), the pure split function, auto trigger through the job queue, Run Now with preview, Paystack transfers, in-flight account, transfer webhooks, reconciliation and retry, wallet → salary | 1 day | Concurrency and locking, the job queue, retry safety, reconciliation |
| **M5** | Visibility and admin: dashboard, transactions, receipts and CSV statements, split history, notifications, admin pages and pay-in. Screens matched to Figma (pulled in through the Figma connector) | ¾ day | How data reaches the UI, empty, loading and error states, accessibility basics |
| **M6** | Final checks and deliverables: tests on ledger rules and the split function, README, tool-choice write-up, demo script. **Final quiz = mock interview** | ½ day | Explaining the whole system end to end |

**Learning protocol for each milestone:**
1. A short concept primer before coding.
2. We build in small steps, and I explain each one. For the **three core pieces** (ledger posting, split function, webhook idempotency) the user predicts or writes the logic first against tests I've already written, then I review it.
3. A `docs/learning/M<n>-notes.md` file: what we built, why, and likely interview questions.
4. **A 10-question quiz:** 4 *why* (design choices), 3 *how* (trace a flow), 3 *what if* (failure cases). 80% or more → next milestone. Below 80% → I re-teach the topics missed, then give 5 new questions on those topics.

## Verification

- **Unit tests:** the split function (priority order, ties, percentage base, skips, rounding never exceeding funds), the ledger (every journal entry sums to 0), the KYC state machine, eligibility.
- **Integration tests** against local PostgreSQL (docker compose):
  - The same webhook replayed twice creates one salary payment and one split.
  - Two Run Now calls at the same time allocate the money once.
  - A transfer that fails creates a reversing entry, and the salary balance is restored.
  - Request a restricted action with direct `curl` as an unverified user → 403.
- **End-to-end on the deployed URL:** sign up → verify email → Dojah sandbox KYC → DVA shown → admin pay-in in sandbox → webhook → automatic split → wallet balances and beneficiary transfers in Paystack's test dashboard → dashboard, history, receipt and CSV all agree. Also run this SQL check: `SELECT journal_entry_id FROM postings GROUP BY 1 HAVING SUM(amount) <> 0` returns no rows.

## Execution steps after approval

1. Save this design to `docs/superpowers/specs/2026-12-07-paysplit-design.md` and commit it.
2. Use the writing-plans skill to produce the detailed task plan for **M0**, then start M0. Each later milestone gets its own detailed plan once the previous quiz is passed.
3. Before M0 the user needs free accounts on **Paystack** (test mode), **Dojah** (sandbox), **Neon**, **Render**, **Brevo** and **GitHub**, plus **Figma** access to the design file.
