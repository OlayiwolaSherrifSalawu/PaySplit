# M2 Design: Onboarding, KYC, Eligibility and Salary Day

**Status:** approved in conversation on 2026-12-08 (this doc writes it down).
**Parent spec:** `2026-12-07-paysplit-design.md`.
**PRD:** FR-03, FR-04, FR-05, FR-06, FR-07 (the trigger only) and FR-08.

## Why

PaySplit moves salaries, so before money can move we must know each user is a real person who owns the identity they claim. That is a regulatory need, and the brief grades it. The interview will probe *who decides* a user is verified, so the provider's result must be authoritative. The browser never decides.

**Success:**
- A verified-email customer completes profile → BVN or NIN → selfie and reaches **Approved**, using the Dojah sandbox on the live site.
- Every failure path (mismatch, not live, face mismatch, provider down, too many attempts) is proved by tests.
- Money actions have one backend gate, ready for M3/M4 to use.

**Time box:** about half a day. The deadline is Dec 10–12, and M3–M6 still follow.

## Goals

1. **Profile (FR-03):** country and phone, both required. The phone is validated for the country and saved.
2. **Identity (FR-04), Nigeria:** the user chooses BVN **or** NIN and enters the 11-digit number plus a date of birth. It must match the **name they registered with** and that date of birth.
3. **Selfie (FR-04):** a camera-only capture, sent to the server. Dojah runs **passive liveness** and **face match** against the ID photo.
4. **Status (FR-05):** the PRD's seven statuses, the next step for each, the masked ID and resumable steps.
5. **Eligibility (FR-06):** one backend function plus middleware that M3/M4 put on every money route.
6. **Salary account trigger (FR-07):** approval queues a "provision salary account" job in the same transaction. M3 adds the handler.
7. **Salary day (FR-08):** day 1–31, editable, with the next expected date clamped to the month's last day.

## Non-goals

- International identity flows: the country config has room for them, but only Nigeria is enabled.
- Active "turn your head" liveness. Rejected: see Approaches.
- Admin review of KYC (Pending review and Re-verification required): that's M5.
- Actually creating the virtual account: that's M3, once the payments provider is decided.
- Verification-code (OTP) steps: our Dojah process doesn't need one. The PRD says "where required".
- An age rule: the PRD doesn't specify one.

## Anti-goals (would be a failure even if it "works")

