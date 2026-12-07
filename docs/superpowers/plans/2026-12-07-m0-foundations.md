# M0 — Foundations & Sandbox Spikes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A deployed "walking skeleton" — one Go binary on Render that serves an embedded React app and a DB-backed `/healthz` against Neon Postgres — plus spike findings proving Paystack (DVA + simulated pay-in), Dojah (BVN/NIN + liveness) and Brevo (email) work in sandbox.

**Architecture:** Go HTTP server (chi) with one router that serves `/healthz`, `/api/*` (JSON) and falls back to the embedded React build (`embed.FS`) for every other path. Migrations are embedded too and run on startup (goose). Multi-stage Dockerfile builds web → Go → distroless image. Spikes are throwaway Go programs under `backend/cmd/spike/` whose only output is a findings doc.

**Tech Stack:** Go 1.27, chi v5, pgx/v5 (pgxpool), goose v3 (library), Node 22 + Vite + React 19 + TypeScript + Tailwind v4 + React Router + Vitest, Docker, Render (free web service), Neon (free Postgres), GitHub Actions, cloudflared quick tunnel (spike webhooks).

**Spec:** `docs/superpowers/specs/2026-12-07-paysplit-design.md` (milestone M0)

## Global Constraints

- One deployment: the Go binary serves both API and React app from the same origin.
- Free tools only; real sandboxes, no mocks for Paystack/Dojah/Brevo.
- Secrets live only in `.env` (gitignored) locally and Render env vars in prod; `.env.example` lists names with empty values. Never log secret values.
- Go module path: `github.com/OlayiwolaSherrifSalawu/PaySplit/backend`.
- `PORT` from env (Render sets it), default `8080`. `DATABASE_URL` required.
- Every milestone ends with `docs/learning/M<n>-notes.md` and a 10-question quiz (4 why / 3 how / 3 what-if); proceed only at ≥ 80%.

## Review Focus

1. Refreshing a deep link like `/dashboard` must return the React `index.html` (200), not 404 → test in Task 1.
2. An unknown `/api/...` path must return a JSON 404, never `index.html` (the frontend would try to parse HTML as JSON) → test in Task 1.
3. Database down at runtime: `/healthz` returns 503 with `{"status":"degraded","db":"error"}` so Render/monitoring see it → test in Task 1.
4. Missing `DATABASE_URL`: startup fails with an error naming the variable (and no secret value) → test in Task 2.
5. Migrations run twice (every Render restart) must be a no-op, not an error → test in Task 2.

---

### Task 0: Learning primer (no code)

- [ ] **Step 1:** In chat, explain (≤ 10 min read): what happens on one HTTP request from browser → Render → Go router → Postgres → response; why one binary embeds the frontend (same origin, no CORS, one URL); what migrations are and why they run on startup; what a "spike" is and why it comes before product code.
- [ ] **Step 2:** User says they're ready, or asks questions until they are.

---

### Task 1: Go HTTP server with health check and SPA fallback

**Files:**
- Create: `backend/go.mod`, `backend/cmd/server/main.go`
- Create: `backend/internal/httpapi/router.go`, `backend/internal/httpapi/router_test.go`
- Create: `backend/internal/webui/embed.go`, `backend/internal/webui/dist/.gitkeep`
- Create: `.gitignore`

**Interfaces:**
- Produces:
  - `type Pinger interface { Ping(ctx context.Context) error }` (satisfied by `*pgxpool.Pool`)
  - `type Deps struct { DB Pinger; Static fs.FS; Logger *slog.Logger }`
  - `func NewRouter(d Deps) http.Handler`
  - `webui.Dist() fs.FS` — the embedded `dist` directory (sub-FS rooted at `dist`)

