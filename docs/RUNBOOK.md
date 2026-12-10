# PaySplit runbook

How to run, test, deploy and operate PaySplit. For how it works inside, see [ARCHITECTURE.md](ARCHITECTURE.md). Tables are described in [DATA-MODEL.md](DATA-MODEL.md).

---

## Local setup

**Needs:** Go 1.27+, Node 22+, Docker.

```bash
make dev-db    # Postgres 16 in Docker (docker-compose.yml), creates the paysplit and paysplit_test databases
make run       # builds the web app into the Go embed folder, then runs the server on http://localhost:8080
```

With no provider keys in development:

- KYC uses a fake that approves the demo identity: John Musa, NIN `70123456789`, date of birth `1982-01-01`.
- The bank is a fake (`fakebank`): fake reserved accounts, bank list and name lookup. Payouts are simulated.
- Webhooks are signed with a development-only secret.
- Emails are printed to the server log, verification and reset links included.

**Frontend with hot reload:** keep `make run` (or the Go server) running on :8080, then:

```bash
cd web && npm install && npm run dev    # http://localhost:5173, Vite forwards /api to :8080
```

In development `APP_BASE_URL` defaults to `http://localhost:5173`, so email links open the Vite server.

**Real sandboxes locally:** copy [.env.example](../.env.example) to `.env`, fill in the keys, and export them before `make run`. Never commit `.env`.

### Make targets

From the [Makefile](../Makefile), run at the repo root:

| Target | Does |
|---|---|
| `make dev-db` | Start local Postgres and create the test database |
| `make run` | Build the web app, run the server against local Postgres (`APP_ENV=development`) |
| `make web` | Build the web app into `backend/internal/platform/webui/dist` |
| `make test` | Go tests (unit and DB integration, against `paysplit_test`), then web tests |
| `make sqlc` | Regenerate Go from `backend/db/queries` (sqlc v1.31.1, pinned) |
| `make docker` | Build the production image |
| `make admin ARGS="…"` | Create an admin against `DATABASE_URL` from `./.env` |
| `make admin-local ARGS="…"` | Create an admin against local Docker Postgres |
| `make spike-*` | Throwaway provider spikes from milestone 0. Not part of the app. |

---

## Environment variables

Names and meaning only. Real values live in the Render dashboard and in your own `.env`. [.env.example](../.env.example) lists them with hints. Config is loaded and checked in [config.go](../backend/internal/platform/config/config.go). Errors name missing variables but never print values.

| Variable | Required in production | Meaning |
|---|---|---|
| `APP_ENV` | yes (both envs) | `development` or `production`. No default, so a missing value can't silently mean development. |
| `PORT` | no | Listen port, default 8080. Render sets it. |
| `DATABASE_URL` | yes (both envs) | Postgres connection string (Neon in production). Secret. |
| `APP_BASE_URL` | yes | Public URL used in email links and push. No trailing slash. |
| `TRUSTED_PROXY_HOPS` | no | How many proxies append to `X-Forwarded-For` (0 to 10). 0 = use the TCP peer. Render uses 3. Affects rate limits and audit IPs. |
| `BREVO_API_KEY` | yes | Brevo transactional email key. Secret. Empty in development = log mailer. |
| `MAIL_FROM` | yes | Verified Brevo sender address. |
| `DOJAH_APP_ID`, `DOJAH_SECRET_KEY` | yes | Dojah credentials. Secret key is secret. Empty in development = fake KYC. |
| `DOJAH_BASE_URL` | no | Default `https://sandbox.dojah.io`. Must be https in production. A sandbox URL logs a loud warning in production. |
| `ID_HASH_KEY` | yes | Secret for ID fingerprints and for sealing the ID in the provisioning job. At least 32 characters. **Set once.** Changing it breaks the one-ID-one-account check and opens no pending sealed jobs. |
| `MONNIFY_API_KEY`, `MONNIFY_SECRET_KEY`, `MONNIFY_CONTRACT_CODE` | yes | Monnify credentials. The secret key also verifies and signs webhooks. Empty in development = fake bank. |
| `MONNIFY_BASE_URL` | no | Default `https://sandbox.monnify.com`. Must be https in production. |
| `MONNIFY_WALLET_ACCOUNT` | yes, unless `PAYOUTS_SIMULATED=true` | Wallet account payouts are sent from. |
| `PAYOUTS_SIMULATED` | no | `true` = payout outcomes are signed webhooks the server sends itself. The live site uses `true` because the Monnify sandbox needs an OTP per transfer. |
| `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY` | no | Web push keys. Both or neither. Generate with `cd backend && go run ./cmd/vapidkeys`. Private key is secret. |
| `SMS_ENABLED` | no | `true` offers an SMS channel. There is no provider: messages are only logged, masked. |
| `PAYSTACK_SECRET_KEY` | no | Only used by the Paystack spike. The app ignores it. |
| `TEST_DATABASE_URL` | tests only | Database for integration tests. Set by `make test` and CI. |

---

## Tests

```bash
make test
```

