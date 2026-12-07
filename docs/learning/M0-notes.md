# M0 Notes: Foundations

M0 built the skeleton every later feature hangs on: one Go binary that serves the API and the React app, connects to Postgres, migrates itself, ships as a 15 MB Docker image, and runs live on Render with Neon. We also used throwaway spikes to test the external providers first (see `M0-spike-findings.md`).

---

## 1. The request lifecycle

```
Browser ──HTTPS──▶ Render edge (TLS ends here) ──HTTP──▶ our Go process :$PORT
                                                         │
                                  chi router: RequestID → Recoverer → request logger
                                                         │
             ┌───────────────────────────┬───────────────┴──────────────────────┐
          /healthz                    /api/*                         anything else
     ping DB (2s timeout)        API handlers; unknown       real file in embedded dist/? serve it
     200 ok / 503 degraded       path → JSON 404             else index.html (React Router decides)
```

- **RequestID** gives every request an ID, so the log lines for one request can be tied together.
- **Recoverer** turns a panic in a handler into a 500 response instead of a crashed process.
- **The logger** uses `slog`, which writes structured key=value logs that Render's log viewer can search.

## 2. One binary, one origin

- `//go:embed all:dist` compiles the built React files **into** the Go binary. You deploy one artifact, and the frontend and backend versions can never drift apart.
- Because the app and the API live on the **same origin** (same scheme, host and port):
  - There is no CORS setup. Browsers only apply CORS rules when a page calls a *different* origin.
  - Cookies can be `SameSite=Strict` and `HttpOnly`, which gives the strongest session protection (M1).
  - There is one URL to deploy, monitor and keep awake.
- The cost: frontend and backend are always deployed together. That's fine for a team of one.
- `all:` in the embed directive includes dotfiles. Without at least one file in `dist/` the embed fails to compile, so we commit `dist/.gitkeep`, and the web build script recreates it after Vite empties the folder.

## 3. SPA fallback vs API 404

- React Router handles URLs like `/wallets/42` **in the browser**. If the user refreshes on that URL, the server gets a request for a file that doesn't exist. Answering with `index.html` lets React take over and render the right page. This is the "SPA fallback".
- `index.html` is sent with `Cache-Control: no-cache`. It references hashed asset filenames, so a stale cached copy would point at old JavaScript after a deploy. The hashed assets themselves can be cached forever.
- **Exception: missing files under `/assets/`** get a plain 404, not `index.html`. That folder only holds build output, so a missing hashed file (e.g. an old version after a deploy) is genuinely missing. Serving HTML there would make the browser try to run HTML as JavaScript. Added after the M0 branch review; covered by `TestMissingAssetIs404`.
- **Exception: `/api/*`.** An unknown API path returns **JSON `{"error":"not_found"}` with status 404**, never HTML. Otherwise a typo in an API call would get a 200 with an HTML page, and the frontend would fail later trying to parse it as JSON, which is a confusing bug.

## 4. Configuration (12-factor)

- All config comes from **environment variables**: `PORT`, `DATABASE_URL`, `APP_ENV` and later the provider keys. The same image runs locally, in CI and on Render.
- `config.Load(getenv)` takes the lookup function **as a parameter**, so tests pass a fake map instead of changing real environment variables.
- A missing `DATABASE_URL` stops startup with a clear error. The error **never echoes values**, because the connection string contains a password.
- Secrets live only in `.env` (git-ignored, chmod 600) and Render's environment settings.

## 5. Database and migrations

- **pgx/v5 `pgxpool`** gives a pool of reusable connections. Opening a Postgres connection is expensive (TCP + TLS + auth), so we reuse them. `Connect` pings once, so a bad URL fails at startup, not on the first user request.
- **goose** migrations are plain numbered `.sql` files, **embedded** in the binary and applied on startup.
  - Idempotent: goose records applied versions in `goose_db_version`, so running `Up` twice is a no-op. Tested in `TestMigrateIsIdempotent`.
  - **Postgres advisory lock** (`WithSessionLocker`): if two instances start at once, only one migrates and the other waits. Without the lock, both could try to create the same table.
  - **Fail fast:** if a migration fails, the process exits. Render then keeps the *old* version running, because the new one never passes its health check.
- **Neon vs Render Postgres:** Render's free Postgres **expires after 30 days**, but Neon's free tier doesn't. Neon also branches and pauses compute when idle; the first query after a pause takes about a second longer.

## 6. Health check: `/healthz`

- Pings the DB with a **2-second timeout**. A hanging DB must not hang the health check.
- Returns 200 `{"status":"ok","db":"ok"}`, or **503** `{"status":"degraded","db":"error"}` when the DB is unreachable.
- Render uses it to decide whether a new deploy is healthy, and the keep-alive workflow pings it.

## 7. Graceful shutdown

- `signal.NotifyContext` catches SIGINT/SIGTERM. Render sends SIGTERM when it replaces an instance.
- `server.Shutdown(10s)` stops accepting new connections and **lets in-flight requests finish**. Without this, a deploy could cut a request off halfway, for example after money was debited in the DB but before the response was sent. With transactions, the DB stays consistent anyway, but the user gets an error.
- `ReadHeaderTimeout: 5s` defends against **Slowloris**: a client that sends headers extremely slowly to hold connections open and exhaust the server.

