# M1 Notes: Authentication

M1 added accounts: customers sign up, verify their email, sign in and reset their password. Admins have a separate login and can only be created from the command line. The authentication is built in-house, without an auth service, because the interview will ask how each part works. It's live at https://paysplit-5kze.onrender.com.

---

## 1. The flows at a glance

```
Register ──▶ validate all fields ──▶ hash password (Argon2id)
         ──▶ ONE transaction: rate check → insert user → create token → queue email → audit
         ──▶ 202 "check your email"            (same answer if the email already exists)

Worker ──▶ claims the queued job ──▶ Brevo API ──▶ inbox: /verify-email?token=…

Verify ──▶ hash the token, consume it atomically (single use, not expired, right purpose)
       ──▶ mark email verified

Login ──▶ lockout check ──▶ Argon2 verify (dummy hash if no such user)
      ──▶ create session row ──▶ Set-Cookie: __Host-ps_session=<random token>

Every request ──▶ cookie → hash → look up session → expired? delete : touch → Principal in context
```

## 2. Passwords: Argon2id

- **Why not SHA-256?** Fast hashes are made to be fast, so an attacker with a stolen database can try billions of guesses a second on a GPU. Password hashes are made to be **slow and memory-hungry**.
- **Argon2id** won the Password Hashing Competition. "id" mixes defences against GPU cracking and against side-channel attacks.
- **Settings: m=19 MiB, t=2, p=1** (an OWASP-recommended set). Each guess needs 19 MiB of RAM, which makes massively parallel GPU cracking expensive.
- **Random 16-byte salt per password.** Two people with the same password get different hashes, so precomputed tables are useless.
- **Stored in PHC format:** `$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>`. The settings travel with the hash, so we can raise them later: old hashes still verify with their own settings.
- **Constant-time compare** (`subtle.ConstantTimeCompare`). A normal `==` stops at the first different byte, so response time would leak how close a guess was.
- **Memory cap:** at most 4 hashes run at once (a semaphore channel), about 76 MiB. Found in the final review: 25 simultaneous logins would have used about 475 MiB on a 512 MB instance.

## 3. Email tokens (verify and reset)

- **32 random bytes** from `crypto/rand`, base64url in the link. That's 256 bits of entropy, so guessing is impossible.
- **Only the SHA-256 hash is stored.** If the database leaks, the attacker can't use the tokens. A fast hash is fine here: the token is random, not a human password, so there's nothing to brute-force.
- **Single use, atomically:** `UPDATE … SET consumed_at = now WHERE hash = $1 AND purpose = $2 AND consumed_at IS NULL AND expires_at > now RETURNING user_id`. Two simultaneous clicks: exactly one gets a row.
- **One purpose each:** a reset token can't verify an email, and a verify token can't reset a password.
- **Expiry:** verify 24 h, reset 1 h. Reset is shorter because it's more powerful.
- **The token leaves the URL right away:** the page calls `history.replaceState`, and `Referrer-Policy: no-referrer` means it never leaks to another site.
- **A password reset also:** kills every session for that user (an attacker who was signed in is out), marks the email verified (receiving the link proves you own the inbox), and emails "your password was changed".

## 4. Sessions, not JWTs

| | Server-side session (ours) | JWT |
|---|---|---|
| Log out / revoke | Delete the row, effective immediately | Hard: the token stays valid until it expires (needs a denylist) |
| "Sign out everywhere" after a reset | `DELETE FROM sessions WHERE user_id` | Not possible without extra machinery |
| Cost | One DB lookup per request | None (just verify a signature) |
| Fits | One server and one DB, like ours | Many services that can't share a DB |

- The cookie holds a random token. The DB stores its **hash**, so a leaked sessions table can't be replayed.
- **Two expiry limits:**
  - **Absolute:** customer 7 days, admin 12 hours. Sign in again after that, however active you are.
  - **Idle:** customer 24 hours, admin 30 minutes. A forgotten tab dies.
  - Admins get shorter limits because their sessions are more powerful.
