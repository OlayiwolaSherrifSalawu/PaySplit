# M2 Notes: Onboarding and KYC

What we built, why, and what an interviewer is likely to probe. Code lives in
`backend/internal/kyc`, `backend/internal/payments` and `web/src/pages/onboarding`.

## 1. The flow at a glance

```
Register (M1) → verify email → /onboarding
  1. Profile:   country (Nigeria) + phone          PUT  /api/kyc/profile
  2. Identity:  NIN or BVN + date of birth         POST /api/kyc/identity   → Dojah lookup, WE compare name + DOB
  3. Selfie:    one live camera frame              POST /api/kyc/selfie     → Dojah liveness + face match vs the ID photo
  → Approved: in ONE transaction: status, check row, audit event, and a
    `payments.provision_account` job (M3 creates the salary account from it)
Dashboard: KYC card + "Salary account: being set up" + salary day
```

Every step is decided on the server. The browser only shows what `GET /api/kyc`
says (`status`, `nextStep`, `attemptsLeft`, `lastFailure`).

## 2. The state machine

| Status | Reached when | User sees |
|---|---|---|
| `not_started` | No profile yet | "Add your country and phone" |
| `in_progress` | Profile saved, or a step passed and the next is pending | The next step |
| `action_required` | A step failed with attempts left | The reason + "N attempts left" |
| `approved` | Identity **and** liveness **and** face match passed | "Verified" |
| `rejected` | 3 failed attempts at one step | "Contact support" |
| `pending_review` | (M5: admin review) | — |
| `reverification_required` | (M5: admin action) | — |

- **Pure domain functions** (`kyc/domain/case.go`): `SaveProfile`, `IdentityPassed/Failed`, `SelfiePassed/Failed`. They return a new case or `ErrWrongStep` / `ErrCaseClosed`. No database, no HTTP, so every edge is a unit test.
- **`NextStep()` is derived** from `identity_passed_at` / `selfie_passed_at`, so a passed step is never repeated and a reload resumes in the right place.
- `approved` and `rejected` are terminal in M2.
- **Interview line:** "The status column is a cache of facts; the facts are the timestamps and attempt counters. NextStep is computed from the facts, so it can't drift."

## 3. Who decides: provider authority, and failing closed

- **Dojah is the authority on the government record and the face.** We are the authority on **the rules**: our name/DOB comparison, our pass marks (liveness ≥ 50, face match ≥ 80 even if Dojah says "match" at 70), and our attempt limits.
- **Fail closed:** Dojah's response structs use pointer fields. If a field we need is missing (`entity` null, no `selfie_verification`, no `liveness`), that's `ErrProviderUnavailable`, **never a pass**. A zero value must never be read as "fine".
- **Whose fault is it?**
  - 400/404/422 **with Dojah's own JSON error body** (`{"error": "…"}`) = the user's input (ID not found, no face in the photo). **Counts** as an attempt.
- The same status with any other body (an HTML 404 because `DOJAH_BASE_URL` is wrong, a proxy page) is **our** problem. Otherwise one typo in config would permanently reject every user after 3 tries.
- A refusal from the **face-match** call doesn't count either. Liveness already found a face, so the refusal is about the ID record (e.g. no photo on file), which retaking the selfie can't fix.
  - 401/403/429/5xx, timeouts, unreadable JSON = **our** problem (credentials, quota, outage). Answer 503 `provider_unavailable`, **don't count** it, don't change the status, record an `error` check for the audit trail.
- **Never show the record:** on a mismatch we say "your name doesn't match", not what the record says. Otherwise anyone could look up a stranger's name and birthday by typing their NIN.

## 4. Liveness vs face match (two different questions)

- **Liveness:** "Is this a real, present person, not a printed photo or a screen?"
- **Face match:** "Is it the *same* person as the photo on this ID?"
- You need **both**. Liveness alone: a real person, but maybe not the ID owner. Face match alone: could be a photo of the ID owner held up to the camera.

