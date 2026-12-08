# M5 design: visibility, notifications and admin

**Status:** approved scope is "all three tiers". The build order (Tier 1 → 2 → 3) means that if time runs out, the least important work is what's left.
**PRD:** FR-20 to FR-33. **Builds on:** the M3 ledger, the M4 splits and transfers.

## Intent

Everything PaySplit already does with money has to become **visible**, for customers and for admins, and every number shown has to **come from the ledger**. The demo and the interview both rely on these screens.

- **Anti-goal:** a screen, statement or receipt that disagrees with the ledger. The PRD says "must reconcile" or "agree with authoritative records" in FR-21, FR-22, FR-23 and FR-27.

## Approaches (decided)

| Choice | Picked | Rejected, and why |
|---|---|---|
| Transaction list | **Read straight from the ledger at query time**: journal entries that touch the customer's salary or wallet accounts, joined to `transfers`, `split_lines` and the destinations for status and labels | A separate `transactions` table: a second record that can drift from the ledger, and every money writer would need changing |
| PDF | **Generated in Go** (`go-pdf/fpdf`) from the same query and totals as the CSV | Browser print-to-PDF: output depends on the browser, and there's no plain download link |
| Notifications | **One `notifications` table**, written by a `notify` job that is queued in the same transaction as the event. It holds the in-app entry, then delivers per channel according to the customer's preferences | Each context sending emails directly (today's approach): no in-app list, no preferences, and no single place to drop duplicates |

## Tier 1: what the demo and graders see

### T1. Transactions: the read model (FR-22, FR-23)

- **One row per journal entry** that touches the customer's accounts. Entries that only move between system accounts (`transfer_paid`) aren't rows of their own; they show up as that transfer's status.

| Entry kind | Type shown | Status |
|---|---|---|
| `salary_in` | Salary received | successful |
| `split` (to a wallet) | Wallet allocation | successful |
| `transfer_out` | Transfer to beneficiary | the `transfers.status`: pending, successful, failed or reversed |
| `transfer_failed` | Refund (transfer failed) | successful |
| `transfer_reversed` | Reversal (bank returned it) | successful |
| `wallet_withdraw` | Wallet to salary | successful |

- **Each row:** reference, description, type, the source and destination labels (from the split line's label snapshot, so a deleted destination keeps its name), date and time, amount, status, provider reference and fee (always ₦0 to the customer; the provider fee isn't recorded, which is a known limit).
- **Links:** a row links to its split run and rule where it has one.
- **Filters:** type, status, destination (one wallet or one beneficiary), date range, and a search on the reference or description.
- **Paging:** newest first, keyset paging on `(created_at, id)`.
- **API:**
  - `GET /api/transactions?type=&status=&walletId=&beneficiaryId=&from=&to=&q=&cursor=`
  - `GET /api/transactions/{entryId}`
- **Owner check:** a customer only ever sees entries that touch their own accounts. Anything else, including an ID that exists but isn't theirs, gives 404.
- **"Uncertain" is not "failed":** a pending transfer shows as "Processing", never "Failed" (FR-23).
- **Where the code lives:** the query sits in the **ledger** context, which owns `journal_entries` and `postings`. The labels and statuses are joined in through a small read query.
  - Builder's call: a `reporting` read package allowed by the architecture test, if a cross-context read is cleaner. Whichever is chosen goes in the notes, with the reason.

### T2. Receipt, statement CSV and statement PDF (FR-22, FR-23)

- **Receipt:**
  - Available for **successful** rows only, at `GET /api/transactions/{id}/receipt.pdf`.
  - Shows the reference, amount, date, source, destination and status.
  - The detail page also has a printable view.
- **Statement:** `GET /api/statements?from=&to=&format=csv|pdf`. It covers postings on the customer's accounts, one line per posting, with the account name, so a wallet allocation shows as salary −x and wallet +x.
  - Opening balance = the sum of postings before `from`.
  - Closing = opening + money in − money out.
  - Totals are computed from the same rows that are printed, and a test checks that they reconcile.