- [ ] **Step 1: Write failing tests** in `router_test.go` using `httptest` and `fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}, "assets/app.js": {...}}`:
  - `TestHealthzOK`: fake pinger returns nil → `GET /healthz` is 200, body `{"status":"ok","db":"ok"}`.
  - `TestHealthzDBDown`: fake pinger returns error → 503, body `{"status":"degraded","db":"error"}`.
  - `TestSPAFallback`: `GET /dashboard` → 200, body contains `<html>app</html>`.
  - `TestStaticAsset`: `GET /assets/app.js` → 200 with the file's bytes.
  - `TestUnknownAPIIsJSON404`: `GET /api/nope` → 404, `Content-Type: application/json`, body `{"error":"not_found"}`.
- [ ] **Step 2:** `cd backend && go test ./internal/httpapi/...` → FAIL (package/func missing).
- [ ] **Step 3: Implement `NewRouter`.** chi router with `middleware.RequestID`, `middleware.Recoverer`, and an slog request logger. `/healthz` pings with a 2s timeout. Mount `/api` sub-router whose `NotFound` writes the JSON 404. Root `NotFound` handler: if the path exists in `Static`, serve it via `http.FileServerFS`; otherwise serve `index.html`. If `index.html` is missing (frontend not built) return 503 text `frontend not built`.
- [ ] **Step 4: Implement `webui`.** `//go:embed all:dist` into `embed.FS`; `Dist()` returns `fs.Sub(files, "dist")`. `.gitignore` ignores `backend/internal/webui/dist/*` except `.gitkeep`, plus `.env`, `node_modules`, `web/dist`.
- [ ] **Step 5:** `go test ./...` → PASS.
- [ ] **Step 6: Commit** — `feat(server): chi router with healthz and SPA fallback`.

---

### Task 2: Config, Postgres connection, embedded migrations

**Files:**
- Create: `backend/internal/config/config.go`, `backend/internal/config/config_test.go`
- Create: `backend/db/embed.go`, `backend/db/migrations/00001_extensions.sql`
- Create: `backend/internal/database/database.go`, `backend/internal/database/database_test.go`
- Create: `docker-compose.yml`, `.env.example`
- Modify: `backend/cmd/server/main.go`

**Interfaces:**
- Consumes: `httpapi.NewRouter`, `httpapi.Deps`, `webui.Dist()` (Task 1)
- Produces:
  - `type Config struct { Port string; DatabaseURL string; AppEnv string }`
  - `func config.Load(getenv func(string) string) (Config, error)`
  - `db.Migrations embed.FS` (embeds `migrations/*.sql`)
  - `func database.Connect(ctx context.Context, url string) (*pgxpool.Pool, error)`
  - `func database.Migrate(ctx context.Context, pool *pgxpool.Pool) error` (goose, dialect `postgres`, via `stdlib.OpenDBFromPool`)

- [ ] **Step 1: Write failing config tests:**
  - `TestLoadDefaults`: `DATABASE_URL=x`, nothing else → `Port=="8080"`, `AppEnv=="development"`.
  - `TestLoadPortFromEnv`: `PORT=10000` → `Port=="10000"`.
  - `TestLoadMissingDatabaseURL`: empty → error whose message contains `DATABASE_URL` and does not contain any other env value.
- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement `Load`. **Step 4:** Run → PASS.
- [ ] **Step 5: Migration** `00001_extensions.sql`: goose Up = `CREATE EXTENSION IF NOT EXISTS pgcrypto; CREATE EXTENSION IF NOT EXISTS citext;` Down = drop both.
- [ ] **Step 6: Write failing integration test** `TestMigrateIsIdempotent` (skips unless `TEST_DATABASE_URL` set): `Connect`, `Migrate` twice → both nil; `SELECT 1 FROM pg_extension WHERE extname='citext'` returns a row.
- [ ] **Step 7:** `docker-compose.yml`: service `db`, image `postgres:16`, port `5432`, user/pass/db `paysplit`. `docker compose up -d db`, then `TEST_DATABASE_URL=postgres://paysplit:paysplit@localhost:5432/paysplit?sslmode=disable go test ./internal/database/...` → FAIL.
- [ ] **Step 8:** Implement `Connect` (pgxpool, ping on connect) and `Migrate`. Run → PASS.
- [ ] **Step 9: Wire `main.go`:** load config → connect → migrate (on error: log and `os.Exit(1)`) → `NewRouter` → `http.Server` with `ReadHeaderTimeout: 5s` → graceful shutdown on SIGINT/SIGTERM (10s).
- [ ] **Step 10:** `go run ./cmd/server` with `DATABASE_URL` set → `curl localhost:8080/healthz` prints `{"status":"ok","db":"ok"}`; stop Postgres → returns 503.
- [ ] **Step 11: Commit** — `feat(db): config, pgx pool and embedded goose migrations`.