**Passive vs active liveness:**
- **Passive** (ours): one frame; the provider's model looks for depth, texture, moiré, screen glare.
- **Active:** the user follows prompts (turn your head, blink).
- **Why our own head-turn prompts in the browser would be theatre:** the browser is attacker-controlled. If *our* JavaScript decides "they turned their head", an attacker just sends the "passed" request, or replays a recorded video. Active liveness only adds security when the **provider** issues the challenge and verifies the motion (Dojah's hosted widget does that). It's the future drop-in adapter behind the same `SelfieChecker` port.
- **Camera only, no file upload:** a small extra hurdle against submitting a saved photo; the provider's liveness check is the real control.

## 5. Testing against a sandbox that always says yes

- The Dojah sandbox returns **canned** answers: liveness 98 for any image, face match 99.9 for any image, BVN fields all `true`.
- So **failure paths are proved with stubs/fakes in tests** (`stubIdentity`, `stubSelfie`, the `fake.Provider`, `httptest` servers that return missing fields or 401s).
- **The live demo** shows the happy path, plus a *real* "Action required": our NIN comparison genuinely fails for a user whose registered name isn't John Musa.
- **Opt-in contract test** (`go test -tags sandbox`, never in CI) runs the real adapter against the real sandbox. It confirmed the BVN selfie field the spike couldn't.
- **Demo identity:** register as John Musa, NIN `70123456789`, DOB `1982-01-01`.

## 6. PII minimisation: what we never store

| Data | Stored? | Why |
|---|---|---|
| Full ID number | **No**, only `id_last4` for masking (`*******6789`) | A leaked DB shouldn't hand out national ID numbers |
| Date of birth | **No** | Only needed for the one comparison |
| Selfie / ID photo | **No**, checked then discarded | Biometrics are the most sensitive data there is |
| Provider's full record | **No** | We only keep pass/fail flags and scores |
| Phone | Yes, E.164 (`+2348031234567`), masked in the API | Needed for alerts |

- `kyc_checks` is **append-only** (a trigger rejects UPDATE/DELETE): outcome, reason, scores. No personal data.
- Provider response bodies are never logged; errors never include the key.
- The full ID number isn't even sent back to the browser, so the selfie step keeps what the user typed (and asks again after a reload).

## 6b. Tying the evidence together: the ID fingerprint (found in the security audit)

- **The hole:** the selfie step used to check only that the ID had the same *type and last 4 digits* as the one that passed. Attack: pass identity with a victim's NIN, name and date of birth (leaked data), then pass the selfie with *your own* NIN ending in the same 4 digits. Your face matches your own ID photo, and the account is approved in the victim's name. That's a mule account in M3.
- **The fix:** when identity passes we store a **fingerprint** of the full number: `HMAC-SHA256(ID_HASH_KEY, "nin:70123456789")`. The selfie step recomputes it and compares in constant time. Different number, different fingerprint: refused before Dojah is called.
- **Why HMAC and not a plain hash:** there are only 10^11 possible NINs, so a plain SHA-256 could be reversed by hashing every number. With a secret key, someone holding the database can't.
- **One ID, one account:** a unique index on the fingerprint. A second account using the same ID fails with `id_in_use` (counted as an attempt, no Dojah call). A simultaneous race is stopped by the index itself.
- **Per-user cap on provider calls:** 10 per hour, 20 per day, counted from `kyc_checks` (errors included, and recorded even if the client hangs up), because each call is a paid lookup and provider errors don't use attempts.

## 7. Attempts and `SELECT … FOR UPDATE`

- **The race:** two tabs submit a wrong DOB at the same moment. Both read `attempts = 2`, both write `3`… or both read `0`, both write `1`, and the user gets extra tries.
- **The fix:** inside a transaction, `GetCaseForUpdate` locks the user's `kyc_cases` row with `SELECT … FOR UPDATE NOWAIT`. If a second submission arrives while the first is still with Dojah, it **fails at once** (Postgres error `55P03`) and gets 409 `verification_in_progress`. It costs no attempt and no Dojah call.
- **Why NOWAIT, not plain FOR UPDATE (found in the final review):** with plain `FOR UPDATE`, the second request *queues*, and it holds a pooled DB connection the whole time. The pool is tiny on Render's free plan (about 4). One user double-tapping during a Dojah slowdown, or a few users retrying, could take every connection. Then even login hangs, because every API request needs the DB to check the session. NOWAIT means at most one connection per user is ever tied up.
- **One overall deadline:** each submission's provider work runs under `ProviderTimeout` (20 s). The selfie makes two Dojah calls, each with a 15 s client timeout, so without this the lock could be held for 30 s, which equals the server's write timeout.
- **Proved by tests:** with NOWAIT removed, the "second submit is refused" test fails. With the lock removed entirely, both requests count an attempt and it fails too.
- **Why lock the row and not the whole table:** only one user's attempts can conflict with each other. Other users' verifications run in parallel.
- **Validation happens before the lock and before Dojah**, so a typo (bad date, 10-digit NIN) is a 400 that costs no attempt and no API call.

## 8. The eligibility gate (FR-06)

- **One function decides:** `kycapp.CheckEligibility(user, action)`. In M2: allowed iff approved; otherwise a reason and `nextStep`.
- **One middleware enforces:** `kycHTTP.RequireEligible(action)` wraps every money route (from M3). An unapproved customer gets 403 `{"error":"kyc_required","nextStep":"identity"}` even with `curl`.
- **The UI is a convenience, the server is the protection.** Hiding a button doesn't stop a direct API call.
- **Approval is necessary, not sufficient:** M3/M4 add balance and limit checks *after* this gate.
- Configuration (salary day, drafting rules) is allowed before approval; moving money isn't.

## 9. Approval → salary account (the outbox again)

- On approval, the same transaction that sets `approved` also inserts a `payments.provision_account` job `{"userId": …}`.
- **Either both happen or neither does.** No approved user without a job; no job for a user who isn't approved.
- No worker handles that kind until M3, so it waits safely as `pending` (the worker only claims kinds it knows).
- `kyc` doesn't import `payments`: the kind string is repeated, and a test pins the two constants together.

## 10. Salary day and month-end clamping

- The user picks a day 1–31. If the month is shorter (31 → February), we expect it on **the last day of that month**.
- Computed in **Africa/Lagos** time, not the server's (Render runs UTC). `time/tzdata` is embedded so the binary doesn't depend on the OS time zone files.
- If this month's date has passed, the next expected date is next month's.
- The browser formats `2026-12-31` as a calendar date in UTC so a viewer in, say, California doesn't see the 30th.
- It's an **estimate** for display and reminders. Real salary arrival is the webhook (M3), not this date.

## 11. HTTP details worth knowing

- **Errors:** validation 400 with `fields`; wrong step 409 `wrong_step`; finished case 409 `kyc_closed`; Dojah down 503 `provider_unavailable`; anything else is logged and becomes a plain 500.
- **Selfie body checks before any provider call:** valid base64, ≤ 700 KB decoded, starts with the JPEG bytes `FF D8 FF`. 700 KB was chosen so its base64 (~933 KB) still fits the 1 MiB body limit and gets a friendly field error instead of a bare 413.
- **chi gotcha:** `Mount` uses `api.Group(...)`, never `api.Use(...)`. chi panics if middleware is added after routes, and identity's routes are already on `api`.
- **Production refuses to start without Dojah keys**, so it can never silently use the fake provider.
- **CSP stays strict:** no inline `style={...}` in React (it would be blocked), one external script in the build.

## 12. Known limits (say these before the interviewer does)

- Passive liveness only; active liveness is the hosted-widget adapter, not built.
- Only Nigeria is wired; other countries are shown as "coming soon".
- `pending_review` and `reverification_required` exist but nothing reaches them until admin tools (M5).
- No support flow after `rejected` beyond a message.
- The row lock is held during the Dojah call (up to 20 s). A second submission from the same user meanwhile gets 409 "already running" instead of waiting.
- KYC calls are capped per user (10/hour, 20/day) but not per IP: someone creating many accounts gets 10 calls each. Sign-up throttling and one-ID-one-account limit the damage.
- `name_mismatch` vs `dob_mismatch` tells a prober which part matched. Kept for honest users' sake (decision pending); the per-user cap and 3 attempts bound it.
- A selfie bigger than about 768 KB gets a generic 413 instead of "photo too large". Camera captures are about 50 KB, so a real user never hits it.
- The sandbox can't prove failure paths live; they're proved by tests.
- The salary account isn't created until M3 (the job waits).

## Likely interview questions

1. Why don't you store the date of birth or the full ID number? How do you show "*******6789" then?
2. What's the difference between liveness and face matching? Why do you need both?
3. Why not build head-turn prompts yourself?
4. What happens if Dojah times out halfway through someone's verification?
5. How do you stop two simultaneous requests from getting a user extra attempts?
6. The sandbox always passes. How do you know your failure handling works?
7. What stops an unverified user calling the transfer API directly?
8. Why is the provisioning job created in the same transaction as the approval?
9. Someone sets their salary day to the 31st. When do you expect it in February? In which time zone?
10. A Dojah response comes back 200 but without the `entity` field. What does your code do, and why?

## Quiz results

**Paused at 1.5/2 (2026-12-08)** so the user could put the remaining time into building before the deadline. The other 8 questions will be done after submission.

- **Q1 (½):** why we don't store the DOB or the full NIN. Correct that we don't need them. Corrected: we compare against the *one* chosen ID (not NIN against BVN), the real reason is breach risk and NDPA data minimisation, `id_last4` is only for display, and the HMAC fingerprint shows two submissions used the same ID.
- **Q2 (1):** liveness vs face match. Correct on both attacks. Tightened: liveness is anti-spoofing (photo, screen, mask, injected video); ours is *passive* liveness on one still frame (active liveness, blink or turn, is the stronger next step); liveness, not face match, is what stops the replayed video.
- **Still to do:** Q3 (why `FOR UPDATE NOWAIT`), then Q4–Q10.