- **Money format in PDFs:** standard PDF fonts can't draw "₦", so PDFs use "NGN 1,234.56". The CSV uses plain numbers.
- **CSV safety:** cells are escaped against formula injection (a leading `= + - @` gets a `'` in front).

### T3. Dashboard (FR-21)

**Endpoint:** `GET /api/dashboard` returns:
- salary balance and account details, with a copy button for the details;
- **salary received this month** (labelled with the month);
- total allocated this month, counting **successful only** (wallet allocations plus successful transfers);
- total wallet balance;
- salary still unallocated;
- the next **expected** salary date (the word "expected" is shown);
- the last 3 split runs, wallets with their balances, and the last 5 transactions;
- prompts: finish KYC, salary account still being set up, and **Run Now** when there is salary to split and at least one active rule.

Rules for the numbers:
- Internal moves (salary to wallet) are never counted as money in.
- Pending transfers are never counted as allocated.

### T4. Split history detail (FR-20)

The history already exists. Add these to each run:
- total to wallets;
- total to beneficiaries;
- the salary amount it ran on;
- what stayed in salary;
- each line's requested amount next to its actual amount, its priority, and its reason when skipped;
- a link from each line to its transaction.

### T5. Admin (FR-30, FR-31, FR-32)

- **Stats:** total users, verified, unverified, and total confirmed salary (the sum of `salary_payments`).
- **User list:**
  - Search by name or email, paged.
  - Each user shows a KYC status badge and **Eligible for pay-in / Not eligible: <reason>**.
  - Eligible means approved KYC **and** a ready salary account.
- **User detail:**
  - profile and KYC status;
  - salary account, with the account number masked (`******1234`);
  - salary payments;
  - wallets;
  - beneficiaries, with account numbers masked;
  - rules;
  - split runs, with the outcome for each line.
  - **Reuse:** each context's existing per-user service methods are called with the target user's ID, behind `RequireRole(admin)` handlers in that context's adapter. No new cross-context table reads.
- **Salary payments across the platform:** a list filtered by user email, date and status. Clicking one shows its provider reference.
- **Pay-in (FR-32):**
  - The admin **picks an eligible user from the list** (users who aren't eligible can't be picked, and the reason is shown). The admin then sees their salary account and active rules, then enters an amount.
  - A new `admin_pay_ins` table records the admin, user, amount, reference, created_at and outcome.
  - **Run page**, `GET /api/admin/pay-ins/{id}`: amount sent → salary confirmed? (looked up by reference in `salary_payments`) → split run (the auto execution for that salary payment) with its lines and status. Until each step is confirmed, it shows "Waiting for confirmation" rather than success.
  - Admin pay-ins are written to `audit_events`.

## Tier 2

### T6. Notifications and preferences (FR-24)

- **The notify job:** contexts enqueue `notifications.notify {userId, event, key, data}` **in their own transaction** instead of an email job. This applies to salary_received, split_summary, transfer_failed and the **new transfer_succeeded receipt**.
- **The handler:**
  - It inserts `notifications (user_id, event, key UNIQUE, title, body, read_at, created_at)`. A duplicate key → done, nothing sent again. This is how "no duplicate notifications" is enforced.
  - It then queues one delivery per enabled channel.
- **Events by group:**
  - **Required**, can't be switched off: verification and security emails (they stay as today, outside this table) and `transfer_failed`.
  - **Optional:** salary received, split summary and transfer receipt.
- **Preferences table:** `notification_preferences (user_id, event, channel, enabled)`, with defaults on.
- **Settings page:** a Notifications section with one row per optional event × channel. The required ones are shown greyed out, with the reason.
- **Privacy:** messages carry amounts and destination names only, never full account numbers or BVN/NIN.
- **Preferences never touch money logic.** The handler only decides who to tell.

### T7. Profile and settings (FR-25, FR-33)

