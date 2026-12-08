# M4 design: split rules, the split engine and money out

**Status:** scope given to the user on 2026-12-08. They answered "done, turned off OTP for transfers in Monnify" and asked to start. Payouts are real Monnify sandbox disbursements. If the sandbox still requires OTP, a `PAYOUTS_SIMULATED` flag sends ourselves a signed disbursement webhook instead, through the same path, the way M3's pay-in works.

## Why

FR-14 to FR-20 are the product itself: salary arrives and gets split by the customer's rules, automatically or on demand, into wallets (internal) and beneficiaries (real bank transfers). The brief grades this on correctness:
- never allocate the same money twice;
- never pay a rule partially;
- never lose track of a transfer that failed.

## Goals

1. **Split rules (FR-14/15/16/17):**
   - Destination: an active wallet *or* an active beneficiary of the customer, with **one rule per destination** (unique index).
   - Amount: **fixed** (naira → kobo) or **percent** (up to 2 decimals → basis points, 1 to 10000).
   - Priority 1–999, with ties broken by `created_at`, then `id`.
   - Status: `draft`, `active` or `paused`. **Activating needs KYC** (`activate_rule`). Creating, editing, pausing and deleting don't.
   - Deleting is soft (`deleted_at`), so history keeps its labels.
2. **The split function (FR-15/19):** a pure `domain.Plan(base, available, rules)`.
   - Rules are taken in order. `requested` is the fixed amount, or `base × bps / 10000` rounded down (computed with big.Int so it can't overflow).
   - If `0 < requested ≤ available`, the rule is allocated. Otherwise it's **skipped**: `insufficient_funds`, or `nothing_to_allocate` when requested is 0.
   - The leftover stays in the salary account.
3. **Automatic split (FR-18):**
   - `payments.receive` enqueues `splitting.auto_split {salaryPaymentId, userId, amountKobo}` in the same transaction.
   - The handler inserts the execution with `UNIQUE(salary_payment_id) WHERE trigger = 'auto'`, so a re-run is a no-op.
   - base = that payment's amount. available = the salary balance at that moment.
4. **Run Now (FR-18) with preview:**
   - `GET /api/splits/preview` returns the plan for base = available = the current salary balance.
   - `POST /api/splits/run` executes it. Needs KYC (`run_split`).
5. **Execution:** one transaction per run.
   - **Lock** the customer's salary ledger account row (`FOR UPDATE`). Auto splits, Run Now and wallet withdrawals for the same customer are serialised by this lock, so the balance read under it can't be spent twice.
   - **Wallet line:** entry `salary −x, wallet +x` (`split:<exec>:<rule>`).
   - **Beneficiary line:** entry `salary −x, transfers_in_flight +x` (`transfer-out:<transfer>`). Then insert a `transfers` row (pending, with a unique reference) and enqueue `payments.send_transfer`.
   - A destination that is archived or missing → `skipped_destination_unavailable`.
   - Insert the execution and its lines, and queue a split summary email (FR-24).
6. **Money out (payments context):**
   - `send_transfer` calls Monnify `POST /api/v2/disbursements/single` with **our reference** and the beneficiary's name (Monnify requires it).
   - "Reference already exists" (D05) → check the status instead.
   - Unknown or network error → return the error so the job retries. The retry hits D05 and checks status, so **nothing is ever sent twice**.
7. **Transfer outcome:** status moves only forward: `pending → success | failed`, and `success → reversed`.
   - **success:** `in_flight −x, external_payouts +x`.
   - **failed:** `in_flight −x, salary +x` (reversal). Queue a "transfer failed" email.
   - **reversed:** `external_payouts −x, salary +x`.
   - Each is one entry with a unique reference, applied under the transfer row's lock, so a late or duplicate webhook can't apply twice or go backwards.
   - Sources: (a) Monnify's disbursement webhooks on the existing `/api/webhooks/monnify` (`SUCCESSFUL_DISBURSEMENT`, `FAILED_DISBURSEMENT`, `REVERSED_DISBURSEMENT`), with the amount checked against our record; (b) **reconciliation**: `payments.check_transfer` polls the status by reference with growing delays (30 s, then doubling, up to 1 h, for 24 h).
8. **Wallet → salary (FR-11):** `POST /api/wallets/{id}/withdraw {amount}`, needs KYC (`wallet_to_salary`). It locks the salary account, then the wallet, in the same order as a split, so the two can't deadlock. If `amount ≤ wallet balance`, entry `wallet −x, salary +x`.
9. **Split history (FR-20):** `GET /api/splits` returns the last 20 executions with their lines. A transfer line shows its live status. The overall status is derived when read:
   - all allocated (transfers done) → **Successful**
   - any transfer still pending → **Pending**
   - nothing allocated → **Failed**
   - otherwise → **Partially completed**
10. **Web:** a Split rules page (create, activate, pause, delete, priority), Run Now (preview → confirm), split history, and Withdraw to salary on wallets.

## Non-goals

- Manually retrying a failed transfer. The money is already back in salary, so the next Run Now pays it.
- Passing provider fees to customers: PaySplit absorbs Monnify's ₦35 per transfer; it isn't recorded in the ledger. Noted as a limit.
- Rule templates; editing a rule's destination (delete and re-create instead).

## Ledger changes

- New system accounts `transfers_in_flight` and `external_payouts` (migration).
- Every movement stays one balanced entry.

## Known limits

- Fees aren't in the ledger.
- Reconciliation gives up after 24 h. The transfer stays pending and needs a person.
- In `PAYOUTS_SIMULATED` mode nothing leaves Monnify; the README says so.