- Go: unit tests, plus integration tests against a real Postgres (`TEST_DATABASE_URL`, the `paysplit_test` database). The architecture test checks the layering rule.
- Web: Vitest and Testing Library (`cd web && npm test`).
- CI ([.github/workflows/ci.yml](../.github/workflows/ci.yml)) runs on every push and PR: `go vet`, `sqlc diff` (fails if generated code is stale), Go tests with a Postgres service, web tests, web build.
- Opt-in contract tests call the real sandboxes and are not in CI. They read credentials from the environment:

  ```bash
  cd backend
  go test -tags sandbox ./internal/payments/adapters/monnify/
  go test -tags sandbox ./internal/kyc/adapters/dojah/
  ```

After editing anything in `backend/db/queries` or a migration, run `make sqlc` and commit the generated code.

---

## Create an admin

There is no web route that creates an admin. Use the CLI ([cmd/admin](../backend/cmd/admin/main.go)). It runs migrations, then prompts twice for the password with echo off. The password is never a flag.

```bash
# local Docker Postgres
make admin-local ARGS="create -email admin@example.com -first Ada -last Obi"

# the database in ./.env (e.g. Neon production)
make admin ARGS="create -email ops@example.com -first Ada -last Obi"
```

The admin is created verified and audited as `admin.created` (`via: cli`). They sign in at `/admin/login`. The password must meet the normal password rules.

---

## Deploy (Render + Neon)

- **Service:** one Render free web service, `runtime: docker`, defined in [render.yaml](../render.yaml). Render builds the [Dockerfile](../Dockerfile):
  1. Node 22 builds the web app.
  2. Go 1.27 builds a static binary with the web app embedded.
  3. The binary runs on `gcr.io/distroless/static-debian12:nonroot`.
- **Database:** Neon Postgres. Its connection string goes in `DATABASE_URL`.
- **Deploying** is a push to `main`. Render rebuilds and restarts.
- **Migrations** run at startup, under a goose advisory lock, before the server listens. If a migration fails, the process logs `fatal` and exits 1 without serving traffic. Render's health check on `/healthz` then fails for the new instance.
- **Secrets** marked `sync: false` in `render.yaml` are set by hand in the Render dashboard. `ID_HASH_KEY` uses `generateValue: true`: Render creates it once. Never change it afterwards.
- **Startup log lines to check:** `database ready`, `kyc provider`, `payments provider`, `payouts` (`simulated: true` on the live site), `mailer ready`, `web push`, `sms`, `listening`.
- **Config errors** stop the process at startup with `config: missing required environment variables: …`.

### Health checks

- `GET /healthz` returns 200 `{"status":"ok","db":"ok"}`, or 503 `{"status":"degraded","db":"error"}` when the database ping fails within 2 s. Render uses it (`healthCheckPath`).
- Live: <https://paysplit-5kze.onrender.com/healthz>.

### Keep-alive

Render's free plan sleeps after about 15 minutes idle and takes about a minute to wake. [keepalive.yml](../.github/workflows/keepalive.yml) is scheduled to ping `/healthz` every 10 minutes, but GitHub delays and drops scheduled runs (often to once or twice a day), so don't rely on it: open the site yourself before a demo. It needs the repository **variable** `APP_URL` set to the Render URL. While the instance sleeps, the job worker sleeps too, so queued jobs (and the monthly summary) run when it wakes.

---

## Operating

All money state is in the ledger and the tables in [DATA-MODEL.md](DATA-MODEL.md). **Never UPDATE or DELETE ledger rows**: triggers refuse it, and a correction must be a new entry. The `jobs` table is safe to edit.

### Useful read-only queries

```sql
-- Dead jobs (gave up after max_attempts)
SELECT id, kind, attempts, last_error, created_at FROM jobs WHERE status = 'dead' ORDER BY id DESC;

-- Pending jobs that are overdue
SELECT id, kind, attempts, run_at, last_error FROM jobs WHERE status = 'pending' AND run_at < now() - interval '5 minutes';

-- Transfers still pending
SELECT id, reference, amount_kobo, attempts, last_attempt_at, last_error, created_at
FROM transfers WHERE status = 'pending' ORDER BY created_at;

-- Ledger sanity: should return no rows
SELECT entry_id, SUM(amount) FROM postings GROUP BY entry_id HAVING SUM(amount) <> 0;

-- In-flight balance should equal the sum of pending transfers
SELECT
  (SELECT COALESCE(SUM(p.amount),0) FROM postings p JOIN ledger_accounts a ON a.id = p.account_id
    WHERE a.kind = 'transfers_in_flight') AS in_flight,
  (SELECT COALESCE(SUM(amount_kobo),0) FROM transfers WHERE status = 'pending') AS pending;
```

### Retrying a dead job

Every job handler is safe to run twice. To retry one:

```sql
UPDATE jobs SET status = 'pending', attempts = 0, run_at = now() WHERE id = <job id>;
```

Retry backoff is 2 s, 4 s, 8 s … (capped at 1 h), and a job dies after 8 attempts, which is only about 4 minutes of retries. A provider outage longer than that leaves dead jobs to retry by hand. Read `last_error` first. A provisioning job that fails with "no sealed ID" can't succeed and should be left dead.

### When a webhook fails