- `last_seen_at` is touched **at most once a minute**, so we don't write to the DB on every request.
- Expired sessions are deleted as soon as they're seen.

## 5. The cookie

`__Host-ps_session=<token>; Path=/; Secure; HttpOnly; SameSite=Strict`

- **HttpOnly:** JavaScript can't read it, so even an XSS bug can't steal the session.
- **Secure:** sent over HTTPS only.
- **SameSite=Strict:** the browser doesn't send it on requests started by another site.
- **`__Host-` prefix:** the browser only accepts the cookie if it's Secure, has Path=/ and has no Domain attribute, so a sibling subdomain can't overwrite it.
- **In development:** plain `ps_session` without Secure, because localhost is plain http.

## 6. CSRF: three layers

CSRF means another site makes your browser send a request to us carrying your cookie.

1. **SameSite=Strict:** the cookie isn't attached to cross-site requests at all.
2. **`http.CrossOriginProtection`** (Go 1.25+): unsafe methods (POST and so on) are rejected with 403 if the browser marks the request as cross-site (`Sec-Fetch-Site`), or the `Origin` doesn't match the host.
3. **JSON-only bodies:** a plain HTML `<form>` can't send `application/json`, and anything else gets 415.

We don't need CSRF tokens: these layers cover modern browsers, and the app and API share one origin.

## 7. Not revealing who has an account

- **Register always answers 202.** If the email exists, the *owner* gets an "already registered" email with login and reset links. The person typing learns nothing.
- **Forgot-password and resend always answer 202,** whether or not the account exists.
- **Login with an unknown email** still runs an Argon2 verify against a dummy hash, so it takes as long as a wrong password. No timing leak.
- **The wrong door** (an admin on the customer login, or the reverse) gets the same "Incorrect email or password".

## 8. Rate limits

They're stored in a `rate_events` table, so they survive restarts and would work across several servers (an in-memory counter wouldn't).

| Action | Key | Limit | When exceeded |
|---|---|---|---|
| Register, resend, forgot (per person) | email + client IP | 1/min, 5/h | 429 + `Retry-After` |
| Same actions (per inbox) | email | 10/h | 202, but **no email sent** (silent) |
| Login failures | email | 5 per 15 min | 429 lockout |

- **Why two levels for emails?** With only an email key, an attacker could spam *your* address and block *you* for an hour. Now the attacker only uses up their own email + IP allowance, and the inbox cap stops email-bombing without giving anyone a lockout to aim at you.
- **Why is login keyed on email only?** Stopping password guessing matters more than availability. Keying on IP would let a botnet try 5 guesses from each of thousands of IPs.
- **Only failures count** toward the login lockout. Blocked attempts aren't recorded, so waiting always helps.
- **Known limit:** count-then-insert isn't atomic, so a burst can slightly exceed a limit. That's fine for abuse protection.

## 9. The client IP behind proxies

- Each proxy **appends** the address it received the connection from to `X-Forwarded-For`. Everything to the left of the proxies' entries was written by the client and can be faked.
- With N trusted proxies, the real client is the entry **N places from the right** (`TRUSTED_PROXY_HOPS`). A missing, short or garbled header falls back to the TCP peer.
- **Measured on Render, not guessed.** We sent a fake `X-Forwarded-For: 192.0.2.123` and read the IP the audit row recorded:

  | Hops | Recorded | Meaning |
  |---|---|---|
  | 1 | 10.x | Render's internal balancer |
  | 2 | 162.158.x | Cloudflare |
  | 3 | the real user IP ✅ | the client |

  So the chain is `fake, client, Cloudflare, Render-internal`, and **3** is set in Render.
- **Re-measure if Render changes its setup:** make a failed login with a made-up email and a fake header, then `SELECT ip FROM audit_events WHERE metadata->>'email' = '<probe>'`.

## 10. The email outbox and worker

