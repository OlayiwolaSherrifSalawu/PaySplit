# M0 Spike Findings: Provider Sandboxes

Spikes are small throwaway programs (`backend/cmd/spike/*`). We used them to learn how each provider really behaves before writing product code. This page records what we learned. Names, emails, account numbers and keys are redacted.

| Provider | Purpose | Result | Decision |
|---|---|---|---|
| Dojah | KYC (NIN, BVN, liveness) | ✅ NIN and BVN work in sandbox | Use in M2 |
| Brevo | Transactional email | ✅ Sent and delivered | Use in M1 |
| Paystack | Virtual accounts and transfers | ❌ Virtual accounts not enabled for this business | Shelved |
| Monnify | Virtual accounts and transfers | ⚠️ Accounts created, pay-in simulation blocked | On hold |
| Flutterwave | Virtual accounts and transfers | Not tested yet; looks promising | Decide in M3 |

---

## Dojah (KYC)

**Auth:** two headers, `AppId: <app id>` and `Authorization: <secret key>`. The secret key starts with `test_sk_` and is sent **without** "Bearer".
- Gotcha: the dashboard shows a public key (`test_pk_`) right next to it. Using the public key returns 401.

**Base URL:** `https://sandbox.dojah.io`. Sandbox test identifiers: NIN `70123456789`, BVN `22222222222`.

| Call | Endpoint | Result |
|---|---|---|
| NIN lookup | `GET /api/v1/kyc/nin?nin=` | 200 |
| BVN full lookup | `GET /api/v1/kyc/bvn/full?bvn=` | 200 |
| BVN validate | `GET /api/v1/kyc/bvn?bvn=&first_name=&last_name=&dob=` | 200 |
| Liveness | `POST /api/v1/ml/liveness` (base64 image) | Not run yet; needs a selfie |

**Response shape:** everything is under `entity`: `first_name`, `last_name`, `date_of_birth`, phone, and a base64 photo.
- BVN validate returns a **per-field** match: each of `first_name`, `last_name` and `dob` has a `status` (true/false) and a `confidence_value`.

**Decisions for M2:**
- Use **BVN validate** (match the name and date of birth the user typed) rather than full lookup. Dojah no longer sells BVN full lookup to new customers, even though it works in sandbox.
- Onboarding must therefore **collect name and DOB before** the BVN check.
- Store only the outcome and the match fields. Never store the photo, and mask the ID number (show only `*******6789`).
- Dojah's result is authoritative. Our KYC state machine only moves to `approved` from a successful provider response, never from client input.

## Brevo (email)

- `POST https://api.brevo.com/v3/smtp/email` with header `api-key`. Returns **201** with a `messageId`, and the email arrived.
- **Gotchas:**
  1. The sender address must be verified in Brevo first.
  2. Brevo's "Authorised IPs" setting rejected the call from a new IP (401, "unrecognised IP"). Turned off for development. The Render server's IP also changes, so it stays off.
- Free tier: 300 emails a day, which is plenty for the demo.
- **Decision for M1:** verification and password-reset emails go through Brevo. They are sent from an **outbox table** plus a worker, so a Brevo outage never fails a signup request.

## Paystack (payments): shelved

- `POST /dedicated_account` returned **403 `feature_unavailable`**: "Dedicated NUBAN is not available for your business". Paystack enables virtual accounts per business on request, even in test mode.
- Test-mode transfer recipients are validated against real bank accounts, and none of the 300 listed banks is a test bank. That makes payout testing awkward.
- **Decision:** shelved. The spike code stays as a reference.

## Monnify (payments): on hold

| Call | Endpoint | Result |
|---|---|---|
| Login | `POST /api/v1/auth/login`, Basic base64(apiKey:secretKey) | 200; token lasts about 1 hour |
| Reserve account | `POST /api/v2/bank-transfer/reserved-accounts` | 200; ACTIVE, 2 banks |
| Get account | `GET /api/v2/bank-transfer/reserved-accounts/{ref}` | 200 |

- A reserved account **requires a BVN or NIN**, so in PaySplit it can only be created **after KYC**. That suits the eligibility rule anyway.
- Oddity: the returned account name was truncated. Check this if we come back to Monnify.
- **Blocker:** the only way to fake a pay-in is the web simulator (websim.sdk.monnify.com). Cloudflare blocks it on both Wi-Fi and mobile hotspot, and there is no documented API for it.
- Even if the simulator worked, it is a manual page. The admin pay-in (FR-32) needs our **backend** to trigger the sandbox payment.

## Flutterwave: candidate for M3

These points are from the docs only; nothing has been run yet.
- **Payout subaccounts:** each user gets a subaccount with its own static virtual account.
- **Simulated funding by API:** in test mode, `POST /v3/payout-subaccounts/:ref/fund-account` funds a subaccount. This fits FR-32's admin pay-in directly.
- **Funding webhook:** switched on in dashboard webhook settings.
- **Transfers:** accept an `X-Scenario-Key` header to force success, failure or reversal, which lets us test failed payouts properly.
- To do in M3: a spike to confirm the funding webhook payload and how webhooks are signed.

## Webhooks: what is already proven

- A local receiver (`spike/webhook`) behind a `cloudflared` quick tunnel lets a provider reach a laptop.
- Signatures are checked over the **raw body bytes**, before any JSON parsing: hex HMAC-SHA512 with the provider secret.
- The comparison uses `hmac.Equal`, which takes constant time. A normal byte comparison stops at the first wrong byte, so response timings would leak how much of a guessed signature is correct.
- The product endpoint will return **401** on a bad signature, deduplicate on `(provider, event_id)`, and respond quickly. Slow work goes to the job queue, because providers retry on timeouts.

## Money at the provider boundary

- PaySplit stores **int64 kobo**. Monnify and Flutterwave take **naira decimals**.
- Conversion uses integer math only: `fmt.Sprintf("%d.%02d", kobo/100, kobo%100)`, sent as `json.Number`, so no float64 is ever involved.
- Checked: 100050 → `1000.50`, 5 → `0.05`, -250 → `-2.50`.

## Ruling

Payments are **deferred to M3**, when money first has to move. M1 (auth) and M2 (KYC) don't depend on the provider.
- Because of the DDD layout, the provider is just an adapter behind the `payments` ports (anti-corruption layer). Choosing it later costs nothing now.
- M2 says "provision the virtual account on KYC approval" against that port.
