# M4 notes: split rules, the split engine and money out

## What we built

| Piece | Where | One line |
|---|---|---|
| Split function | `splitting/domain/plan.go` | Pure: rules + money → what each rule gets. No database, fully unit tested. |
| Split rules | `splitting/app/rules.go`, migration 00010 | Fixed or %, priority, draft/active/paused, one rule per destination. |
| Split engine | `splitting/app/execute.go` + `adapters/postgres` | Auto split on salary, Run Now with preview, one transaction under a lock. |
| Money out | `payments/app/transfers.go`, `monnify/payouts.go` | Send, reconcile, settle forward-only, reverse on failure. |
| Wallet → salary | `destinations/app/wallets.go` (`Withdraw`) | Same lock order as a split, so the two can't overdraw or deadlock. |
| Screens | `web/src/pages/Splits.tsx`, `Wallets.tsx` | Rules, Run Now (preview → confirm), history, Move to salary. |

## 1. The split function (FR-15, FR-19)

`Plan(base, available, rules)`:

1. **Order:** priority (1 first), then the older rule, then the ID. The ID makes the order total, so it's never random.
2. **requested:** a fixed amount, or `base × bps / 10000` **rounded down**.
   - `bps` is basis points: 1 bp = 0.01%, so 12.5% = 1250.
   - The maths uses `big.Int`, because `base × 10000` can overflow int64.
   - Rounding down means the percentages can't add up to more than the base.
3. If `0 < requested ≤ available`, the rule is **allocated in full** and `available` goes down. Otherwise it's **skipped**, and a later, smaller rule can still fit.
4. **Never a partial payment:** the brief asks for it, and a rule that half-pays rent is worse than one that clearly didn't run.
5. **Leftover stays in salary.**

- **Base vs available:** for the automatic split, the base is *that salary payment* and available is the salary balance at that moment. For Run Now, both are the current balance.
- **Why pure?** Every money rule (order, rounding, skipping, the total never above available) is tested in microseconds with no setup. The database code only carries out the plan.

## 2. Running the rules: one transaction, one lock

```
BEGIN
  SELECT … FROM ledger_accounts WHERE id = <salary account> FOR UPDATE   -- 1. the lock
  balance = SUM(postings)                                                -- 2. what's really there
  rules   = active rules + whether each destination still exists
  plan    = Plan(base, balance, rules)
  INSERT split_executions …                                              -- 3. auto: unique per salary
  for each allocated line:
     wallet:      entry salary −x, wallet +x
     beneficiary: entry salary −x, transfers_in_flight +x
                  INSERT transfers (pending, our reference)
                  enqueue payments.send_transfer
  INSERT split_lines …; enqueue split summary email
COMMIT
```

- **Why lock the salary account row?** Run Now clicked twice, plus the automatic split, all at once. Without the lock, all three read ₦100,000 and each allocates ₦60,000.
  - With it, they queue. The second reads the balance *after* the first committed and skips what no longer fits.
  - `TestConcurrentRunsNeverOverAllocate` fires all three at once and checks exactly one ₦60,000 allocation.
- **Why not `SERIALIZABLE`?** It would also work, but it fails one transaction and makes it retry. A row lock just makes the second one wait. The lock is per customer, so customers never wait for each other.
- **Lock order is a rule:** salary account first, then the wallet or transfer row. Withdraw and archive follow it too. Two transactions taking locks in opposite orders is how deadlocks happen.
- **The automatic split runs once per salary:** `UNIQUE (salary_payment_id) WHERE trigger = 'auto'`.
  - The execution is inserted *before* any money moves, so a repeated job hits the index and stops.
  - Payments queues the job **in the same transaction** as the salary payment (the outbox), so a recorded salary is always split and a rolled-back one never is.
- **Preview takes no lock.** Run Now plans again under the lock, so a stale preview can only be out of date, never move too much.
- **A destination removed after the rule was made** → `skipped_destination_unavailable`, and its money stays available for later rules.
- **History status is derived when read**, so a transfer settling later updates it:
  - **pending:** a transfer is still in flight.
  - **failed:** nothing landed.
  - **partial:** something was skipped, or a transfer failed.
  - **successful:** otherwise.

## 3. Money out: transfers to beneficiaries

### Ledger path

```
split:     salary −x            transfers_in_flight +x     (money reserved)
success:   transfers_in_flight −x  external_payouts +x     (money left)
failure:   transfers_in_flight −x  salary +x               (money back)
reversal:  external_payouts −x     salary +x               (bank returned it)
```

`transfers_in_flight` is never "lost": every kobo in it belongs to a pending transfer, and each one ends in exactly one of those entries.

### Sending (`payments.send_transfer` job)

1. Monnify `POST /api/v2/disbursements/single` with **our reference** (`PS-…`, unique in `transfers`) and the beneficiary's name.
2. **Timeout or 5xx** → return the error, and the job queue retries with backoff.
3. The retry sends **the same reference**. Monnify answers **D05 "reference already exists"**, so we read the status instead.
   - That's why a retry can't pay twice: our reference is the idempotency key, and Monnify enforces it.
   - `TestSendTimeoutThenRetryPaysOnce`.
4. **400/422 refusal** (bad account, empty wallet) → final: no money left, so the transfer **fails** and the money returns to salary.
5. **Still pending** → schedule `payments.check_transfer`.

### Learning the outcome: two sources, one gate