- **The problem:** if the handler calls Brevo directly, a Brevo outage fails the signup. Sending *after* commit can lose the email if we crash in between. Sending *before* commit can email someone about an account that then rolls back.
- **The fix (transactional outbox):** the email job is inserted into `jobs` **in the same transaction** as the user. Both happen or neither does.
- **The worker:**
  - Claims jobs with `SELECT … FOR UPDATE SKIP LOCKED`, so two workers never take the same job.
  - Runs the handler while holding the lock.
  - Deletes the job on success; on failure it retries after 2^n seconds (capped at 1 h).
  - After 8 attempts the job is marked `dead`.
- **At-least-once:** a crash after Brevo accepted the email but before we delete the job means it's sent again. A duplicate email is acceptable; a lost one isn't.
- **Only claims kinds it can handle**, so during a rolling deploy the old version won't grab (and kill) jobs only the new version understands.
- **Graceful shutdown:** on SIGTERM, the worker finishes or rolls back its current job before the DB pool closes.

## 11. The audit log

- `audit_events` records who did what, when, from which IP and user agent: registrations, logins (with which door), resets and so on.
- **Append-only against the app's own code:** a trigger raises an error on UPDATE or DELETE, so a bug (or SQL injection through the app) can't rewrite history.
- **Correction (security audit):** that does *not* stop someone holding the database password. The app's DB role owns the tables (it runs the migrations), and an owner can `TRUNCATE` (row triggers don't fire), disable the trigger or drop the table. The proper fix is two roles: a migration role that owns the schema, and an app role granted only `INSERT, SELECT` on the audit tables, plus a `BEFORE TRUNCATE` trigger. Planned with the M3 ledger, which needs the same protection.

## 12. Admins

- They're in the same `users` table, with `role = 'admin'` (constrained by a CHECK).
- **There's no sign-up path:** admins are created only by `cmd/admin`, run by someone with database access. The password is typed at a hidden prompt, never passed as a flag, because flags show up in shell history and `ps`.
- They have separate endpoints (`/api/admin/*`) and pages (`/admin/*`), shorter sessions, and `RequireRole(admin)` on every admin route. A customer gets 403.

## 13. Security headers

| Header | Protects against |
|---|---|
| `Content-Security-Policy` (self only, `frame-ancestors 'none'`) | Injected scripts can't run or send data to other sites |
| `Strict-Transport-Security` (production) | Downgrading a later visit to http:// |
| `X-Frame-Options: DENY` | Clickjacking (older browsers) |
| `X-Content-Type-Options: nosniff` | The browser guessing a file is a script |
| `Referrer-Policy: no-referrer` | Tokens in the URL leaking via Referer |
| `Cross-Origin-Opener-Policy: same-origin` | Cross-window attacks |

**Server timeouts:** ReadHeader 5 s (Slowloris), Read 15 s, Write 30 s, Idle 60 s.

## 14. Fail-fast configuration (seen live)

- In production the server **refuses to start** without `APP_BASE_URL`, `BREVO_API_KEY` and `MAIL_FROM`. The error names the missing variables and never prints values.
- On deploy day, `APP_BASE_URL` was missing in Render. The new version refused to start, and Render kept the old version serving. No outage, and the logs said exactly what to fix.
- Starting anyway would have been worse: emails would have gone out with broken links.

## 15. Frontend

- **TanStack Query `useMe()`:** one cached "who am I" call. `RequireAuth` uses it to redirect to login with `?next=`.
- **`safeNext`** only allows same-site paths starting with a single `/`. A `next=https://evil.com` (or `//evil.com`) can't turn our login into a redirect to a phishing site.
- **Forms:** react-hook-form with shared validators that mirror the backend's rules. The server remains the authority, and the client checks are only for speed.
- All field errors show at once. Error text is tied to its input with `aria-describedby`, and the field is marked with `aria-invalid`.

## 16. How it's tested