---

### Task 3: React app shell (Vite + TS + Tailwind) building into the Go embed dir

**Files:**
- Create: `web/` via `npm create vite@latest web -- --template react-ts`, then trim boilerplate
- Modify: `web/vite.config.ts`, `web/src/App.tsx`
- Create: `web/src/App.test.tsx`, `web/src/api/health.ts`

**Interfaces:**
- Consumes: `GET /healthz` → `{status: "ok"|"degraded", db: "ok"|"error"}` (Task 1)
- Produces: `fetchHealth(): Promise<{status: string; db: string}>` in `web/src/api/health.ts`; `npm run build` writes to `backend/internal/webui/dist`

- [ ] **Step 1:** Scaffold; add `tailwindcss @tailwindcss/vite react-router` and dev deps `vitest @testing-library/react @testing-library/jest-dom jsdom`.
- [ ] **Step 2:** `vite.config.ts`: plugins react + tailwind; `build.outDir: '../backend/internal/webui/dist'`, `emptyOutDir: true`; dev `server.proxy` for `/api` and `/healthz` → `http://localhost:8080`; `test.environment: 'jsdom'`.
- [ ] **Step 3: Write failing test** `App.test.tsx`: stub `fetch` to resolve `{status:"ok",db:"ok"}` → renders heading `PaySplit` and text `API: ok`; stub rejecting → text `API: unreachable`.
- [ ] **Step 4:** `npx vitest run` → FAIL. **Step 5:** Implement `App` (BrowserRouter, one route `/` showing heading + status from `fetchHealth`). **Step 6:** → PASS.
- [ ] **Step 7:** `npm run build`, then `go run ./cmd/server` → browser at `localhost:8080/` shows "API: ok"; `localhost:8080/anything` also shows the app.
- [ ] **Step 8: Commit** — `feat(web): React shell embedded into Go binary`.

---

### Task 4: Docker image, Render deploy, CI and keep-alive

**Files:**
- Create: `Dockerfile`, `.dockerignore`, `render.yaml`, `Makefile`
- Create: `.github/workflows/ci.yml`, `.github/workflows/keepalive.yml`

- [ ] **Step 1: Dockerfile** — stage `web` (`node:22-alpine`, `npm ci && npm run build`), stage `build` (`golang:1.27-alpine`, copy backend + built dist, `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server`), final `gcr.io/distroless/static-debian12:nonroot`, `EXPOSE 8080`, `ENTRYPOINT ["/server"]`.
- [ ] **Step 2:** `docker build -t paysplit . && docker run --rm -e DATABASE_URL=<local, host.docker.internal> -p 8080:8080 paysplit` → `curl localhost:8080/healthz` is ok and `/` serves the app.
- [ ] **Step 3: Makefile** targets: `dev-db`, `test` (go + vitest), `web`, `run`, `docker`.
- [ ] **Step 4: ci.yml** on push/PR: Go job (`go vet ./...`, `go test ./...` with a `postgres:16` service and `TEST_DATABASE_URL`), web job (`npm ci`, `npx vitest run`, `npm run build`).
- [ ] **Step 5: USER ACTION** — create GitHub repo, push branch; create Neon project (copy pooled connection string with `sslmode=require`); create Render web service from repo (Docker runtime, free plan, env `DATABASE_URL`, `APP_ENV=production`, health check path `/healthz`). `render.yaml` documents the same settings.
- [ ] **Step 6:** Verify live: `curl https://<app>.onrender.com/healthz` → `{"status":"ok","db":"ok"}`; browser shows the app; CI green.
- [ ] **Step 7: keepalive.yml** — `schedule: cron: '*/10 * * * *'` + `workflow_dispatch`; `curl -fsS --retry 3 --max-time 90 "$APP_URL/healthz"` with `APP_URL` from repo variable. Trigger once manually → green.
- [ ] **Step 8: Commit** — `chore(deploy): Dockerfile, Render, CI and keep-alive`.