- **Customer settings:**
  - edit first and last name;
  - view KYC status and next step;
  - view and copy salary account details;
  - set the salary date (already exists);
  - **change password**, which needs the current password, ends other sessions and sends the existing `password_changed` email.
- **Admin settings:** first name, last name, phone (a new `users.phone` column) and change password. Changes go to `audit_events`.
- **Account closure is out of scope** (the PRD says "follows applicable policy"). The README says so.

## Tier 3

### T8. In-app notification centre

- A bell in the header with an unread count. It opens a list from `notifications`, and opening it marks them read.
- `GET /api/notifications` and `POST /api/notifications/read`.

### T9. Web push

- Uses **VAPID** keys we generate ourselves (`VAPID_PUBLIC_KEY` and `VAPID_PRIVATE_KEY` env vars; no outside account) and the `webpush-go` library.
- A service worker at `/sw.js` (same origin, so it works with our strict CSP).
- A `push_subscriptions` table, with subscribe and unsubscribe endpoints.
- A 404 or 410 from the push service deletes the subscription.
- **If the keys aren't set, push is turned off and the toggle is hidden.**

### T10. SMS

- An `SMSSender` port with **only a log adapter**: there's no provider account. The phone number comes from the KYC profile.
- The channel shows up in preferences only when `SMS_ENABLED=true`.
- The README says plainly that SMS is wired but not delivered.

## Not in scope

- Account closure.
- Recording the provider transfer fee in the ledger (it stays a known limit from M4).
- Real SMS delivery.

## Left to the builder

- The exact SQL shape of the transaction query.
- Page layouts, following the existing AppShell and card look.
- The page size (25 is suggested).
- Whether the transaction read query sits in `ledger` or in a `reporting` package. Either is fine; record why.

## Tests that matter (the minimum)

- A transfer is shown as pending, then successful, then reversed. The list shows the status changing, plus a separate reversal row.
- A failed transfer shows a refund row, and the transfer row is "Failed", not counted as allocated.
- Statement: opening + in − out = closing for a period that cuts across splits, and the CSV and PDF totals are equal.
- The CSV escapes a formula in a wallet name.
- Another customer's transaction ID → 404, and their receipt → 404.
- Dashboard: an internal allocation doesn't raise "salary received", and a pending transfer isn't counted as allocated.
- Admin:
  - a non-eligible user is refused for pay-in (already tested) and marked not eligible in the list;
  - a customer calling an admin route gets 403;
  - account numbers are masked in the admin JSON.
- Notifications:
  - the same key twice → one notification and one email;
  - a disabled optional channel isn't sent;
  - a required event is sent even when "disabled";
  - a preference change doesn't touch the ledger.
- Push: a 410 response deletes the subscription.

## Additions from the FR-01 to FR-33 audit (2026-12-08, approved by the user: "add all")

The plan's Tasks 16–23 implement these. The plan's "FR coverage" table maps every FR to its task.

**Destinations and rules**
- Wallet and beneficiary **categories** (fixed lists from FR-09 and FR-12), wallet description, and beneficiary name and narration.
- "Save and create split rule".
- The beneficiary account number is **masked by default**.
- Split rule **names**.
- **Priority 1–10.**
- Rule edit, an activation review, status tabs, and a rule page with its run history.
- "Available" shown on skipped lines.

**Money and history**
- **Request IDs** make withdraw and Run Now safe to retry, and withdraw gets a review step with the fee.
- **Wallet and beneficiary detail pages.**
- **Share** for account details and receipts.
- **Test pay-ins labelled** as tests.
- **"Salary still awaited"**, and the expected split date.
- **Transfer attempts recorded**, shown as "Processing (attempt n)".

**Notifications**
- Verification result (required), welcome email, and a **monthly** split summary.

**Admin**
- Admin views of a customer are written to the audit log.
- The salary payments list can be filtered by status.

**Accounts**
- **Account closure** is possible only with zero balances and no transfers in progress. Records are kept, sign-in is blocked, and any money that arrives later is still recorded.

**Still out of scope:** international KYC beyond Nigeria (decided in the main design; the README says so).