- **Webhooks:** `SUCCESSFUL_DISBURSEMENT`, `FAILED_DISBURSEMENT` and `REVERSED_DISBURSEMENT` arrive on the same signed `/api/webhooks/monnify`.
- **Reconciliation:** `check_transfer` asks Monnify by our reference after 30 s, then doubling up to an hour, for 24 h. It's for lost webhooks.
- Both call **`settleTransfer`**:
  - It locks the transfer row (`FOR UPDATE`).
  - **The amount must match ours**. Otherwise `amount_mismatch`, logged, nothing done.
  - **The status only moves forward:**
    - `pending → success | failed`
    - `success → reversed`
    - anything else → `duplicate`, nothing done.
  - So a replayed SUCCESS, a FAILED arriving after SUCCESS, or the webhook and the check arriving together can't post twice or go backwards.
  - The entry references (`transfer-paid:<id>`…) are also unique, a second lock on the same door.

### The Monnify sandbox and `PAYOUTS_SIMULATED`

- **The sandbox wants an OTP for every transfer** (`PENDING_AUTHORIZATION`, `twoFaEnabled: true`), even after turning OTP off in the dashboard. A real sandbox transfer would sit pending forever.
- The opt-in contract test (`-tags sandbox`) **passes against the real sandbox**: accepted as pending, same reference → same status (D05), unknown reference → not found.
- **On Render, `PAYOUTS_SIMULATED=true`:** after "sending", we build a Monnify-shaped `SUCCESSFUL_DISBURSEMENT` webhook, **sign it with the Monnify secret**, and pass it through `HandleWebhook`. The same idea as M3's simulated pay-in.
  - The signature check, parsing, amount check, locking and ledger entries are all the real code.
  - **An amount ending in 13 kobo simulates a failure** (e.g. a ₦1,000.13 fixed rule), to demo the money coming back.
- **Production refuses to start** unless it has either `MONNIFY_WALLET_ACCOUNT` (real payouts) or an explicit `PAYOUTS_SIMULATED=true`. There is no silent fallback.

## 4. Wallet → salary (FR-11)

- `POST /api/wallets/{id}/withdraw {amount}`, which needs KYC.
- It locks the salary account, then the wallet row. It checks `amount ≤ wallet balance` under both locks, then posts `wallet −x, salary +x`.
- **Five ₦2,000 withdrawals at once from ₦5,000 → exactly two succeed** (`TestConcurrentWithdrawsCannotOverdraw`).
- **Race found while building this:** archiving a wallet only locked the wallet row, but splits pay wallets under the *salary* lock. So "check balance 0, archive" could interleave with "split pays the wallet", leaving money in an archived wallet. **Archive now takes the salary lock first.**

## 5. KYC on the server

| Action | Guard |
|---|---|
| Create, edit, pause, delete a rule | none (configuration) |
| **Activate a rule** | `activate_rule` |
| **Run Now** | `run_split` |
| **Withdraw** | `wallet_to_salary` |

- Activate and pause are **separate routes**, so the guard sits on the route and doesn't parse the body.
- An unverified `curl` gets **403 `kyc_required`** (HTTP test).
- The automatic split runs from a job, not a request. It only happens for salary that arrived, and only verified customers have a salary account.

## Likely interview questions

1. *Two Run Now clicks at once: what stops a double allocation?* A `FOR UPDATE` lock on the customer's salary ledger account row. The second waits, then plans with what's left. A test fires them together.
2. *The auto-split job runs twice?* The execution row is unique per salary payment and is inserted before any money moves, so the second run stops there.
3. *Your transfer request timed out. Did the money go?* We don't know, so we retry with the **same reference**. Monnify refuses a repeat (D05) and we read its status. We never send a second payout.
4. *A FAILED webhook arrives after SUCCESS?* The status is forward-only under a row lock. FAILED after SUCCESS isn't a valid move, so nothing happens. A real bank return is REVERSED, which is handled.
5. *A webhook is lost?* Reconciliation polls by our reference with backoff for 24 h, through the same settle function.
6. *33.33% of ₦100.01?* `10001 × 3333 / 10000` = 3333.33 → **3333 kobo**, rounded down. Allocations can't exceed the base.
7. *Why is a wallet a ledger account and not a bank account?* The money sits in our pooled Monnify balance. Wallets are labels on it, enforced by the ledger. Only beneficiaries are real bank transfers.
8. *Why simulate payouts in the demo?* The sandbox demands an OTP per transfer. We sign our own outcome webhook and run it through the real path. The contract test shows the real API calls work.

## Known limits (honest list)

- **Provider fees (₦35 per transfer) aren't in the ledger.** PaySplit absorbs them.
- **Reconciliation gives up after 24 h.** A transfer still pending then needs a person. It's logged.
- **A failed transfer isn't retried automatically.** The money is back in salary, so the next Run Now (or salary) pays it.
- **No idempotency key on Run Now or withdraw.** A double click is two operations, each correct on its own (the lock prevents over-allocation), but the second one also runs.
- **Each send attempt may queue its own status-check chain.** It's harmless, because settling is idempotent, but it's extra polling.
- **A 400/422 from Monnify is treated as "not sent".** If Monnify ever accepted a payout and still answered 4xx, reconciliation wouldn't catch it.
- **In simulated mode, nothing leaves Monnify.** The README says so.

## Quiz results

_(to be done after submission, together with the M2 and M3 quizzes)_