- **Domain unit tests:** email, name and password rules, token TTLs, session expiry.
- **Integration tests** against real Postgres (a separate `paysplit_test` database): every use case, with a **fake clock** so expiry and rate limits are tested without waiting.
- **HTTP tests:** status codes, cookies, CSRF, the JSON error shape, CSP and HSTS.
- **Web:** Vitest + Testing Library, rendering the real app with a fake `fetch`.
- **CI** also runs `sqlc diff`, so generated DB code can't drift from the SQL.

## 17. Known limits (say these before the interviewer does)

- No per-IP cap across *different* emails for **verification emails**, so one IP can trigger them to many addresses. Brevo's 300/day quota bounds it. (Logins now do have a per-IP cap; see the hardening entry in the build log.)
- ~~Rate-limit checks aren't atomic.~~ Fixed after the security audit: a burst *did* bypass the login lockout entirely (1,000 simultaneous guesses all got through), not "slightly". Limits now reserve atomically under a Postgres advisory lock.
- Password policy is 8+ characters with a letter and a digit. Current NIST/ASVS guidance prefers 12–15+ characters, no composition rules, and a breached-password check. Planned.
- The Argon2 concurrency limit (4 at once) doesn't give up when the client disconnects, so a flood can still queue work. The per-IP and sign-up limits now bound it.
- Audit IPs, rate events and dead jobs are never cleaned up (no retention schedule yet).
- Dead email jobs keep their payload, including the token link. They expire in ≤24 h, but a cleanup job would be tidier.
- No 2FA for admins yet.
- `TRUSTED_PROXY_HOPS` depends on Render's proxy chain and must be re-measured if it changes.

---

## Likely interview questions

1. Why Argon2id instead of bcrypt or SHA-256? What do m, t and p mean?
2. Why store only a hash of the session and email tokens?
3. Sessions or JWT? How would you log a user out everywhere?
4. Walk me through what stops CSRF here.
5. How does your API avoid revealing whether an email is registered?
6. What happens if Brevo is down when someone registers?
7. Two workers run at once. How do you stop an email being sent twice? Can it still happen?
8. How do you get the real client IP behind Cloudflare and Render? Why not the first `X-Forwarded-For` entry?
9. What stops a customer calling an admin endpoint directly with curl?
10. What did your final review find, and how did you prove the fix?

## Quiz results

**Score: 8.5 / 10 (85%), passed.** Taken 2026-12-08.

| # | Type | Topic | Result |
|---|---|---|---|
| 1 | Why | Fast hash for tokens, slow hash for passwords | ✅ |
| 2 | Why | Sessions vs JWT (log out everywhere) | ✅ |
| 3 | Why | Same 202 for duplicate sign-ups (no enumeration) | ✅ |
| 4 | Why | Cookie flags: HttpOnly vs XSS, SameSite vs CSRF | ✅ |
| 5 | How | Register → outbox → worker → Brevo; Brevo down | ✅ |
| 6 | How | Cookie → hash → session lookup → 401 | ✅ |
| 7 | How | Customer curls an admin endpoint | 🟡 ½ (result right, trace missing) |
| 8 | What-if | Botnet vs email-keyed lockout | ✅ |
| 9 | What-if | Two workers, one job | ❌ |
| 10 | What-if | Fail-fast config | ✅ |

**Revise before the interview:**
- **Q7, the role-check trace:** `Authenticate` identifies the user, then `RequireRole(admin)` returns 403. 401 means "don't know you"; 403 means "know you, not allowed". It's enforced on the server, because `curl` skips the frontend.
- **Q9, `FOR UPDATE SKIP LOCKED`:** the first worker locks the row, and the second skips it, so a job can't be claimed twice. A duplicate is still possible after a crash between "Brevo accepted" and "job deleted" (at-least-once). Idempotency is the receiver-side fix, and it's needed for money in M4.
- **Clarified during the quiz:** the user row is saved synchronously, in the request's transaction. Only the email *sending* is asynchronous (the transactional outbox).