---

### Task 5: Sandbox spikes (throwaway) and findings

**Files:**
- Create: `backend/cmd/spike/paystack/main.go`, `backend/cmd/spike/dojah/main.go`, `backend/cmd/spike/brevo/main.go`, `backend/cmd/spike/webhook/main.go`
- Create: `docs/learning/M0-spike-findings.md`
- Modify: `.env.example` (add `PAYSTACK_SECRET_KEY`, `DOJAH_APP_ID`, `DOJAH_SECRET_KEY`, `DOJAH_BASE_URL`, `BREVO_API_KEY`, `MAIL_FROM`)

Spikes have no tests by design; their deliverable is the findings doc. Confirm every endpoint path against the provider's current docs before calling it.

- [ ] **Step 1: USER ACTION** — sign up for Paystack (test mode), Dojah (sandbox app), Brevo (verify a single sender email); fill `.env`.
- [ ] **Step 2: Webhook receiver** (`spike/webhook`): listens on `:9000`, verifies `x-paystack-signature` = hex HMAC-SHA512(body, `PAYSTACK_SECRET_KEY`), logs event type + whether signature matched. Expose via `cloudflared tunnel --url http://localhost:9000`; set the tunnel URL as Paystack's test webhook URL.
- [ ] **Step 3: Paystack spike:** create customer → create dedicated account (test mode, `preferred_bank` per docs, e.g. `test-bank`) → print account number/bank. Then fund it using Paystack's test-mode method for DVA credits (e.g. their demo bank) and capture the `charge.success` webhook shape (channel `dedicated_nuban`). Also call bank list, resolve account number, and create one test transfer recipient + transfer with a fixed `reference`; repeat the same reference and record what Paystack returns.
  - **Decision gate:** if a DVA pay-in cannot be simulated in test mode, repeat with Monnify sandbox (reserved account + its payment simulator) and record that we switch providers for pay-ins.
- [ ] **Step 4: Dojah spike:** sandbox BVN lookup and NIN lookup using Dojah's documented test identifiers; record response fields we'll map. Determine how liveness works in sandbox (EasyOnboard web widget vs. liveness API) and whether results come back by webhook or polling.
- [ ] **Step 5: Brevo spike:** send one transactional email from the verified sender to the user's own inbox; record delivery and free-tier limit.
- [ ] **Step 6: Write `M0-spike-findings.md`** — per provider: works? (yes/no), exact endpoints used, sample payloads (redact names, emails, account numbers), webhook event names, idempotency behaviour, gotchas, and the decision for M2–M4.
- [ ] **Step 7: Commit** — `spike: provider sandbox findings` (spike code + findings; no secrets — check `git diff --cached` for keys first).

---

### Task 6: Learning notes and quiz gate

**Files:**
- Create: `docs/learning/M0-notes.md`

- [ ] **Step 1: Write notes** — what we built and why: request lifecycle, single binary + `embed`, same-origin benefits, SPA fallback vs. API 404, migrations on startup and idempotency, graceful shutdown, distroless image, Render sleep + keep-alive trade-off, Neon vs Render Postgres, spike decisions; end with ~8 likely interview questions.
- [ ] **Step 2: Quiz** in chat: 10 questions (4 why, 3 how, 3 what-if), one at a time; grade each with a short explanation.
- [ ] **Step 3:** Record score and missed topics at the bottom of `M0-notes.md`. If < 80%: re-teach missed topics, 5 new questions on them, record again.
- [ ] **Step 4: Commit** — `docs: M0 learning notes and quiz result`. Gate passed → start M1 plan.