Monnify sends to `POST /api/webhooks/monnify`. Look for these log messages (`provider: monnify`):

| Log | Meaning | Action |
|---|---|---|
| `webhook signature rejected` (warn), HTTP 401 | Signature didn't match | Check `MONNIFY_SECRET_KEY` matches the Monnify dashboard. Monnify retries, so fixing the key lets later retries through. |
| `webhook payload unreadable` (warn), HTTP 400 | Signed, but not valid JSON for the event | Check the Monnify payload format. Nothing was recorded. |
| `webhook failed` (error), HTTP 500 | Our failure, e.g. the database | Monnify retries. Replays are safe: the ledger reference is unique. |
| `webhook needs attention` (error), outcome `unknown_account` | Money arrived for an account reference we don't know | Find the payment in Monnify. Nothing was credited. |
| `webhook needs attention`, outcome `unknown_transfer` | Payout outcome for a reference that isn't ours | Investigate in Monnify. |
| `webhook needs attention`, outcome `amount_mismatch` | Payout outcome amount differs from our transfer | Not applied. Compare with Monnify before doing anything. Reconciliation may still settle it from the status API. |
| `webhook processed` (info) | Handled: `credited`, `duplicate`, `ignored`, `transfer_updated` | None. |

A missed **pay-in** can only be recorded by the provider re-sending its webhook. There is no reconciliation job for pay-ins, and the admin pay-in always creates a new `SIM-` payment rather than replaying a real one. A missed **payout** webhook is covered by reconciliation.

### When a transfer is stuck

A transfer is `pending` from the moment the split runs until a webhook or reconciliation settles it. The money sits in `transfers_in_flight`, and the customer's account can't be closed meanwhile.

1. Find it: the "Transfers still pending" query above. `attempts` and `last_error` show the send history (`Provider timed out`, `Provider error 503`, `Rejected: …`).
2. Check jobs for it: `SELECT * FROM jobs WHERE payload->>'transferId' = '<transfer id>';`
   - A dead `payments.send_transfer` job: the send kept failing. Retry it (above). The same reference is sent again, and Monnify refuses a repeat (`D05`), so it can't pay twice.
   - No job at all and older than 24 hours: reconciliation gave up (it stops silently after 24 h). Queue a new check:

     ```sql
     INSERT INTO jobs (kind, payload) VALUES ('payments.check_transfer', '{"transferId": "<transfer id>", "attempt": 1}');
     ```

     Note a check older than 24 h still runs once, settles a final status, and then stops again.
3. If Monnify itself says the payout is still pending (for example waiting for an OTP in the sandbox), nothing in PaySplit can finish it. With `PAYOUTS_SIMULATED=true` this does not happen: the outcome is simulated right after the send.

Settling is forward-only (`pending → success | failed`, `success → reversed`) and posts a unique entry, so retries, late webhooks and reconciliation together can never post twice.

### How reconciliation works

- When a send ends with the payout still pending (and payouts are real), the worker queues `payments.check_transfer` for 30 s later.
- Each check asks Monnify `GET /api/v2/disbursements/single/summary?reference=<our reference>`.
  - Final status (`SUCCESS`, `FAILED`/`EXPIRED`/`CANCELLED`, `REVERSED`): settle it through the same function as the webhook.
  - Pending or not found: book the next check, doubling the delay (30 s, 1 min, 2 min … up to 1 h).
- It stops when the transfer is no longer pending, or 24 hours after the transfer was created.
- Each send attempt that ends pending starts its own chain. Extra checks are harmless.

---

## Log fields

The server logs JSON lines to stdout (`log/slog` JSON handler). Every line has `time`, `level` and `msg`. Secrets, request bodies, full account numbers and ID numbers are not logged.

| `msg` | Level | Extra fields |
|---|---|---|
| `http` | info | `method`, `path`, `status`, `duration_ms`, `request_id` (one per request) |
| `panic` | error | `err`, `path`, `request_id` |
| `request failed` | error | `path`, `err` (an unexpected error that became a 500) |
| `job failed` | warn | `kind`, `id`, `attempt`, `err` (truncated to 500 characters) |
| `job worker` | error | `err` (the worker couldn't claim or commit) |
| `webhook processed` / `webhook needs attention` | info / error | `provider`, `outcome` |
| `webhook signature rejected` / `webhook payload unreadable` | warn | `provider` |
| `webhook failed` | error | `provider`, `err` |
| `admin pay-in` | info | `admin`, `customer`, `run`, `reference`, `outcome` |
| `split run` | info | `user`, `execution`, `allocatedKobo`, `status` (Run Now only) |
| `wallet withdraw` | info | `user`, `wallet`, `amount` |
| `bank lookup unavailable` | warn | `path`, `err` |
| `sms skipped: no phone on file` | info | `user` |
| startup: `database ready`, `kyc provider`, `payments provider`, `payouts`, `mailer ready`, `web push`, `sms`, `listening`, `shutting down` | info | provider flags, `addr`, `env` |
| `fatal` | error | `err` (startup failed, process exits 1) |

The `request_id` comes from chi's RequestID middleware. It appears on `http` and `panic` lines. Other lines don't carry it.
