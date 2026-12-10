# Tool choices

This lists the languages, frameworks, sandboxes and platforms behind PaySplit, why each was picked, and what was considered instead.

Three rules guided every choice:

1. **Money correctness first.** The brief would "rather see a smaller, correct, well-built slice than a large, broken one". Tools that keep money handling explicit and testable won over tools that save typing.
2. **Free, with no card on file.** Everything runs on free tiers and sandbox accounts.
3. **Fewer moving parts.** One deployable, one database, no extra queue or cache service. Each extra service is something else to secure, pay for and keep running.

---

## Languages

### Go (backend)
- **Why:**
  - Money code should be in the language I'm strongest in.
  - Go has a fixed-size `int64` for kobo and no implicit float conversions.
  - The standard library covers HTTP, crypto (HMAC, constant-time compare) and structured logging.
  - The server and the background worker run as goroutines in **one process**, which suits a job queue and webhooks better than serverless functions.
  - It compiles to a single static binary that runs on a tiny, non-root container image.
- **Considered:** Node/TypeScript end to end (one language, but numbers are floats by default, and serverless hosting makes background jobs awkward).

### TypeScript (frontend)
- **Why:** types catch wrong API shapes at build time. The money values the server sends are already-formatted strings, so the browser never does arithmetic on amounts.

### SQL (PostgreSQL)
- **Why:** the hard guarantees live in the database, where they hold even if the code has a bug:
  - unique references, so a webhook replay or a repeated split is a no-op;
  - `CHECK` constraints;
  - row locks for concurrent "Run now" calls;
  - a deferred trigger that refuses any journal entry whose postings don't sum to zero.

---

## Backend libraries

| Library | Used for | Why this one |
|---|---|---|
| **chi** | HTTP routing and middleware | Plain `net/http` handlers, so there's no framework to learn or fight; just routing groups and middleware on top of the standard library. |
| **pgx v5** | PostgreSQL driver | The fastest and most complete Go Postgres driver, with native types, `SELECT … FOR UPDATE` in transactions, and connection pooling. |
| **sqlc** | Type-safe queries | We write **real SQL** and sqlc generates typed Go functions. With money, we want to see exactly what SQL runs. An ORM (GORM) hides it. CI fails if generated code is stale. |
| **goose** | Migrations | Plain SQL files, embedded in the binary and run at startup under an advisory lock, so two instances can't migrate at once. |
| **golang.org/x/crypto/argon2** | Password hashing | Argon2id, the current OWASP recommendation, stored in PHC format so its cost settings can be raised later. |
| **log/slog** | Logging | Standard-library structured logs; no dependency. |
| **go-pdf/fpdf** | Receipt and statement PDFs | Pure Go with no headless browser, so the container stays small. |
| **webpush-go** | Browser push | Standard Web Push with VAPID keys we generate ourselves, so there's no Firebase account or third-party push service. |

**Built in-house: authentication.**
- Registration, email verification, sessions, password reset, lockout and roles are our own code.
- Considered: Auth0, Clerk, Supabase Auth.
- **Why in-house:**
  - Auth is part of what the assessment looks at, and every decision should be explainable: why Argon2id, why server-side sessions over JWTs (instant revocation on sign-out, password change or closure), why `SameSite=Strict` cookies on one origin.
  - A hosted service would hide that.
  - It also keeps admins and customers in one database with one audit log.

**Built in-house: the job queue.**
- A Postgres table read with `FOR UPDATE SKIP LOCKED`.
- Considered: Redis plus a worker library, or a cloud queue.
- **Why:** a job is inserted **in the same transaction** as the change that caused it (the outbox pattern). If the transaction rolls back, the job never existed. If it commits, the job is guaranteed to run. A separate queue can't give that without two-phase tricks, and it would be another service to host.

---

## Frontend

| Tool | Why |
|---|---|
| **React 19** | The most widely known UI library, and the Figma designs map cleanly onto components. |
| **Vite** | Fast dev server and build. Its dev proxy forwards `/api` to Go, so development behaves like production (one origin). |
| **React Router** | Client-side routes for the customer and admin areas. |
| **TanStack Query** | Server state: caching, refetching, loading and error states, and polling (the notification bell, a pay-in run page). This removes most hand-written `useEffect` fetching. |
| **react-hook-form** | Forms with field-level errors that mirror the server's validation messages. |
| **Tailwind CSS v4** | Fast to match a design system from Figma. The build produces plain CSS files, which lets the Content-Security-Policy forbid inline styles and scripts. |
| **Vitest + Testing Library** | Tests that use the screen the way a person does (roles, labels, keyboard), with a small fake API instead of mocking internals. |
| **oxlint** | A fast linter. |

**Not chosen: Next.js.**
- Server components and serverless routes add a second runtime model, which this app doesn't need.
- Vercel's free tier limits long-running background work, but webhooks, retries and the split worker need a process that stays up.
- A static React build embedded in the Go binary is simpler.

---

## Sandboxes and providers

### Dojah: identity verification (KYC)
- **Used for:** NIN and BVN checks, then selfie **liveness and face match** against the ID photo.
- **Why:**
  - It's on the brief's suggested list.
  - It covers both Nigerian identifiers and liveness through one API.
  - It has a free sandbox with test identities.