## 8. Docker image

Built in three stages:
1. A Node stage builds React.
2. A Go stage copies the built files in and compiles a static binary (`CGO_ENABLED=0`, `-trimpath -ldflags="-s -w"`).
3. The final stage is **distroless static, nonroot**.
- **Why distroless:** no shell and no package manager, so a much smaller attack surface. The image is about 15 MB.
- **Why nonroot:** if the process is compromised, the attacker isn't root inside the container.
- The Node toolchain and Go compiler are **not** in the final image. Multi-stage builds keep only the output.
- `.dockerignore` keeps `.env`, `.git`, the PDFs and `node_modules` out of the build context, so secrets can't leak into image layers.

## 9. Render free tier and keep-alive

- Render's free plan **sleeps after 15 minutes without traffic**. The first request after that waits about 30–60 seconds for a cold start, and webhooks could time out during that wait.
- `keepalive.yml` curls `/healthz` every 10 minutes from GitHub Actions.
- **Gotcha:** scheduled workflows only run from the **default branch**, so keep-alive starts once M0 is merged to `main`.
- Honest trade-off: this works around a free-tier limit. In production you'd pay for an instance that never sleeps.

## 10. CI

- GitHub Actions runs Go vet and tests against a **real Postgres service container**, plus the web tests and build, on every push.
- Why a real Postgres: the parts we care most about (migrations, later constraints and locks) can't be tested meaningfully against a mock.

## 11. Lightweight DDD layout

- `internal/platform/` holds plumbing: HTTP server, config, database, embedded web UI.
- Each business area is a **bounded context**: identity, kyc, ledger, destinations, splitting, payments, notifications. Each has `domain/` (pure rules), `app/` (use cases and the **ports**, i.e. interfaces) and `adapters/` (Postgres, HTTP, provider clients).
- **Dependency rule:** `adapters → app → domain`, never the reverse. `internal/architecture_test.go` parses imports and **fails the build** if `domain` or `app` imports `database/sql`, pgx, chi, platform code and so on.
- **Payoff, already real:** the payment provider changed twice in M0. Because providers sit behind ports as **anti-corruption layers**, that would cost one adapter, not a rewrite.

## 12. Spikes and provider decisions

- Spikes are throwaway programs that learn real behaviour before committing product code. They are cheap to write and expensive to skip.
- **Results:**
  - Dojah KYC works.
  - Brevo email works.
  - Paystack virtual accounts aren't enabled for this business.
  - Monnify's pay-in simulator is blocked.
  - So the payment provider is **decided in M3**, with Flutterwave leading.
- We **do not fake webhooks** for the demo. The brief requires real sandbox integrations.
- Money is **int64 kobo**. Converting to naira for a provider uses integer math (`kobo/100`, `kobo%100`), never float64.

---

## Likely interview questions

1. Why Go + React in one deployment instead of separate frontend and backend hosts?
2. What does the SPA fallback do, and why must `/api/*` be excluded from it?
3. Why run migrations on startup, and what happens if two instances start at the same time?
4. What does your health check actually check, and why does it have a timeout?
5. Walk me through what happens to in-flight requests during a deploy.
6. Why a distroless, nonroot image? What can't an attacker do there?
7. Your free host sleeps; how did you deal with that, and what's the honest trade-off?
8. Your payment provider changed during development. How did the architecture absorb that?

---

## Quiz results

**2026-12-07: 8.5/10 (85%). Passed** (gate: 80%).

| # | Type | Topic | Score |
|---|---|---|---|
| 1 | why | Same origin: no CORS, SameSite cookies; cost: deployed together | 1 |
| 2 | why | int64 kobo: floats can't store decimal fractions exactly | 1 |
| 3 | why | Distroless (no shell or package manager) + nonroot | 1 |
| 4 | why | Provider behind a port; dependency rule enforced by a test | ½ |
| 5 | how | Refresh on `/wallets/42`: SPA fallback trace | 0 |
| 6 | how | SIGTERM → `server.Shutdown` → in-flight requests finish | 1 |
| 7 | how | Advisory lock + `goose_db_version` | 1 |
| 8 | what if | DB down → `/healthz` 503, 2s timeout, keep-alive goes red | 1 |
| 9 | what if | Broken migration → exit non-zero → Render keeps the old instance | 1 |
| 10 | what if | Webhook while asleep → timeout → retry → idempotent handler | 1 |

Q6 was first answered with pasted text. It was counted only after a follow-up answered in my own words (the user gets a 502, and the uncommitted transaction rolls back).

**Topics to revise before the interview:**
- **SPA fallback (§3):** the server never knows which pages exist. Any non-file, non-API path gets `index.html` (200) and React Router renders the page. `/api/*` gets an honest JSON 404.
- **Ports and adapters (§11):** the use case depends on our own interface, and the adapter translates provider quirks (the anti-corruption layer). Changing provider means a new adapter. The rule is enforced by a failing test because conventions decay under deadline pressure.