- The browser deciding anything: a status, a match or a liveness result.
- Storing the selfie, the ID photo, the provider's full record, the full ID number or the date of birth.
- Showing a user what the government record says when their input mismatches (that would leak someone else's data).
- A Dojah outage or timeout counting as a failed attempt, or ever producing Approved.
- A user stuck because a step had to be repeated after it already passed.

## Constraints learned in the M2 spike (2026-12-08)

- **The Dojah sandbox returns canned answers.**
  - Liveness gives `liveness_check: true, liveness_probability: 98` for any image, even a non-face.
  - NIN + selfie gives `selfie_verification: {match: true, confidence_value: 99.9}` for any image.
  - BVN validate gives every field `status: true` whatever name or date of birth is sent.
  - So failure paths are proved with a **fake provider in tests**. The live demo shows the happy path, plus a real "Action required", because *our* NIN comparison can genuinely fail.
- **The sandbox identities differ between endpoints.**
  - NIN lookup returns John Musa, 1982-01-01.
  - NIN + selfie returns John Doe, 1993-05-06.
  - BVN + selfie returns Joshua Isaac, 28-Jun-2000.
  - **Rule:** the name and date of birth comparison happens **only at the identity step**. The selfie step uses only the liveness and face-match results.
- **Date formats differ:** `1982-01-01` vs `28-Jun-2000`. The adapter normalises both to a date.
- **Demo identity:** register as **John Musa**, then use NIN `70123456789` with date of birth `1982-01-01`.
- **Auth:** the headers are `AppId` and `Authorization: <secret>` (no "Bearer"). The base URL is `https://sandbox.dojah.io`. These are already proven in M0.

## Approaches considered

**Identity matching:**
- **A. Match registered name and date of birth (chosen).** This is real KYC and stops someone using another person's ID.
- **B. Any valid ID passes.** Rejected: anyone could verify with someone else's number.

**Selfie and liveness:**
1. **We capture, Dojah checks (chosen).** The browser takes one camera frame, and our server calls Dojah's liveness and face-match APIs. We own and can explain the whole flow, and it's testable with a fake.
2. **Dojah's hosted widget.** It does active liveness, which is stronger, but needs webhooks and dashboard setup, its sandbox behaviour is unknown, and it's a black box. Kept as a **future drop-in adapter** behind the same port.
3. **Liveness only, no face match.** Rejected: it doesn't tie the selfie to the ID.
4. **Our own head-turn prompts.** Rejected: the browser is attacker-controlled. Without the provider verifying the motion, it's theatre.

## Design

### Bounded contexts

- **`kyc`** (new): onboarding profile, verification case, checks, statuses and eligibility.
- **`payments`** (new, thin in M2): the salary schedule (salary day), and the `payments.provision_account` job kind name. M3 grows it: virtual account, ledger, provider.
- Both follow the M1 layout (`domain/`, `app/`, `adapters/`) and the architecture test.

### Data (migration `00004_kyc.sql`)

**`kyc_cases`**, one row per user:

| Column | Type / default | Notes |
|---|---|---|
| `user_id` | PK, FK → users | |
| `country` | text | ISO-3166 alpha-2, e.g. `NG` |
| `phone` | text | E.164, e.g. `+2348031234567` |
| `status` | text | CHECK in the 7 statuses; default `not_started` |
| `id_type` | text | CHECK in (`bvn`, `nin`); NULL until chosen |
| `id_last4` | text | for masking only (`*******6789`); the full number is never stored |
| `identity_passed_at` | timestamptz | |
| `selfie_passed_at` | timestamptz | |
| `approved_at` | timestamptz | |
| `identity_attempts` | int | default 0 |
| `selfie_attempts` | int | default 0 |
| `last_failure` | text | e.g. `dob_mismatch`, `not_live`, `face_mismatch` |
| `created_at`, `updated_at` | timestamptz | |

**`kyc_checks`** is append-only: each provider call's outcome is kept for audit.
- **Columns:** `id`, `user_id`, `kind` (`identity` or `selfie`), `id_type`, `outcome` (`passed`, `failed` or `error`), `reason`, `scores` (jsonb, e.g. `{"livenessProbability":98,"matchConfidence":99.9}`), `created_at`.
- **No personal data.**
- It reuses the M1 append-only trigger pattern.

**`salary_schedules`**: `user_id` (PK, FK), `day` (int, CHECK 1–31), `updated_at`.

### Statuses (domain state machine)

`not_started` → `in_progress` → (`action_required` ⇄ `in_progress`) → `approved`, or → `rejected`.

| Status | Reached when | Next step shown to the user |
|---|---|---|
| Not started | No profile yet | "Add your country and phone" |
| In progress | Profile saved, or a step passed and the next is pending | The next unfinished step |
| Action required | A failed identity or selfie attempt, with attempts left | Which part failed, plus "try again (N left)" |
| Approved | Identity **and** liveness **and** face match all passed | "You're verified" |
| Rejected | 3 failed identity attempts, or 3 failed selfie attempts | "Contact support" |
| Pending review | (M5: admin review) | "We're reviewing your details" |
| Re-verification required | (M5: admin action) | "Please verify again" |

- Transitions are a **pure domain function**, `(case, event) → case`, with unit tests for every edge.
- Approved and Rejected are terminal in M2.
- **Resume:** the next step is derived from the `*_passed_at` columns, so a passed step is never repeated.
- **Changing ID type after identity passed:** not allowed in M2 (case closed for that step).

### Matching rules (domain, pure, unit-tested)

- **Names:** lowercase, trim, collapse spaces. A first **and** last name match passes. A first/last **swap** is accepted, because government records vary in order. Middle names are ignored.
- **Date of birth:** must be exactly equal.
- **NIN:** the adapter fetches the record, and the domain compares.
- **BVN:** Dojah compares (BVN validate returns per-field `status`), and the adapter reports those flags.
- **Either way the port returns** `IdentityResult{Found, FirstNameMatch, LastNameMatch, DOBMatch}`.
- **Failure reasons** shown to the user are only `not_found`, `name_mismatch` or `dob_mismatch`. The record's values are never shown.

### Ports (`kyc/app`)

```go
type IdentityVerifier interface {
    VerifyIdentity(ctx, idType IDType, number string, first, last string, dob time.Time) (IdentityResult, error)
}
type SelfieChecker interface {
    CheckSelfie(ctx, idType IDType, number string, jpeg []byte) (SelfieResult, error) // Live, LivenessProbability, FaceMatch, MatchConfidence
}
```

- **The ID number is needed again at the selfie step**, for face match, but it isn't stored.
- **Decision:** the selfie request body carries the ID number again. The frontend keeps it in memory between steps, and if the page is reloaded it asks for the number again; the date of birth isn't needed. The server checks that the number's last 4 digits and type equal the passed identity step. Otherwise it returns 400.
- **Pass rules:** `Live && LivenessProbability >= 50 && FaceMatch && MatchConfidence >= 80`. Dojah's docs disagree on the face-match threshold, so 80 is our call.
- **Errors:** a provider timeout, 5xx or unparseable response is an `error`. It's logged as a check with outcome `error`, the status is unchanged, attempts aren't counted, and the user gets 503 "Verification service is busy, please try again".

### Adapters

- **`kyc/adapters/dojah`:** the HTTP client.
  - A 15 s timeout, using the auth headers above.
  - Response bodies are never logged (they contain personal data).
  - Errors never include the key.
  - Tested against `httptest.Server` with the spike's real response shapes.
- **`kyc/adapters/fake`:** deterministic, used in development without keys and in tests.
  - It returns John Musa / 1982-01-01 for any ID, and the selfie passes.
  - Tests use a programmable stub instead.
- **`kyc/adapters/postgres`:** the store, using the sqlc queries.
- **`kyc/adapters/http`:** the handlers.
- **Config:**
  - Production **requires** `DOJAH_APP_ID` and `DOJAH_SECRET_KEY` (fail fast, like Brevo); `DOJAH_BASE_URL` defaults to the sandbox.
  - In development, missing keys mean the fake provider is used, with a startup log line saying so.

### Use cases and API

Every route needs a signed-in **customer**: `RequireRole(customer)`; customers are email-verified by construction.

| Route | Use case | Notes |
|---|---|---|
| `GET /api/kyc` | `Status` | `{status, nextStep, country, phoneMasked, idType, idMasked, attemptsLeft, lastFailure}` |
| `PUT /api/kyc/profile` | `SaveProfile` | `{country, phone}`; validation errors per field; allowed until Approved |
| `POST /api/kyc/identity` | `SubmitIdentity` | `{idType, number, dob}`; 11 digits; profile must exist |
| `POST /api/kyc/selfie` | `SubmitSelfie` | `{idType, number, image}`; base64 JPEG ≤ 700 KB decoded; identity must have passed |
| `GET /api/salary-schedule` / `PUT` | `payments` app | `{day}` → `{day, nextExpectedDate}` |

- **Row creation is lazy:** `GET /api/kyc` reports `not_started` when no row exists, and `SaveProfile` upserts the row.
- **Concurrency:** identity and selfie run in one transaction that does `SELECT … FOR UPDATE` on the user's `kyc_cases` row, then calls the provider while holding it. This is bounded by the 15 s timeout. Two parallel submissions therefore can't both use the same attempt.
- **On Approved, in the same transaction:**
  - Set `approved_at`.
  - Enqueue a `payments.provision_account` job with payload `{userId}`.
  - Write an audit event `kyc.approved`.
- **Audit events:**
  - `kyc.profile_saved`
  - `kyc.identity_passed` / `kyc.identity_failed`
  - `kyc.selfie_passed` / `kyc.selfie_failed`
  - `kyc.approved`
  - `kyc.rejected`
- **Body limit:** the existing 1 MiB JSON limit holds, because the camera sends a ≤ 640 px JPEG (about 80–150 KB, about 200 KB as base64).

### Eligibility (FR-06)

- `kyc/app.CheckEligibility(ctx, userID, action) (Decision{Allowed bool, Reason, NextStep string}, error)`
- **Actions:** `activate_rule`, `run_split`, `transfer_out`, `wallet_to_salary` and `receive_salary`.
- **In M2:** allowed iff the status is Approved. M3/M4 add balance and limit checks *after* this, because KYC approval alone never bypasses them.
- `kyc/adapters/http.RequireEligible(action)` middleware → **403** `{error: "kyc_required", message, nextStep}`.
- M2 tests it on a test-only route. M3/M4 mount it on real routes.

### Salary day (FR-08)

- `payments/domain.NextExpectedDate(day int, today civil date, loc) date`:
  - The next date ≥ today on day `day`, clamped to the last day of that month.
  - **Unit tests:** 31 → 30 Apr; 31 → 28 Feb 2027; 29 → 29 Feb 2028; 30 → 29 Feb 2028; "today is the day" → today.
- **Time zone:** `Africa/Lagos`.
- The dashboard shows "Next expected salary: Thu 31 Dec 2026 (estimate)". It's an estimate, and nothing is triggered by the date (that's M4's rule).

### Frontend

**`/onboarding`** is a guided stepper that resumes at the server's `nextStep`:

```
[1 Profile] ── [2 Verify ID] ── [3 Selfie] ── Done
 Country ▾ (Nigeria)   ( ) BVN  ( ) NIN      ┌───────────┐
 Phone [0803…]         Number [___________]  │  camera   │  [Take photo]
                       Date of birth [____]  └───────────┘  [Retake] [Submit]
```

**Selfie page:**
- Clear instructions before starting.
- `getUserMedia({video: {facingMode: "user"}})` → `<video>` → canvas at 640 px → `toBlob('image/jpeg', 0.85)` → base64.
- **Camera denied or missing:** explain how to allow it, with a retry button. There's **no file-upload fallback** (an upload is the easiest way to cheat).
- The image lives only in memory and is discarded after submit.

**Dashboard:**
- A KYC card: the status badge, the next step button and the masked ID.
- The "Salary account: being set up" card after approval.
- The salary day form and the next expected date.
- The "Finish setting up your account" prompt from M1 links to `/onboarding`.

**Restricted features** (later milestones) show the backend's `nextStep` message.

## What I decided (builder's calls, flag if wrong)

- 3 attempts per step, then Rejected.
- Pass marks: face match ≥ 80, liveness ≥ 50.
- Name rules: swap allowed, middle name ignored.
- Date of birth isn't stored.
- No file upload for the selfie.
- The ID number is re-sent at the selfie step rather than stored.
- `payments` context created now, thin.
- Provider errors don't use up attempts.
- KYC rows are created lazily when the profile is first saved.
- `Africa/Lagos` for dates.
- Pending review and Re-verification required are defined but unreachable until M5.

## Left to the builder

- Exact component structure and copy, within the M1 UI kit.
- sqlc query shapes.
- Dojah adapter response struct layout (follow the spike logs).
- The country config's shape. It must allow adding a country without code changes to the flow, but only `NG` rows exist.

## Testing

- **Domain unit tests:** transitions, matching rules, phone validation, masking, the salary date.
- **App integration tests** (real Postgres, stub providers, fake clock), covering every row of the status table:
  - Passes on the first try.
  - Name mismatch, then a retry passes.
  - 3 failures, then Rejected.
  - Provider error doesn't count as an attempt.
  - Selfie before identity is refused.
  - Selfie with a different ID number is refused.
  - Approval enqueues exactly one provision job.
  - Two parallel identity submits use one attempt each, serialised.
- **HTTP tests:** auth required, an admin can't use customer KYC routes, the eligibility 403 shape, body validation.
- **Dojah adapter tests:** against recorded response shapes, including both date formats.
- **Web tests:** the stepper resumes at `nextStep`, field errors, camera-denied message (mock `getUserMedia`).
- **Live:** the John Musa demo on Render with the Dojah sandbox, plus one deliberate mismatch (register as someone else) showing "Action required".