- **What we learned in the spike:**
  - Dojah no longer sells BVN *full lookup* to new customers, so we use **BVN validate**: it matches the name and date of birth the user typed.
  - The secret key goes in the header without "Bearer". The public key next to it returns 401.

### Monnify: salary accounts, bank lookup and payouts
- **Used for:**
  - a **reserved account per verified user** (the dedicated salary collection account);
  - the bank list;
  - **account-name lookup** for beneficiaries;
  - payouts;
  - signed webhooks (HMAC-SHA512).
- **Why Monnify:**
  - Our spike created **real sandbox reserved accounts** on the first try.
  - Its webhook signing is simple to verify over the raw body.
  - Its disbursement API rejects a repeated reference (`D05`), which gives us a second guard against paying twice.
- **Considered and rejected:**
  - **Paystack** was the first choice and is on the brief's list. Its test mode returned `feature_unavailable` for dedicated virtual accounts: Paystack enables them per business, on request. Its test transfers also validate against real bank accounts. The spike code stays in `backend/cmd/spike/` as evidence.
  - **Flutterwave** looked promising on paper (an API to fund test accounts, forced failure scenarios). But Monnify's accounts were already proven working, and with days left a working provider beat a promising one.
- **Sandbox limits we worked around:**
  - The sandbox has no API for paying into a reserved account, and its web simulator is blocked by Cloudflare. So the admin pay-in builds a Monnify-shaped webhook, **signs it with the Monnify secret**, and sends it through the same handler as a real one.
  - The sandbox holds every payout for a one-time code (OTP) emailed to the merchant, so the live demo also simulates payout *outcomes* the same signed way.
  - Opt-in contract tests (`-tags sandbox`) prove the real payout calls work against the sandbox.
  - The README's "What's real and what's simulated" section lists this plainly.
- **Swappable:** the `payments` context only talks to `PayInGateway` and `PayoutGateway` interfaces. Moving to Paystack or Flutterwave means writing one adapter, with no change to the ledger or split logic.

### Brevo: email
- **Used for:** verification, password reset, receipts, split summaries, failed-transfer notices, monthly summaries.
- **Why:**
  - It has a free tier of 300 emails a day with no card.
  - Its transactional REST API is simple.
  - It delivered to real inboxes in the spike.
- Emails are queued as jobs, so a Brevo outage delays an email but never fails a sign-up or a payment.
- **Considered:** Resend. It needs a verified domain before it will email other people, and this project has no domain of its own. Brevo only needs a verified sender address.

---

## Platforms

### Render: hosting
- **Why:**
  - The free web service runs a **Docker image as a long-lived process**, which the in-process job worker needs.
  - It has automatic HTTPS and deploys on every push to `main`.
  - It's configured in `render.yaml`.
- **Trade-off:** free instances sleep after ~15 minutes of inactivity. A GitHub Actions job is scheduled to ping `/healthz` every 10 minutes, but GitHub runs it far less often, so the first request can still be a cold start (~15 s).
- **Considered:**
  - Vercel: serverless, which makes background jobs awkward.
  - Fly.io and Railway: they need a card or trial credit.

### Neon: PostgreSQL
- **Why:**
  - A free managed Postgres that doesn't expire.
  - Real PostgreSQL, so `SKIP LOCKED`, deferred triggers and partial unique indexes all work.
  - Connection pooling is included.
- **Considered:**
  - Render's own free Postgres: time-limited on the free plan.
  - Supabase: a good database, but its main appeal, built-in auth and auto-generated APIs, is what we deliberately didn't want.

### Docker
- **Why:** one `Dockerfile`, built in three stages:
  1. Node builds the web app;
  2. Go embeds it into the binary;
  3. the binary runs on a **distroless, non-root** image with no shell and a minimal attack surface.
- The same image runs locally and on Render.
- `docker-compose.yml` runs Postgres 16 for local development and the tests.

### GitHub and GitHub Actions
- **Why:** the code lives there, and Actions is free for this use.
  - **CI** on every push runs `go vet`, the sqlc drift check, all Go tests (with a real Postgres service), the web tests and the web build.
  - A **keep-alive** cron pings the server (best effort: GitHub delays scheduled runs).

---

## Summary

| Layer | Choice |
|---|---|
| Backend language | Go |
| Frontend | React 19 + TypeScript, Vite, TanStack Query, React Router, react-hook-form, Tailwind |
| Database | PostgreSQL (Neon in production, Docker locally) |
| Data access | pgx + sqlc (SQL-first), goose migrations |
| Auth | In-house: Argon2id, server-side sessions, `__Host-` cookie |
| Background jobs | Postgres queue (`SKIP LOCKED`, transactional outbox) |
| KYC | Dojah sandbox (NIN/BVN + liveness + face match) |
| Payments | Monnify sandbox (reserved accounts, name lookup, payouts) |
| Email | Brevo |
| Push | Web Push (VAPID) |
| Hosting | Render (Docker), Neon |
| CI | GitHub Actions |
