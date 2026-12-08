# M4 Splits and Payouts: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** split rules, a pure split function, automatic split and Run Now, real Monnify payouts with reconciliation and reversals, wallet → salary, split history.

**Architecture:**
- **New `splitting` context:** rules, executions and lines. Its adapter posts to the ledger and creates transfer rows on the same transaction.
- **`payments` owns transfers:** sending, webhooks, reconciliation and settling, with forward-only status.
- **`destinations`** gains wallet withdraw.

**Spec:** `docs/superpowers/specs/2026-12-08-m4-splits-payouts-design.md`

## Global Constraints

- **Money:** int64 kobo only. Percentages are basis points (1 bp = 0.01%), rounded down. Every movement is one balanced ledger entry with a unique reference.
- **Locking order:** the customer's salary ledger account row first, then the wallet or transfer row. Never the reverse.
- **Our transfer reference** is sent to Monnify and is unique in `transfers`. A retry never creates a second payout.
- **Transfer status is forward-only:** `pending → success | failed`, `success → reversed`.
- **KYC:** activating a rule, Run Now and wallet withdraw are guarded by `RequireEligible`.
- **Tests:** `make -s test`. Shared DB: each test makes its own users.

## Review Focus

1. Run Now and the auto split at the same moment → total allocated ≤ the balance (the lock).
2. The auto-split job runs twice → one execution.
3. `send_transfer` retried after a timeout → Monnify D05 → status check, one payout.
4. A late SUCCESS webhook after FAILED (or two SUCCESS webhooks) → no second ledger entry.
5. Percent rounding: 33.33% of ₦100.01 → rounded down, and the lines never exceed available.

---

### Task 1: splitting domain

`backend/internal/splitting/domain/{plan.go, rule.go}` + tests.
- `ParsePercent(s string) (int64, error)`: `"12.5"` → 1250. Range 0.01–100, at most 2 decimals.
- `Rule{ID uuid.UUID; Priority int; CreatedAt time.Time; Kind AmountKind; AmountKobo, PercentBps int64}`.
- `Plan(base, available int64, rules []Rule) []Line`, where `Line{RuleID; Requested, Allocated int64; Outcome}`.
- **Tests:** priority order and ties; percent of base; skip, then a later smaller rule still fits; requested 0; rounding; sum of allocated ≤ available; the input slice isn't mutated.

### Task 2: ledger system accounts and delayed jobs

- **Migration 00009:** widen the `ledger_accounts.kind` check with `transfers_in_flight` and `external_payouts` (system), and seed both. Ledger kinds constants.
- `jobs.EnqueueAt(ctx, db, kind, payload, runAt)`.
- **Tests:** the new accounts exist and can be posted to; `EnqueueAt` jobs aren't claimed early.

### Task 3: split rules

- **Migration 00010:** `split_rules`, `split_executions`, `split_lines`, `transfers`.
- `splitting/{app, adapters/postgres}`: create, list, update (amount and priority), set status (`ErrDestinationUnavailable`), delete.
- **Tests:** one rule per destination (409); another customer's wallet → 404; bad amount or percent → 400; list order.

### Task 4: execution

- **App:**
  - `Preview(user)`, `RunNow(user)`: the manual trigger, base = available.
  - `HandleAutoSplit(payload)`.
- **Payments:** `receive` enqueues `splitting.auto_split`.
- The adapter locks the salary account, reads the balance, loads active rules with their destination state, posts entries, inserts the transfer rows and queues `payments.send_transfer`.
- **Tests:**
  - pay-in → wallet funded and a beneficiary transfer pending;
  - the job twice → one execution;
  - concurrent Run Now ×2 + auto → no over-allocation;
  - an archived destination is skipped;
  - preview matches run.

### Task 5: payouts

- **Monnify:**
  - `Disburse(ctx, Payout) (PayoutStatus, error)`: D05 → status.
  - `PayoutStatus(ctx, ref)`.
  - Webhook `ParseTransfer`.
- **Payments:**
  - `HandleSendTransfer`, `HandleCheckTransfer`;
  - `settleTransfer(ref, outcome, amount)`, forward-only, under the row lock;
  - `HandleWebhook` routes disbursement events;
  - a "transfer failed" email.
- **Fake payout provider:** success, failure, or stays pending.
- **Tests:**
  - success settles once (webhook replay);
  - failure reverses to salary and emails;
  - success → reversed;
  - FAILED arriving after SUCCESS is ignored;
  - an amount mismatch is ignored;
  - a send timeout then retry → one payout;
  - pending → a check job is queued.

### Task 6: wallet withdraw

`destinations` gets `Withdraw(user, walletID, amount)`.
- **Tests:** moves money; more than the balance → 400; another user → 404; concurrent withdraws can't overdraw.

### Task 7: HTTP and wiring

- **Routes:** `/split-rules` (GET, POST), `/split-rules/{id}` (PATCH, DELETE), `/split-rules/{id}/status`, `/splits` (GET), `/splits/preview`, `/splits/run`, `/wallets/{id}/withdraw`.
- KYC middleware where the spec says. The worker registers the new job kinds. `PAYOUTS_SIMULATED` config.
- **HTTP tests:** activating unverified → 403 `kyc_required`; run → 200 with lines.

### Task 8: web

- A Rules page, Run Now with preview, history on the dashboard or a page, withdraw on wallets.
- **Tests:** create a rule, preview, then run; activating when unverified shows the message; a history line status.

### Task 9: docs

- `M4-notes.md`, the build log, the env template, and the sandbox contract test for payouts.
