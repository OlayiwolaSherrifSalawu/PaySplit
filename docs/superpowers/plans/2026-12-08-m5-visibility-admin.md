# M5 Visibility, Notifications and Admin: Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (the user chose inline, as for M4). Steps use checkbox (`- [ ]`) syntax.

**Goal:** Make every money movement visible to customers and admins, straight from the ledger:
- **customers:** dashboard, transactions, receipts, CSV and PDF statements, split history detail;
- **admins:** stats, users, salary payments, recorded pay-in runs;
- **both:** profile and settings, and notifications (preferences, in-app, web push, SMS logged only).

**Architecture:**
- **A new read-only context, `internal/reporting`:**
  - It may read any table and **never writes**.
  - It gives the customer the transaction list, detail, statement and dashboard figures, and the admin the stats, user list, user profile, salary payments and pay-in runs.
- **Admin pages for other contexts' data** reuse those contexts' existing per-user service methods, called with the target user's ID, through new `RequireRole(admin)` routes in each context's HTTP adapter. Account numbers are masked there.
- **Notifications:** one `notifications.notify` job, queued in the event's own transaction. Its handler writes the in-app row (unique `key` → no duplicates), then queues one delivery job per channel the customer's preferences allow.

**Tech stack:** Go 1.27, chi, pgx/v5, goose, sqlc v1.31.1, `github.com/go-pdf/fpdf` (PDF), `github.com/SherClockHolmes/webpush-go` (push). Web: React 19, TanStack Query (`useInfiniteQuery` for paging), Vitest with `src/test/mockApi`.

**Spec:** `docs/superpowers/specs/2026-12-08-m5-visibility-admin-design.md` (PRD FR-20 to FR-33).

## Global Constraints

**Money**
- Money is integer kobo everywhere. The API sends `…Kobo` integers plus a `money.FormatNaira` display string. The browser never does money arithmetic.
- Every customer figure comes from ledger postings, `salary_payments`, `split_*` or `transfers`. Nothing is stored twice.

**Ownership, roles and privacy**
- A customer sees only entries that touch **their** accounts: their salary account (`owner_id = user`) or a wallet account whose wallet has `user_id = user`. Anything else gives **404**, never 403.
- Admin routes sit in `api.Group` with `identityhttp.RequireRole(identitydomain.RoleAdmin)`. A customer calling them gets **403**.
- In admin JSON, every account number goes through `mask.AccountNumber` → `******` + last 4. Never send BVN or NIN, not even partly.
- Notifications and push or SMS bodies carry amounts and names only, never account numbers.

**Display rules**
- Pending is never shown as failed. The transfer status `pending` is labelled **"Processing"**.
- The date shown, the statement period and "this month" all use the **Africa/Lagos** time zone.
- PDFs write money as `NGN 1,234.56`, because the core fonts have no ₦. CSV writes plain `1234.56`.
- In CSV, a cell starting with `= + - @` (or a tab or CR) gets a `'` in front.

**House rules**
- Run tests from the repo root with `make -s test`. Direct `go test` needs `TEST_DATABASE_URL='postgres://paysplit:paysplit@localhost:5432/paysplit_test?sslmode=disable'`.
- Regenerate sqlc from `backend/` with `go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate`. Each new context gets an entry in `backend/sqlc.yaml`.
- Don't run `gofmt -w` on `backend/internal/architecture_test.go`.
- No Co-Authored-By or "Generated with" lines in commits.
- Append to `docs/learning/build-log.md` in the same commit as each task.
- **Strict CSP:** no inline styles or scripts. The service worker is the static file `/sw.js`.
- **Migration numbers:** `NNNNN_name.sql` means the next free goose version **at the time the task runs**, starting at 00011 and taken in execution order. Goose refuses out-of-order versions on the shared test database.
- **Product rules from the FR audit:**
  - Priority is **1–10**, with 1 the highest (FR-15).
  - Wallet categories: Savings, Emergency, Rent, Bills, Education, Travel, Investment, Other (FR-09).
  - Beneficiary categories: Family, Personal, Rent, Utilities, Education, Bills, Other (FR-12).

## Execution order

Tasks 16–23 came from the FR-01 to FR-33 audit (see "FR coverage" at the end). Run them in this order:

| Tier | Order |
|---|---|
| 1 | 16 → 17 → 18 → 1 → 2 → 3 → 21 → 4 → 20 → 19 → 5 → 6 → 7 → 8 |
| 2 | 9 → 23 → 10 → 22 → 11 |
| 3 | 12 → 13 → 14 → 15 |

The data-model fixes (categories, rule names, request IDs) come first, so the reporting views are built on the final columns.

## Review Focus

1. **A transfer whose status changes after it was listed** (pending → success, then reversed, or pending → failed). It must show as one transfer row with its current status, plus one separate refund or reversal row. Tests: `TestTransferLifecycleInList` and `TestFailedTransferShowsRefund` (Task 1).
2. **A statement period that cuts through a day of splits and withdrawals.** Opening + in − out = closing, and the CSV and PDF totals match. Test: `TestStatementReconciles` (Task 2).
3. **Guessed or another customer's IDs on transaction, receipt and admin routes.** The answer is 404 for customers and 403 for a customer on admin routes. Tests: `TestOtherCustomersTransactionIs404` (Task 3) and `TestAdminRoutesForbidCustomers` (Task 6).
4. **Duplicate events on notifications** (a job retried, a webhook replayed). One notification and one email. Test: `TestNotifyTwiceSendsOnce` (Task 10).
5. **A wallet or beneficiary renamed or deleted after money moved.** History keeps the old label (taken from the `split_lines.destination_label` snapshot or the `transfers` row), and the wallet filter still works for an archived wallet. Test: `TestDeletedDestinationKeepsLabel` (Task 1).

---

## Tier 1

### Task 1: Reporting context and the transaction read model

**Files**
- Create:
  - `backend/internal/reporting/app/service.go`: types, ports, `NewService`
  - `backend/internal/reporting/app/transactions.go`
  - `backend/db/queries/reporting/transactions.sql`
  - `backend/internal/reporting/adapters/postgres/store.go`
  - `backend/internal/reporting/reporting_test.go`
- Modify: `backend/sqlc.yaml` (add `reportingdb`, out `internal/reporting/adapters/postgres/reportingdb`).

**Interfaces (produces)**

```go
package app // reporting
var ErrNotFound = errors.New("reporting: not found")
type ValidationError struct{ Fields map[string]string }

// Types and statuses the API uses.
const (TypeSalary="salary"; TypeWalletAllocation="wallet_allocation"; TypeTransfer="transfer";
       TypeRefund="refund"; TypeReversal="reversal"; TypeWithdrawal="withdrawal")
const (StatusSuccessful="successful"; StatusPending="pending"; StatusFailed="failed"; StatusReversed="reversed")

type TxFilter struct {
    Type, Status  string
    WalletID      *uuid.UUID
    BeneficiaryID *uuid.UUID
    From, To      *time.Time // [From, To) instants, already in Lagos time
    Query         string     // matches reference or description, ILIKE
    Cursor        string     // opaque; "" = newest first
    Limit         int        // 1..100, default 25
}
type TxView struct {
    ID          uuid.UUID `json:"id"`        // journal entry id
    Reference   string    `json:"reference"`
    Type        string    `json:"type"`
    Description string    `json:"description"`
    Source      string    `json:"source"`
    Destination string    `json:"destination"`
    Direction   string    `json:"direction"` // "in" | "out" | "internal"
    AmountKobo  int64     `json:"amountKobo"`
    Amount      string    `json:"amount"`
    Status      string    `json:"status"`
    CreatedAt   time.Time `json:"createdAt"`
}
type TxPage struct{ Items []TxView `json:"items"`; NextCursor string `json:"nextCursor"` }
type TxDetail struct {
    TxView
    ProviderReference string     `json:"providerReference"`
    FailureReason     string     `json:"failureReason"`
    NextStep          string     `json:"nextStep"`
    FeeKobo           int64      `json:"feeKobo"` // always 0: provider fee is not charged to the customer
    Fee               string     `json:"fee"`
    ExecutionID       *uuid.UUID `json:"executionId"`
    RuleID            *uuid.UUID `json:"ruleId"`
    Trigger           string     `json:"trigger"` // "auto" | "manual" | ""
    ReceiptAvailable  bool       `json:"receiptAvailable"`
}
type Store interface {
    Transactions(ctx context.Context, userID uuid.UUID, f TxFilter, after *Cursor, limit int) ([]TxRecord, error)
    Transaction(ctx context.Context, userID, entryID uuid.UUID) (TxRecord, error) // ErrNotFound
}
func NewService(store Store, now func() time.Time) *Service
func (s *Service) Transactions(ctx context.Context, userID uuid.UUID, f TxFilter) (TxPage, error)
func (s *Service) Transaction(ctx context.Context, userID, id uuid.UUID) (TxDetail, error)
```

**Type, source, destination and direction** (one row per journal entry with at least one posting on the customer's accounts):

| entry kind | Type | Source → Destination | Direction | Status |
|---|---|---|---|---|
| `salary_in` | salary | "Employer payment" → "Salary account" | in | successful |
| `split` | wallet_allocation | "Salary account" → "Wallet: {label}" | internal | successful |
| `transfer_out` | transfer | "Salary account" → "{account_name} · {bank_name} · ****{last4}" | out | from `transfers.status`: success→successful, pending→pending, failed→failed, reversed→reversed |
| `transfer_failed` | refund | "Transfer to {account_name} (failed)" → "Salary account" | in | successful |
| `transfer_reversed` | reversal | "Transfer to {account_name} (returned by bank)" → "Salary account" | in | successful |
| `wallet_withdraw` | withdrawal | "Wallet: {name}" → "Salary account" | internal | successful |

- **Joins:**
  - `split`: `split_lines.entry_id`. The label comes from `split_lines.destination_label`.
  - `transfer_out`: `split_lines.entry_id`, then `transfers.split_line_id`.
  - Refund and reversal: the reference suffix `transfer-failed:<id>` or `transfer-reversed:<id>` gives the transfer ID.
  - Withdraw: the wallet posting's account owner, then `wallets.name`.
  - `salary_in`: `salary_payments.entry_id` gives the provider reference.
- **Description:** "Salary received", "To {label}", "Transfer to {account_name}", "Refund: transfer to {account_name} failed", "Reversal: transfer to {account_name} returned", "Moved from {wallet} to salary".
- **Amount:** the positive amount of the customer-side posting (for internal moves, the positive one).
- **Detail:**
  - `NextStep` for a failed transfer: "The money is back in your salary account. It will be included in your next split, or you can run a split now."
  - `ReceiptAvailable` = status successful.
- **Beneficiary filter:** `transfers.split_line_id` → `split_lines.rule_id` → `split_rules.beneficiary_id`. Refund and reversal rows match through their transfer.
- **Cursor:** `base64(created_at RFC3339Nano + "|" + entry id)`, keyset on `(created_at, id) <`.

**Steps**
- [ ] **1. Write the failing tests** in `reporting_test.go`. Build the data with the real services:
  - `splittingapp` (RunNow), and `paymentsapp` with `fakebank.Payouts`;
  - `HandleSendTransfer`, then a signed disbursement event through `HandleWebhook`, as `payments/transfers_test.go` does;
  - `destinationsapp.Withdraw`;
  - the env helpers copied from `splitting_test.go` (user, wallet, beneficiary, salary).

  Tests:
  - `TestTransactionTypesAndDirections`: salary ₦100,000 → split (Rent wallet ₦30,000 + beneficiary ₦10,000) → withdraw ₦5,000.
    - Newest first, the types are `[withdrawal, transfer, wallet_allocation, salary]`. A split's wallet and transfer entries share a timestamp, so order by `id` within the same `created_at`, and the assertion compares as a set for those two.
    - Directions: withdrawal internal, transfer out, allocation internal, salary in.
    - Amounts: 500000, 1000000, 3000000, 10000000.
  - `TestTransferLifecycleInList`:
    - After the split, the transfer row is `pending`.
    - After a SUCCESS event, the same row ID is `successful`.
    - After a REVERSED event, it's `reversed`, and there is a new `reversal` row (direction in, ₦10,000). The row count grows by exactly 1.
  - `TestFailedTransferShowsRefund`: a FAILED event → the transfer is `failed`, there's a `refund` row, and the detail's `NextStep` is not empty.
  - `TestTransactionFilters`, one sub-test each:
    - `Type=transfer` → 1 row;
    - `Status=pending` → only pending rows;
    - `WalletID=rent` → the allocation and withdrawal rows;
    - `BeneficiaryID=b` → the transfer, plus its refund in the failed case;
    - `From`/`To` excluding everything → 0 rows;
    - `Query=` the transfer's `PS-` reference → 1 row;
    - `Query="rent"` (any case) → rows whose description mentions Rent.
  - `TestTransactionPaging`: 30 salary entries, `Limit=25` → 25 rows plus a cursor. The next page has 5 rows and an empty cursor, and the two pages don't overlap.
  - `TestDeletedDestinationKeepsLabel`: after a split, rename and then archive the wallet (balance moved out first). The allocation row still says "Wallet: Rent", and `WalletID` still finds it.
  - `TestTransactionDetail`:
    - the salary row has a non-empty `ProviderReference`;
    - the transfer row has `ExecutionID`, `RuleID` and `Trigger="manual"`;
    - `FeeKobo == 0`;
    - another user's entry ID → `ErrNotFound`.
- [ ] **2. Run** `make -s test`. Expected: FAIL to compile (the package doesn't exist yet).
- [ ] **3. Implement:** migration-free. Write the `transactions.sql` queries `Transactions` and `TransactionByID`, then the store, then the service: mapping, filter validation (unknown type or status → `ValidationError`), the cursor and the limit default.
- [ ] **4. Run** `make -s test`. Expected: PASS.
- [ ] **5. Commit** `feat(reporting): transaction history read from the ledger with filters, search, paging and detail`, with a build-log entry.

### Task 2: Statements (CSV and PDF) and receipts

**Files**
- Create:
  - `backend/internal/reporting/app/statement.go`
  - `backend/internal/reporting/adapters/pdf/pdf.go`
  - `backend/db/queries/reporting/statement.sql`
- Modify: the reporting store and `reporting_test.go`. Run `go get github.com/go-pdf/fpdf@latest`.

**Interfaces (produces)**

```go
type StatementLine struct {
    Date        time.Time
    Reference   string
    Account     string // "Salary account" | "Wallet: Rent"
    Description string
    InKobo      int64
    OutKobo     int64
}
type Statement struct {
    Customer    string
    From, To    string // "2026-12-01", inclusive, Lagos
    OpeningKobo int64
    InKobo      int64
    OutKobo     int64
    ClosingKobo int64
    Lines       []StatementLine
}
func (st Statement) Reconciles() bool // Opening + In − Out == Closing, and In/Out equal the sums of Lines
func (s *Service) Statement(ctx context.Context, userID uuid.UUID, from, to string) (Statement, error)
// from/to "YYYY-MM-DD"; to >= from; span <= 366 days; else ValidationError{"from"/"to"}.
// It converts the Lagos dates to [from 00:00, to+1 00:00) and calls StatementBetween.
func (s *Service) StatementBetween(ctx context.Context, userID uuid.UUID, from, to time.Time) (Statement, error)
func WriteStatementCSV(w io.Writer, st Statement) error
// header: Date,Reference,Account,Description,Money in,Money out
// then an opening row, the lines, and a closing row
func (s *Service) Receipt(ctx context.Context, userID, id uuid.UUID) (TxDetail, error) // ErrReceiptUnavailable when not successful
var ErrReceiptUnavailable = errors.New("reporting: receipt only for successful transactions")

package pdf
func Statement(st app.Statement) ([]byte, error)
func Receipt(d app.TxDetail, customer string) ([]byte, error)
```

- Store: `StatementData(ctx, userID, from, to time.Time) (opening int64, lines []StatementLine, err error)`.
- **One line per posting** on the customer's accounts. Opening = the sum of postings before `from`.
- `Closing` is computed from the opening and the lines. A test checks it against the live balances.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestStatementReconciles`:
    - Salary ₦100,000. Then `t1 := SELECT clock_timestamp()`. Then a split (wallet ₦30,000, transfer ₦10,000) and a withdrawal of ₦5,000. The ledger stamps `created_at` itself, so the period is cut by instants, not by editing rows.
    - `StatementBetween(ctx, user, t1, now+1s)`: `Opening == 10000000`, `Reconciles()`.
    - `Closing ==` salary balance + the sum of wallet balances (from `ledgerpg.Balance`).
    - The wallet allocation shows as two lines (salary out, wallet in).
  - `TestStatementCSVEscapesFormulas`: a wallet named `=HYPERLINK("x")` shows in the CSV as `'=HYPERLINK(""x"")`. The last row says `Closing balance` with the right amount.
  - `TestStatementValidation`:
    - `to` before `from` → field `to`;
    - a 400-day span → field `to`;
    - `"2026-13-01"` → field `from`.
  - `TestStatementPDF`: `pdf.Statement(st)` starts with `%PDF`. With fpdf compression off (`SetCompression(false)`, via an unexported option the test sets), the bytes contain `NGN 100,000.00` and `Closing balance`.
  - `TestReceiptOnlyWhenSuccessful`: a pending transfer → `ErrReceiptUnavailable`. After SUCCESS → OK, and `pdf.Receipt` gives `%PDF`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement:**
  - Use the `money.FormatNaira`-based `ngn(kobo)` helper in the pdf package.
  - The statement PDF is an A4 table. The header holds the customer name, the period and "Generated {Lagos time}". The totals box holds opening, money in, money out and closing.
  - The receipt holds "PaySplit receipt", reference, date, type, source, destination, amount, status, the provider reference, and "Fee: NGN 0.00".
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(reporting): statements in CSV and PDF that reconcile, PDF receipts for successful transactions`, with a build-log entry.

### Task 3: Reporting HTTP and dashboard figures

**Files**
- Create:
  - `backend/internal/reporting/app/dashboard.go`
  - `backend/internal/reporting/adapters/http/handlers.go`
  - `backend/internal/reporting/adapters/http/handlers_test.go`
- Modify:
  - `backend/cmd/server/main.go`: build the reporting service and handler, mount it after splitting.
  - `backend/db/queries/reporting/dashboard.sql`

**Interfaces (produces)**

```go
type DashboardView struct {
    Month              string `json:"month"` // "December 2026"
    SalaryReceivedKobo int64  `json:"salaryReceivedKobo"`
    SalaryReceived     string `json:"salaryReceived"`
    AllocatedKobo      int64  `json:"allocatedKobo"` // this month: wallet allocations + SUCCESSFUL transfers
    Allocated          string `json:"allocated"`
    WalletTotalKobo    int64  `json:"walletTotalKobo"`
    WalletTotal        string `json:"walletTotal"`
    UnallocatedKobo    int64  `json:"unallocatedKobo"` // salary account balance
    Unallocated        string `json:"unallocated"`
    ActiveRules        int    `json:"activeRules"`
    CanRunSplit        bool   `json:"canRunSplit"` // UnallocatedKobo > 0 && ActiveRules > 0
}
func (s *Service) Dashboard(ctx context.Context, userID uuid.UUID) (DashboardView, error)
func NewHandler(svc *app.Service, log *slog.Logger) *Handler
func (h *Handler) Mount(api chi.Router)
```

**Customer routes** (`RequireRole(customer)`):
- `GET /api/transactions`: query `type, status, walletId, beneficiaryId, from, to` (YYYY-MM-DD, Lagos), `q`, `cursor`, `limit` → `TxPage`.
- `GET /api/transactions/{id}` → `TxDetail`.
- `GET /api/transactions/{id}/receipt.pdf` → `application/pdf`, `Content-Disposition: attachment; filename="paysplit-receipt-{reference}.pdf"`. Answers 409 `receipt_unavailable`.
- `GET /api/statements?from=&to=&format=csv|pdf` → `text/csv` or `application/pdf`, attachment `paysplit-statement-{from}-to-{to}.{ext}`. It defaults to the current Lagos month.
- `GET /api/dashboard` → `DashboardView`.

**Errors:** `ValidationError` → 400 `validation_failed` with fields. `ErrNotFound` or a bad UUID → 404.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestDashboardFigures` (in `reporting_test.go`):
    - salary ₦100,000;
    - a split with wallet ₦30,000 and a **pending** transfer of ₦10,000;
    - a withdrawal of ₦5,000.
    - Expect: `SalaryReceivedKobo == 10000000` (the withdrawal doesn't raise it), `AllocatedKobo == 3000000` (the pending transfer isn't counted), `WalletTotalKobo == 2500000`, `UnallocatedKobo == 6500000`, `CanRunSplit` true.
    - After the transfer succeeds, `AllocatedKobo == 4000000`.
  - `TestOtherCustomersTransactionIs404` (http): customer B asks for A's entry ID, A's receipt and an invalid UUID → all 404.
  - `TestStatementDownloadHeaders`: CSV gives `Content-Type: text/csv; charset=utf-8` and the attachment filename. A bad `format` → 400.
  - `TestTransactionsBadFilter`: `type=bogus` → 400 with field `type`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS. Then run the server locally and `curl` `/api/dashboard` with a session cookie: the expected JSON comes back.
- [ ] **5. Commit** `feat(reporting): transactions, receipts, statements and dashboard figures over HTTP`, with a build-log entry.

### Task 4: Web: transactions, detail, statement, dashboard

**Files**
- Create:
  - `web/src/api/transactions.ts`
  - `web/src/api/dashboard.ts`
  - `web/src/pages/Transactions.tsx`
  - `web/src/pages/TransactionDetail.tsx`
  - `web/src/components/CopyButton.tsx`
  - `web/src/pages/transactions.test.tsx`
- Modify:
  - `web/src/App.tsx`: routes `/transactions` and `/transactions/:id` (customer).
  - `web/src/components/AppShell.tsx`: a "Transactions" nav link.
  - `web/src/pages/Dashboard.tsx`

**Interfaces (produces)**

```ts
export type Tx = { id: string; reference: string; type: TxType; description: string; source: string; destination: string;
  direction: 'in' | 'out' | 'internal'; amountKobo: number; amount: string; status: TxStatus; createdAt: string }
export type TxDetail = Tx & { providerReference: string; failureReason: string; nextStep: string; fee: string;
  executionId: string | null; ruleId: string | null; trigger: string; receiptAvailable: boolean }
export type TxFilters = { type?: string; status?: string; walletId?: string; beneficiaryId?: string; from?: string; to?: string; q?: string }
export const txTypeLabel: Record<TxType, string>   // "Salary received", "Wallet allocation", "Transfer", "Refund", "Reversal", "Wallet to salary"
export const txStatusLabel: Record<TxStatus, string> // successful "Successful", pending "Processing", failed "Failed", reversed "Reversed"
export function useTransactions(f: TxFilters)      // useInfiniteQuery, key ['transactions', f]
export function useTransaction(id: string)
export const receiptUrl = (id: string) => `/api/transactions/${id}/receipt.pdf`
export const statementUrl = (from: string, to: string, format: 'csv' | 'pdf') => `/api/statements?...`
export function useDashboard()                       // key ['dashboard']
```

**Pages**
- **Transactions:**
  - The filters form has type, status, a wallet or beneficiary select (from `useWallets` and `useBeneficiaries`), from/to date inputs and a search box. Search is applied on submit, not on every key.
  - Rows link to the detail page.
  - A "Load more" button.
  - A "Download statement" section with from/to dates and two `<a download>` links, CSV and PDF. Downloads are plain GETs with the session cookie.
- **Transaction detail:**
  - A `<dl>` of every `TxDetail` field. Empty fields are left out.
  - A "Download receipt" link only when `receiptAvailable`.
  - A link to `/splits` when there's an `executionId`.
  - For failed rows, `nextStep` is shown in an `Alert`.
- **Dashboard:**
  - A "This month ({month})" summary card: Salary received, Allocated, In wallets, Still in salary.
  - A Run Now link to `/splits` when `canRunSplit`.
  - `CopyButton` on the account number (`navigator.clipboard.writeText`, then the label changes to "Copied").
  - "Expected salary date: …", labelled **expected**.
  - Wallets with their balances, the last 3 split runs (`useSplitHistory`), and the last 5 transactions (`useTransactions({})`, first page sliced to 5), each linking to its page.

**Steps**
- [ ] **1. Write the failing tests** (mockApi style, like `splits.test.tsx`):
  - `lists transactions with Processing for pending transfers`;
  - `filters by status and sends status=failed`: assert that the request URL contains `status=failed`;
  - `shows next step and no receipt for a failed transfer`;
  - `shows a receipt link for a successful transaction`: href `/api/transactions/t1/receipt.pdf`;
  - `dashboard shows this month figures and Run now when canRunSplit`.
- [ ] **2. Run** `cd web && npm test`. Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run** `npm test && npm run lint && npm run build`. Expected: PASS and clean.
- [ ] **5. Commit** `feat(web): transactions with filters, detail, receipts and statement downloads; dashboard summary`, with a build-log entry.

### Task 5: Split history detail (FR-20)

**Files**
- Create: `backend/db/migrations/NNNNN_split_line_priority.sql`. It holds `ALTER TABLE split_lines ADD COLUMN priority int`, nullable; older lines fall back to the rule's priority.
- Modify:
  - `db/queries/splitting/splitting.sql`: `InsertLine` adds priority; `LinesOf` returns `COALESCE(l.priority, r.priority)`, `l.entry_id` and `l.position`.
  - `splitting/app/execute.go`, the splitting store, `web/src/api/splits.ts`, `web/src/pages/Splits.tsx`.

**Interfaces (produces)**
- `LineView` gains `Priority int`, `EntryID *uuid.UUID` and `Reason string`. `Reason` is "Not enough left in salary" for insufficient funds, "Nothing left to allocate", or "Wallet or beneficiary was removed".
- `ExecutionView` gains:
  - `WalletsKobo`/`Wallets`: allocated to wallet lines;
  - `BeneficiariesKobo`/`Beneficiaries`: allocated to beneficiary lines;
  - `RemainingKobo`/`Remaining` = `AvailableKobo − AllocatedKobo`;
  - `Base` (formatted).

**Steps**
- [ ] **1. Write the failing test** `TestHistoryBreakdown` (splitting): rules wallet ₦30,000 (priority 1), beneficiary ₦10,000 (priority 2) and wallet ₦999,999 (priority 3, skipped), with salary ₦100,000.
  - The history line priorities are `[1,2,3]`.
  - Totals: wallets 3000000, beneficiaries 1000000, remaining 6000000.
  - Line 3 `Reason == "Not enough left in salary"` and `EntryID == nil`; line 1 `EntryID != nil`.
  - After the rule 1 priority is changed to 5, the history still says 1.

  Web test `history shows totals, requested vs moved, and links lines to transactions`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.** On the web, each history run shows the totals row (Salary used, To wallets, To beneficiaries, Left in salary). Each line shows `#priority label · requested → moved · status/reason`, linking to `/transactions/{entryId}` when there's an `entryId`.
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(splitting): split history breakdown with priority snapshot, totals, reasons and links to transactions`, with a build-log entry.

### Task 6: Admin read side: stats, users, user detail, salary payments

**Files**
- Create:
  - `backend/internal/shared/mask/mask.go` and `mask_test.go`
  - `backend/internal/reporting/app/admin.go`
  - `backend/db/queries/reporting/admin.sql`
- Modify:
  - the reporting handlers: an admin group;
  - `destinations/adapters/http/handlers.go`: admin routes;
  - `splitting/adapters/http/handlers.go`: admin routes.

**Interfaces (produces)**

```go
package mask
func AccountNumber(s string) string // "1234567890" -> "******7890"; len<=4 -> "****"

type StatsView struct {
    TotalUsers         int    `json:"totalUsers"`
    VerifiedUsers      int    `json:"verifiedUsers"`
    UnverifiedUsers    int    `json:"unverifiedUsers"`
    SalaryPaidKobo     int64  `json:"salaryPaidKobo"`
    SalaryPaid         string `json:"salaryPaid"`
}
type AdminUserRow struct {
    ID               uuid.UUID `json:"id"`
    Name             string    `json:"name"`
    Email            string    `json:"email"`
    KycStatus        string    `json:"kycStatus"`
    Eligible         bool      `json:"eligible"`
    IneligibleReason string    `json:"ineligibleReason"`
    CreatedAt        time.Time `json:"createdAt"`
}
// IneligibleReason is "Identity verification not finished" or "Salary account is still being set up".
type UserPage struct{ Items []AdminUserRow `json:"items"`; Page, Pages int; Total int `json:"total"` } // 25 per page
type AdminUserView struct {
    AdminUserRow
    Phone         string        `json:"phone"`
    SalaryAccount *MaskedAccount `json:"salaryAccount"` // nil until provisioned
    BalanceKobo   int64         `json:"balanceKobo"`
    Balance       string        `json:"balance"`
    Payments      []SalaryRow   `json:"payments"`
}
type MaskedAccount struct{ BankName, AccountNumber /* masked */, AccountName string }
type SalaryRow struct {
    ID                uuid.UUID `json:"id"`
    UserID            uuid.UUID `json:"userId"`
    Customer          string    `json:"customer"`
    Email             string    `json:"email"`
    AmountKobo        int64     `json:"amountKobo"`
    Amount            string    `json:"amount"`
    ProviderReference string    `json:"providerReference"`
    PaidAt            time.Time `json:"paidAt"`
    SplitStatus       string    `json:"splitStatus"` // derived like splitting.Status, or "not_split"
}
type SalaryFilter struct{ Query string; From, To *time.Time; SplitStatus string; Page int } // FR-31: filter by status too
// FR-29: opening a customer's details is logged. The reporting admin handler writes an audit_events row
// (action "admin_viewed_user", actor = admin, target = user) through an AuditFunc port passed in from main,
// which wraps identity's store.Audit, so reporting stays read-only.
// FR-31: the admin wallet and beneficiary views include `category` (from Task 16).
func (s *Service) AdminStats(ctx context.Context) (StatsView, error)
func (s *Service) AdminUsers(ctx context.Context, q string, page int) (UserPage, error)
func (s *Service) AdminUser(ctx context.Context, id uuid.UUID) (AdminUserView, error)
func (s *Service) AdminSalaryPayments(ctx context.Context, f SalaryFilter) (SalaryPage, error)
```

- **Users:** "Total users" counts customers only. "Verified" = `kyc_cases.status = 'approved'`.
- **Eligible** = approved **and** a `virtual_accounts` row exists.

**Admin routes** (`RequireRole(admin)`):
- reporting: `GET /api/admin/stats`, `GET /api/admin/users?q=&page=`, `GET /api/admin/users/{id}`, `GET /api/admin/salary-payments?q=&from=&to=&page=`.
- destinations: `GET /api/admin/users/{id}/wallets` (`ListWallets`) and `GET /api/admin/users/{id}/beneficiaries` (`ListBeneficiaries`, with `AccountNumber` masked).
- splitting: `GET /api/admin/users/{id}/split-rules` (`ListRules`) and `GET /api/admin/users/{id}/splits` (`History`).

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestMaskAccountNumber`.
  - `TestAdminStatsAndEligibility`:
    - 3 customers: approved with a virtual account, approved without one, and not started. Plus 1 admin.
    - **Tests share one database and packages run in parallel**, so the stats checks are relative. Read stats before and after:
      - `after.TotalUsers == after.VerifiedUsers + after.UnverifiedUsers`;
      - each delta is at least (3, 2, 1);
      - the `SalaryPaidKobo` delta is at least our payments.
    - The admin isn't counted: checked through `AdminUsers(q=adminEmail)`, which gives 0 items.
    - The list, searched with `q` = each customer's unique email, shows eligibility, with the reason "Salary account is still being set up" for the second.
    - `q` matches by email substring, ignoring case.
  - `TestAdminUserMasksAccounts`: the JSON from `/api/admin/users/{id}` and `/api/admin/users/{id}/beneficiaries` contains `******7890` and not `1234567890`.
  - `TestAdminRoutesForbidCustomers`: a customer session on each of the 8 admin GET routes → 403.
  - `TestAdminSalaryPaymentsFilter`: the email query and the date range narrow the list. `SplitStatus` is `successful` after an auto split and `not_split` without one. Filtering `SplitStatus=not_split` returns only the unsplit one.
  - `TestAdminViewIsAudited`: `GET /api/admin/users/{id}` writes one `audit_events` row with action `admin_viewed_user` and the admin as actor.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(admin): stats, user list with pay-in eligibility, user detail, platform salary payments; masked account numbers`, with a build-log entry.

### Task 7: Admin pay-in runs (FR-32)

**Files**
- Create: `backend/db/migrations/NNNNN_admin_pay_ins.sql`. It holds `admin_pay_ins (id uuid PK default, admin_id uuid NOT NULL REFERENCES users, user_id uuid NOT NULL REFERENCES users, amount_kobo bigint NOT NULL CHECK (>0), reference text NOT NULL UNIQUE, outcome text NOT NULL, created_at timestamptz NOT NULL default now())`, with an index on `(created_at DESC)` and the append-only trigger.
- Modify:
  - `payments/app/money_in.go`: `PayIn`;
  - `payments/app/ports.go`: `Store.RecordPayIn`;
  - the payments store and queries;
  - `payments/adapters/http/money.go`: the body becomes `{userId, amount}`, and `AdminDeps.FindCustomer` goes;
  - `cmd/server/main.go`;
  - the reporting admin queries and service;
  - the existing payments HTTP tests: switch from email to userId.

**Interfaces (produces)**

```go
func (s *Service) PayIn(ctx context.Context, adminID, userID uuid.UUID, amount string) (PayInResult, error)
type PayInResult struct{ ID uuid.UUID `json:"id"`; Outcome Outcome `json:"outcome"`; Reference string `json:"reference"` }
// Store: RecordPayIn(ctx, adminID, userID uuid.UUID, amountKobo int64, reference string, outcome Outcome) (uuid.UUID, error)

// reporting:
type PayInRunView struct {
    ID          uuid.UUID `json:"id"`
    Admin       string    `json:"admin"` // admin email
    UserID      uuid.UUID `json:"userId"`
    Customer    string    `json:"customer"`
    AmountKobo  int64     `json:"amountKobo"`
    Amount      string    `json:"amount"`
    Reference   string    `json:"reference"`
    Outcome     string    `json:"outcome"`
    CreatedAt   time.Time `json:"createdAt"`
    SalaryConfirmed bool  `json:"salaryConfirmed"` // a salary_payments row with provider_reference = Reference exists
    Split       *RunSplit `json:"split"` // nil until the auto execution for that salary payment exists
}
type RunSplit struct {
    Status    string
    Base, Allocated, Remaining string // + Kobo twins
    Lines     []RunLine
}
type RunLine struct {
    Priority                 int
    Destination              string
    Requested, Allocated     string // + Kobo
    Outcome, Reason          string
    TransferStatus           string
}
func (s *Service) AdminPayIns(ctx context.Context, limit int) ([]PayInRunView, error) // newest 20, Split omitted
func (s *Service) AdminPayIn(ctx context.Context, id uuid.UUID) (PayInRunView, error)
```

- **Routes:** `POST /api/admin/pay-ins {userId, amount}` (eligibility is checked as before: 403 `kyc_required`, 409 `no_salary_account`), `GET /api/admin/pay-ins`, `GET /api/admin/pay-ins/{id}`.
- **Record:** `admin_pay_ins` *is* the audit record for pay-ins (who, whom, how much, when, reference, result). It's also logged with slog. No row is written to `audit_events`.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestPayInIsRecorded` (payments): the result has an ID, and the row has the admin, user, amount, reference and outcome `credited`.
  - `TestPayInRunView` (reporting):
    - A recorded pay-in whose salary is confirmed, with an active wallet rule, and the auto split run by calling `splitting.HandleAutoSplit` directly. The view has `SalaryConfirmed`, `Split.Status == "successful"`, and lines with priority and destination.
    - A recorded pay-in with a reference that has no salary payment: `SalaryConfirmed == false`, `Split == nil`.
  - The existing pay-in HTTP tests are updated to `userId`. A non-eligible user → 403.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(admin): pay-ins recorded per admin with run view: salary confirmed, split outcome per rule`, with a build-log entry.

### Task 8: Admin web

**Files**
- Create:
  - `web/src/components/AdminShell.tsx`: nav for Overview, Users, Salary payments, Settings, plus sign out.
  - `web/src/pages/admin/AdminUsers.tsx`
  - `web/src/pages/admin/AdminUser.tsx`
  - `web/src/pages/admin/AdminSalaryPayments.tsx`
  - `web/src/pages/admin/AdminPayIn.tsx`
  - `web/src/pages/admin/admin.test.tsx`
- Modify:
  - `web/src/api/admin.ts`: types and hooks for every Task 6 and 7 route; `payIn(userId, amount)`.
  - `web/src/pages/admin/AdminHome.tsx`: the stats cards and the recent pay-in runs. The old email pay-in form goes.
  - `web/src/App.tsx`: routes `/admin/users`, `/admin/users/:id`, `/admin/salary-payments`, `/admin/pay-ins/:id`.

**Behaviour**
- **Users:** a search box, the list, a KYC status badge, and "Eligible for pay-in" or the "Not eligible: {reason}" text.
- **User detail** (from the six queries):
  - profile, KYC status, salary account (masked), balance and payments;
  - wallets, beneficiaries (masked), rules (method, value, priority, status) and split history (reusing the line rendering from Splits).
  - A **Pay-in panel** that only renders when `eligible`. It lists the active rules ("Rules that will run"), then has the amount field and a "Send salary" button. On success it navigates to `/admin/pay-ins/{id}`.
- **Pay-in run page:**
  - It polls every 2 s (`refetchInterval`) until `split` is present, for at most 30 s.
  - It shows "Waiting for the provider to confirm the salary…" until `salaryConfirmed`, and "Waiting for the split to run…" until `split` is there. It never shows success early.
  - Then it shows the totals and a per-rule table (Priority, Destination, Requested, Moved, Status/Reason).

**Steps**
- [ ] **1. Write the failing tests:**
  - `lists users and marks ineligible ones with the reason`;
  - `pay-in panel is absent for an ineligible user`;
  - `pay-in posts userId and opens the run page`;
  - `run page says waiting until the salary is confirmed`;
  - `user detail shows masked account numbers`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run** `npm test && npm run lint && npm run build`. Expected: PASS.
- [ ] **5. Commit** `feat(web): admin overview, users, user detail with eligible-only pay-in, salary payments, pay-in run view`, with a build-log entry.

## Tier 2

### Task 9: Profile and settings (FR-25, FR-33)

**Files**
- Create:
  - `backend/db/migrations/NNNNN_user_phone.sql`: `ALTER TABLE users ADD COLUMN phone text`.
  - `backend/internal/identity/app/profile.go`
  - `backend/internal/identity/profile_test.go`
  - `web/src/pages/Settings.tsx`
  - `web/src/pages/admin/AdminSettings.tsx`
  - `web/src/components/ProfileForms.tsx` (`ProfileForm`, `PasswordForm`)
- Modify:
  - the identity `Tx` (`UpdateProfile`, `DeleteOtherSessions`), store, queries, handlers;
  - `domain.User` gains `Phone string`, and `/me` returns `phone`;
  - App routes `/settings` and `/admin/settings`, the AppShell nav, `web/src/auth/useMe` types.

**Interfaces (produces)**

```go
var ErrWrongPassword = errors.New("identity: current password is wrong")
func (s *Service) UpdateProfile(ctx context.Context, actor domain.User, first, last, phone string, meta RequestMeta) (domain.User, error)
// Names: 1–50 chars trimmed (reuse the register validator).
// Phone: admin only, "" or ^\+?[0-9]{10,15}$; a customer sending a phone gets field "phone": "Your phone number is managed in verification".
// Audit "profile_updated".
func (s *Service) ChangePassword(ctx context.Context, actor domain.User, sessionID uuid.UUID, current, next, confirm string, meta RequestMeta) error
// Limited to 5 per 15 min per user (action "change_password"). Same password policy as register.
// On success: SetPassword, DeleteOtherSessions(user, keep sessionID), audit "password_changed",
// and enqueue the existing password_changed email.
```

- **Routes** (`RequireAuth`, both roles): `PATCH /api/auth/me {firstName, lastName, phone}` and `POST /api/auth/me/password {currentPassword, newPassword, confirmPassword}`.
- **Customer settings page sections:**
  - Profile;
  - Password;
  - Verification (status, with a link to `/onboarding` when it isn't approved);
  - Salary account (details with `CopyButton`);
  - Expected salary date (the existing control, moved here and kept on the dashboard as read-only text).
- **Admin settings page:** Profile (with phone) and Password.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestUpdateProfile`: names saved; the admin phone saved; a customer phone refused; an audit row written.
  - `TestChangePassword`:
    - the wrong current password → `ErrWrongPassword`, with no change;
    - success → the old password fails login and the new one works;
    - the other session is deleted and the current one stays;
    - a `password_changed` email job is queued;
    - the 6th attempt within 15 min is limited.

  Web test: `settings changes the password and shows confirmation`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(identity): profile and password change in settings for customers and admins, audited`, with a build-log entry.

### Task 10: The notify job, preferences and the transfer receipt (FR-24)

**Files**
- Create:
  - `backend/db/migrations/NNNNN_notifications.sql`:
    - `notifications (id uuid PK default, user_id uuid NOT NULL REFERENCES users, event text NOT NULL, key text NOT NULL UNIQUE, title text NOT NULL, body text NOT NULL, read_at timestamptz, created_at timestamptz NOT NULL default now())` with an index on `(user_id, created_at DESC)`;
    - `notification_preferences (user_id uuid REFERENCES users, event text, channel text, enabled bool NOT NULL, updated_at timestamptz NOT NULL default now(), PRIMARY KEY (user_id, event, channel))`;
    - `push_subscriptions (id uuid PK default, user_id uuid NOT NULL REFERENCES users, endpoint text NOT NULL UNIQUE, p256dh text NOT NULL, auth text NOT NULL, created_at timestamptz NOT NULL default now())`.
  - `backend/db/queries/notifications/notifications.sql`
  - `backend/internal/notifications/app/notify.go`
  - `backend/internal/notifications/app/preferences.go`
  - `backend/internal/notifications/adapters/postgres/store.go`
  - `backend/internal/notifications/adapters/http/handlers.go`
  - `backend/internal/notifications/notifications_test.go`
  - `templates/transfer_receipt.html`
- Modify:
  - `sqlc.yaml` (`notificationsdb`);
  - `payments/app/money_in.go` (salary_received);
  - `payments/app/transfers.go`: transfer_failed, plus a **new** transfer_receipt on pending→success;
  - `splitting/app/execute.go` (split_summary). These enqueue `notifications.notify` instead of `email.send`.
  - `cmd/server/main.go`: worker handler and mount.
  - The existing tests that assert `email.send` jobs for these events, changed to assert `notifications.notify`.

**Interfaces (produces)**

```go
const KindNotify = "notifications.notify"
const (EventSalaryReceived="salary_received"; EventSplitSummary="split_summary";
       EventTransferReceipt="transfer_receipt"; EventTransferFailed="transfer_failed")
const (ChannelEmail="email"; ChannelPush="push"; ChannelSMS="sms")
var Required = map[string]bool{EventTransferFailed: true}
type NotifyJob struct {
    UserID uuid.UUID `json:"userId"`
    Event  string    `json:"event"`
    Key    string    `json:"key"` // "salary_received:<salaryPaymentID>", "split_summary:<executionID>",
                                  // "transfer_receipt:<transferID>", "transfer_failed:<transferID>"
    Title  string    `json:"title"`
    Body   string    `json:"body"`
    Email  EmailJob  `json:"email"`
}
type Channels struct{ Push, SMS bool } // which optional channels this deployment can deliver
func NewService(store Store, ch Channels, now func() time.Time) *Service
func (s *Service) HandleNotify(ctx context.Context, payload json.RawMessage) error
// In one tx: InsertNotification (ON CONFLICT (key) DO NOTHING → inserted=false → return nil).
// Then for each channel: email always available; push if ch.Push; sms if ch.SMS.
// If Required[event] || pref(user,event,channel) (default true): enqueue
// email.send (job.Email) / notifications.push / notifications.sms.
type EventPref struct {
    Event    string          `json:"event"`
    Label    string          `json:"label"`
    Required bool            `json:"required"`
    Channels map[string]bool `json:"channels"`
}
type PreferencesView struct{ Channels []string `json:"channels"`; Events []EventPref `json:"events"` }
var ErrRequired = errors.New("notifications: this notification can't be turned off")
func (s *Service) Preferences(ctx context.Context, userID uuid.UUID) (PreferencesView, error)
func (s *Service) SetPreference(ctx context.Context, userID uuid.UUID, event, channel string, enabled bool) (PreferencesView, error)
```

- **Labels:** "Salary received", "Split summary", "Transfer receipts", "Failed transfers (always on)".
- **Routes** (customer):
  - `GET /api/notification-preferences`
  - `PUT /api/notification-preferences {event, channel, enabled}`: unknown event or channel → 400; required → 409 `required`.
- **Titles and bodies** (no account numbers):
  - "Salary received", "₦{amount} arrived in your salary account."
  - "Salary split", "₦{allocated} was split across your rules."
  - "Transfer sent", "₦{amount} reached {account_name}."
  - "Transfer failed", "₦{amount} to {account_name} didn't go through. The money is back in your salary account."
- **The transfer_receipt email** shows reference, amount, recipient name, bank, date and "Fee: ₦0.00".

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestNotifyTwiceSendsOnce`: the same job twice → 1 notifications row and 1 `email.send` job.
  - `TestDisabledOptionalChannelNotSent`: `SetPreference(salary_received, email, false)` → notify → 0 email jobs, and the in-app row still exists.
  - `TestRequiredEventIgnoresPreference`: a pref row inserted directly with transfer_failed/email false → an email job is still queued. `SetPreference(transfer_failed, …)` → `ErrRequired`.
  - `TestPreferenceDoesNotTouchMoney`: the ledger postings count and the job kinds other than notify are unchanged by `SetPreference`.
  - `TestTransferSuccessQueuesReceipt` (payments): SUCCESS → one `notifications.notify` job with key `transfer_receipt:<id>`. A replay → still one.
  - `TestPushAndSMSOnlyWhenAvailable`: with `Channels{}`, no push or sms jobs. With `Channels{Push:true, SMS:true}` and default prefs, one of each.
  - Render test: `transfer_receipt` renders with `missingkey=error` and the data keys `firstName, amount, recipient, bank, reference, date`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(notifications): one notify job per event with dedupe key, per-channel preferences, required notices, transfer receipts`, with a build-log entry.

### Task 11: Web: notification preferences

**Files**
- Create: `web/src/api/notifications.ts`.
- Modify: `web/src/pages/Settings.tsx` (a Notifications section) and its test.

**Behaviour:** a table with one row per event and one checkbox per channel in `channels`. Required rows show disabled, checked checkboxes with the text "Always on: you need to know when money doesn't arrive." Each toggle sends a PUT, and an error restores the old value.

**Steps**
- [ ] **1. Write the failing tests:** `toggles salary received email off with a PUT` and `failed transfers row is locked on`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(web): notification preferences in settings`, with a build-log entry.

## Tier 3

### Task 12: In-app notification centre

**Files**
- Modify: notifications app, queries and handlers.
- Create: `web/src/components/NotificationBell.tsx`, and add it to `AppShell`.

**Interfaces (produces)**

```go
type NotificationView struct {
    ID        uuid.UUID  `json:"id"`
    Event     string     `json:"event"`
    Title     string     `json:"title"`
    Body      string     `json:"body"`
    ReadAt    *time.Time `json:"readAt"`
    CreatedAt time.Time  `json:"createdAt"`
}
type InboxView struct{ Unread int `json:"unread"`; Items []NotificationView `json:"items"` } // newest 30
func (s *Service) Inbox(ctx context.Context, userID uuid.UUID) (InboxView, error)
func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) error
```

- **Routes:** `GET /api/notifications` and `POST /api/notifications/read` (customer).
- **Bell:** a button labelled "Notifications, {n} unread", with a count badge. It polls every 60 s. Clicking opens a panel: a list with title, body and date. Opening the panel sends `read`.
- Accessibility: `aria-expanded`, Escape closes the panel, and focus returns to the button.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestInboxAndMarkRead`: 2 notifications → `Unread == 2`. After `MarkAllRead`, 0, and the items stay. Another user sees 0.
  - Web: `bell shows unread count and marks read when opened`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(notifications): in-app notification centre with unread count`, with a build-log entry.

### Task 13: Web push

**Files**
- Create:
  - `backend/internal/notifications/app/push.go`
  - `backend/internal/notifications/adapters/webpush/sender.go` (run `go get github.com/SherClockHolmes/webpush-go@latest`)
  - `backend/cmd/vapidkeys/main.go`: prints a new key pair **for the user to run themselves**; the agent never runs it.
  - `web/public/sw.js`
  - `web/src/api/push.ts`
- Modify:
  - config: `VAPIDPublicKey` and `VAPIDPrivateKey` from `VAPID_PUBLIC_KEY` and `VAPID_PRIVATE_KEY`. Both or neither, otherwise a config error. Push on ⇔ both set.
  - `main.go`, `.env.example` (empty keys), `render.yaml` (`sync: false` for both keys), notifications handlers, the Settings page.

**Interfaces (produces)**

```go
const KindPushSend = "notifications.push"
type PushJob struct{ UserID uuid.UUID `json:"userId"`; Title, Body, URL string }
type PushSubscription struct{ Endpoint, P256dh, Auth string }
type PushSender interface { Send(ctx context.Context, sub PushSubscription, payload []byte) (gone bool, err error) }
func (s *Service) HandlePush(ctx context.Context, payload json.RawMessage) error
// For each of the user's subscriptions: Send. gone → DeleteSubscription.
// Any other error → returned (the job retries); successes aren't re-sent (best effort).
func (s *Service) Subscribe(ctx context.Context, userID uuid.UUID, sub PushSubscription) error
// Upsert by endpoint. The endpoint must be https://, max 2048 chars.
func (s *Service) Unsubscribe(ctx context.Context, userID uuid.UUID, endpoint string) error
```

- **Routes:** `GET /api/push/key` → `{publicKey}`, or 404 `push_disabled`. `POST /api/push/subscriptions {endpoint, keys:{p256dh, auth}}`. `DELETE /api/push/subscriptions {endpoint}`.
- **webpush-go:** `Subscriber` = the app base URL (no personal email), `TTL` 3600.
- **`sw.js`:**
  - `push` → `showNotification(title, {body, data:{url}})`;
  - `notificationclick` → `clients.openWindow(url)`.
- **Settings:** a "Browser notifications" switch, only when `/api/push/key` answers. On: request permission → register `/sw.js` → `pushManager.subscribe({userVisibleOnly: true, applicationServerKey})` → POST. Off: unsubscribe → DELETE.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestPushGoneDeletesSubscription`: a fake sender returns gone for sub A and ok for sub B → A is deleted, B is kept.
  - `TestSubscribeValidation`: an `http://` endpoint → `ValidationError`.
  - Config test: only one VAPID key → error.
  - Web: `push toggle hidden when push is disabled`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(notifications): web push with self-generated VAPID keys, dead subscriptions removed`, with a build-log entry.

### Task 14: SMS channel (log only)

**Files**
- Create:
  - `backend/internal/notifications/app/sms.go`
  - `backend/internal/notifications/adapters/logsms/logsms.go`
- Modify:
  - config `SMSEnabled` (`SMS_ENABLED`: true, false or empty);
  - `main.go`, `.env.example`, `render.yaml` (`SMS_ENABLED="false"`).

**Interfaces (produces)**

```go
const KindSMSSend = "notifications.sms"
type SMSJob struct{ UserID uuid.UUID `json:"userId"`; Body string `json:"body"` }
type SMSSender interface { Send(ctx context.Context, phone, body string) error }
func (s *Service) HandleSMS(ctx context.Context, payload json.RawMessage) error
// The phone comes from Store.Phone(user), which reads kyc_cases.phone.
// No phone → log at info and return nil.
```

- **logsms** logs `"sms not delivered (no provider)"` with the `phone` masked to its last 4 and `chars=len(body)`. It never logs the full number.

**Steps**
- [ ] **1. Write the failing test** `TestSMSUsesKycPhoneAndMasksLog`: a fake sender receives the KYC phone. The logsms output (a buffer handler) contains `***4567` and not the full number. No phone → nil and nothing sent.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(notifications): SMS channel behind a port, logged only until a provider is added`, with a build-log entry.

### Task 15: Notes, smoke test and wrap-up

**Files**
- Create: `docs/learning/M5-notes.md`. It covers:
  - the read model and why there's no second table;
  - how the statement reconciles;
  - dedupe keys;
  - required vs optional notifications;
  - how push works (VAPID, the service worker, 410);
  - masking;
  - "why reporting may read every table but never writes";
  - interview questions and known limits.
- Modify: `docs/learning/build-log.md`.

**Steps**
- [ ] **1. Local end-to-end smoke** (dev server and fake bank, as in M4):
  - pay-in from the admin user picker → the run page goes from waiting to the split;
  - the customer dashboard figures;
  - the transactions list, a filter and the detail;
  - receipt PDF, statement CSV and PDF downloaded, with totals checked by hand against the balances;
  - the bell shows salary received and the split summary.
  - Also run: `SELECT entry_id FROM postings GROUP BY 1 HAVING SUM(amount) <> 0` → 0 rows.
- [ ] **2. Run** `make -s test`, plus web lint and build. Expected: all green.
- [ ] **3. Final self-review** of the branch against the Review Focus. Fix with RED→GREEN.
- [ ] **4. Commit** `docs(m5): learning notes and build log`.
- [ ] **5. Deploy notes for the user:**
  - `VAPID_PUBLIC_KEY` and `VAPID_PRIVATE_KEY`: the user runs `go run ./cmd/vapidkeys` locally and pastes the result into Render. Optional; push is off without them.
  - `SMS_ENABLED`: optional.

---

## Tasks from the FR audit (16–23)

These come from checking FR-01 to FR-33 against the built code on 2026-12-08. The "Execution order" table at the top says where each one runs.

### Task 16: Wallet and beneficiary fields (FR-09, FR-12)

**Files**
- Create: `backend/db/migrations/NNNNN_destination_details.sql`. It adds:
  - `wallets.category text NOT NULL DEFAULT 'other' CHECK (category IN ('savings','emergency','rent','bills','education','travel','investment','other'))`;
  - `wallets.description text NOT NULL DEFAULT ''` (≤ 200);
  - `beneficiaries.nickname text NOT NULL DEFAULT ''`, the "Beneficiary name" (≤ 60; the UI shows `nickname || account_name`);
  - `beneficiaries.category text NOT NULL DEFAULT 'other' CHECK (category IN ('family','personal','rent','utilities','education','bills','other'))`;
  - `beneficiaries.narration text NOT NULL DEFAULT ''` (≤ 100);
  - `transfers.narration text NOT NULL DEFAULT ''`.
- Modify:
  - `destinations/domain` (category lists and validators), `destinations/app/wallets.go`, `beneficiaries.go`, the store, queries and handlers;
  - the splitting adapter `InsertTransfer`, which copies the beneficiary narration;
  - `payments/app/transfers.go`: `Payout.Narration` = `transfers.narration`, or "PaySplit salary split" when empty;
  - `web/src/api/wallets.ts`, `beneficiaries.ts`, `pages/Wallets.tsx`, `Beneficiaries.tsx`, `pages/Splits.tsx` (preselect).

**Interfaces (produces)**

```go
type WalletInput struct{ Name, Category, Target, Description string }
func (s *Service) CreateWallet(ctx context.Context, userID uuid.UUID, in WalletInput) (WalletView, error) // category required, else field "category"
func (s *Service) UpdateWallet(ctx context.Context, userID, id uuid.UUID, in WalletInput) (WalletView, error)
// WalletView gains Category, Description.
type BeneficiaryInput struct{ BankCode, AccountNumber, Nickname, Category, Narration string }
func (s *Service) AddBeneficiary(ctx context.Context, userID uuid.UUID, in BeneficiaryInput) (BeneficiaryView, error)
func (s *Service) UpdateBeneficiary(ctx context.Context, userID, id uuid.UUID, nickname, category, narration string) (BeneficiaryView, error)
// Bank and account number can't be edited: delete and add again, which re-runs the account lookup (FR-12 "revalidated").
// BeneficiaryView gains Nickname, Category, Narration, CreatedAt.
```

- **New route:** `PATCH /api/beneficiaries/{id}`.
- **UI:**
  - Both forms get a category select and the optional fields.
  - Two submit buttons: **"Save wallet"** and **"Save and create split rule"**. The second navigates to `/splits?destination=wallet:<id>` (or `beneficiary:<id>`). `NewRule` preselects from that parameter, and when a rule already exists for it, shows "This wallet already has a rule. Edit it below."
  - The beneficiary account number shows masked (`******7890`) with a "Show" toggle.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestWalletCategoryRequired`;
  - `TestBeneficiaryDetailsAndEdit`: nickname, category and narration saved; an unknown category → field error; the PATCH can't change the account number (the field isn't accepted);
  - `TestTransferUsesNarration`: the fake payouts sees the narration;
  - web: `save and create split rule preselects the wallet`, `beneficiary number is masked until Show`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(destinations): wallet and beneficiary categories, description, nickname, narration; save and create rule`, with a build-log entry.

### Task 17: Split rule fixes (FR-02, FR-08, FR-14 to FR-17, FR-19)

**Files**
- Create: `backend/db/migrations/NNNNN_rule_name.sql`. It adds `split_rules.name text NOT NULL DEFAULT ''`, then backfills `name` with the destination label for existing rows.
- Modify: `splitting/app/rules.go`, the store, queries and handlers; `web/src/api/splits.ts`, `pages/Splits.tsx`.
- Create: `web/src/pages/SplitRule.tsx` (route `/splits/rules/:id`).

**Rules**
- `RuleInput` gains `Name` (required, 1–60, trimmed).
- **Priority is validated 1–10:** "Priority must be a whole number from 1 (first) to 10 (last)". Existing rules above 10 keep running, and editing one forces a value from 1 to 10.
- `RuleView` gains `Name`, plus `DestinationCategory` (from Task 16).

**Interfaces (produces)**

```go
type RuleRun struct {
    ExecutionID     uuid.UUID
    CreatedAt       time.Time
    Trigger         string
    Requested       string
    Allocated       string // + Kobo twins
    Outcome         string
    Reason          string
    AvailableBefore string // + Kobo
    TransferStatus  string
    EntryID         *uuid.UUID
}
func (s *Service) Rule(ctx context.Context, userID, id uuid.UUID) (RuleView, error)
func (s *Service) RuleHistory(ctx context.Context, userID, id uuid.UUID) ([]RuleRun, error) // newest 20
```

- `AvailableBefore` is derived as the execution's `available_kobo` minus the allocations of earlier lines (by position). It needs no new column, and FR-19 shows it on skipped lines.
- **Routes:** `GET /api/split-rules/{id}` and `GET /api/split-rules/{id}/history`.

**UI**
- **The rule list:**
  - Filter tabs: All / Active / Paused / Draft.
  - Each row shows name, destination, category, method and value, priority and status.
  - An **Edit** form, inline (name, amount or percent, priority).
  - Each row links to the rule page.
- **Activate** opens a review panel: "Activate rule?" with name, destination, category, method, value and priority, and **Confirm activation** / Cancel. Nothing is sent until Confirm.
- **The rule page** shows the full configuration and the rule's run history. Skipped lines say "Skipped: needed ₦x, ₦y was left".
- **The Splits page:**
  - "Next expected split: {date}, when your salary arrives". The date comes from the salary schedule.
  - "Salary still awaited" when Task 20's `awaiting` is true.
  - A banner when KYC isn't approved: "Finish identity verification to activate rules, run splits and move money" (FR-02), with a link to `/onboarding`.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestRuleNameRequiredAndPriorityRange`: no name → field; priority 11 → field; 10 → OK.
  - `TestRuleHistoryShowsAvailableBefore`: rules ₦60,000 (priority 1) and ₦50,000 (priority 2) on ₦100,000. The rule 2 history shows skipped, with `AvailableBeforeKobo == 4000000`.
  - Web tests:
    - `activate asks for confirmation first`: no POST until Confirm;
    - `filter tabs show only paused rules`;
    - `edit changes priority with a PATCH`;
    - `unverified customer sees the verification banner`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(splitting): rule names, priority 1-10, edit, activation review, status tabs, rule page with history`, with a build-log entry.

### Task 18: Duplicate-safe withdraw and Run Now (FR-11, FR-18)

**Files**
- Create: `backend/db/migrations/NNNNN_request_ids.sql`. It adds `split_executions.request_id uuid` with `CREATE UNIQUE INDEX split_executions_request_key ON split_executions (user_id, request_id) WHERE request_id IS NOT NULL`.
- Modify:
  - destinations `Withdraw`, its handler, and the test;
  - splitting `RunNow`, the store `InsertExecution`, its handler and tests;
  - `web/src/pages/Wallets.tsx` (a confirm step) and `Splits.tsx` (sends the request ID).

**Interfaces (produces)**

```go
func (s *Service) Withdraw(ctx context.Context, userID, id, requestID uuid.UUID, rawAmount string) (WalletView, error)
// Ledger reference "withdraw:<requestID>". If that reference already exists for THIS wallet,
// return the current WalletView with no second move. If it exists for another wallet or user → ErrNotFound.
func (s *Service) RunNow(ctx context.Context, userID, requestID uuid.UUID) (ExecutionView, error)
// Insert with request_id. On a conflict, return the existing execution's view (no second run).
```

- **HTTP:** both bodies require `requestId` (a UUID), otherwise 400 with field `requestId`.
- **UI:**
  - **Withdraw:** amount → **review step** "Move ₦x from {wallet} to your salary account. Fee: ₦0.00" with Confirm and Cancel. `crypto.randomUUID()` is made when the review opens and reused on a retry.
  - **Run Now:** the request ID is made when the preview opens.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestWithdrawSameRequestMovesOnce`: two calls with the same request ID → the wallet balance drops once and there is one entry. 5 parallel calls with the same ID → one move.
  - `TestRunNowSameRequestRunsOnce`: two calls with the same ID → one execution, the same ID returned.
  - Web: `withdraw shows a review with the fee before moving`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat: request IDs make withdraw and Run Now safe to retry; withdraw review step`, with a build-log entry. Remove the "no idempotency key" known limit from `M4-notes.md`.

### Task 19: Wallet and beneficiary detail pages (FR-10, FR-13)

**Files**
- Modify:
  - reporting: `app/destinations.go`, queries, handlers;
  - destinations `GET /api/wallets/{id}` and `GET /api/beneficiaries/{id}`.
- Create: `web/src/pages/WalletDetail.tsx` (`/wallets/:id`) and `web/src/pages/BeneficiaryDetail.tsx` (`/beneficiaries/:id`).

**Interfaces (produces)**

```go
type WalletActivity struct {
    AllocatedKobo int64
    Allocated     string // total ever allocated in
    MovedBackKobo int64
    MovedBack     string // total withdrawn to salary
}
func (s *Service) WalletActivity(ctx context.Context, userID, walletID uuid.UUID) (WalletActivity, error) // ErrNotFound if not theirs
type BeneficiaryActivity struct {
    SentKobo    int64
    Sent        string // successful transfers
    PendingKobo int64
    Pending     string
}
func (s *Service) BeneficiaryActivity(ctx context.Context, userID, beneficiaryID uuid.UUID) (BeneficiaryActivity, error)
```

- **Routes:** `GET /api/wallets/{id}/activity` and `GET /api/beneficiaries/{id}/activity`.

**Pages**
- **Wallet:**
  - name, category, description;
  - target and progress, only when a target is set;
  - balance, total allocated, moved back;
  - the linked rule, with "View or edit rule", or "Create split rule" → `/splits?destination=…`;
  - the 10 most recent transactions (`useTransactions({walletId})`), with "See all" → `/transactions?walletId=…`;
  - Move to salary;
  - edit and archive.
- **Beneficiary:**
  - nickname or account name, category, bank, the account number masked with Show, narration, date added;
  - the linked rule, or "Create split rule";
  - recent transfers (`useTransactions({beneficiaryId})`), each linking to its detail and receipt;
  - edit and delete.
  - No wallet balance is shown.
- The list pages link each item to its detail page.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestWalletActivityTotals`: allocations of ₦30,000 then ₦10,000, a withdrawal of ₦5,000 → allocated 4000000, moved back 500000, which agrees with the ledger balance of 3500000.
  - Another user's wallet → `ErrNotFound`.
  - Web: `wallet page shows totals, target progress and linked rule`, `beneficiary page offers create rule when none exists`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat: wallet and beneficiary detail pages with totals, linked rule and activity`, with a build-log entry.

### Task 20: Share, test pay-in labels, salary awaited (FR-07, FR-08, FR-21, FR-23, FR-32)

**Files**
- Create: `web/src/components/ShareButton.tsx`.
- Modify:
  - `payments/app/salary.go`: `SalaryView` gains `Awaiting bool`;
  - the reporting transaction mapping;
  - the reporting admin salary rows;
  - `Dashboard.tsx`, `TransactionDetail.tsx`, admin pages.

**Rules**
- **Share button:**
  - It uses `navigator.share` when available, otherwise it copies and says "Copied".
  - **Account details** share as text: "Pay my salary into: {bank}, {account number}, {account name}".
  - **Receipt:** fetch the PDF as a blob → `navigator.canShare({files})` ? share the file : download it.
- **Test pay-ins:** a salary payment whose `provider_reference` starts with `SIM-` is a **test pay-in**.
  - In the customer list and detail, the description is "Salary received (test pay-in)".
  - Admin rows get `Test bool` and a "Test" badge.
  - The admin stats `SalaryPaid` stays the total of confirmed receipts, plus a `TestSalaryPaidKobo` share shown under it.
- **Salary awaited:** `Awaiting` = the expected date of the current cycle has passed (Lagos) **and** there is no salary payment since that date. Payments reads its own `salary_payments`.
  - The dashboard shows "Salary expected {date} hasn't arrived yet" instead of any split success.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestSalaryAwaiting` (payments, with a fixed clock): day 5, now the 7th with no payment since the 5th → true. After a payment on the 6th → false. Now the 3rd → false.
  - `TestTestPayInLabelled` (reporting): a `SIM-` reference → "Salary received (test pay-in)". In admin, `Test` is true.
  - Web: `share falls back to copy`, `dashboard says salary still awaited`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat: share account details and receipts, label test pay-ins, show salary still awaited`, with a build-log entry.

### Task 21: Transfer attempts (FR-22, FR-28)

**Files**
- Create: `backend/db/migrations/NNNNN_transfer_attempts.sql`. It adds `transfers.attempts int NOT NULL DEFAULT 0`, `last_attempt_at timestamptz` and `last_error text NOT NULL DEFAULT ''`.
- Modify:
  - `payments/app/transfers.go` (`HandleSendTransfer`) and `ports.go` (`Tx.RecordAttempt`);
  - the store and queries;
  - the reporting transaction mapping and `TxDetail`.

**Rules**
- **Before** each provider call, `RecordAttempt(id, at)` runs `attempts = attempts + 1`, in its own committed transaction, so a crash still counts.
- On an error, `last_error` gets a **safe summary**: "Provider timed out", "Provider error 5xx" or "Rejected: {Monnify message ≤ 120 chars}". Never raw bodies or keys.
- `TxDetail` gains `Attempts int` and `LastAttemptAt *time.Time`.
- A pending transfer with `attempts > 1` gets the status label "Processing (attempt n)", and the API adds `retrying: true`.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestSendAttemptsRecorded`: timeout, then success → `attempts == 2` and `last_error == "Provider timed out"`; the reporting detail shows `Attempts == 2`.
  - Web: `pending transfer with attempts shows Processing (attempt 2)`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(payments): record every transfer attempt and its outcome; show retrying in history`, with a build-log entry.

### Task 22: More notifications (FR-24): verification result, welcome, monthly summary

**Files**
- Modify:
  - `kyc/app`: queue `notifications.notify` on the move to `approved`, `rejected` or `action_required`;
  - `identity/app` email verification: queue a `welcome` email job;
  - notifications: events, the monthly job, templates `welcome.html`, `verification_result.html`, `monthly_summary.html`;
  - `cmd/server/main.go`: seed the monthly job at startup.

**Rules**
- **Verification result:**
  - Event `verification_result`, key `verification_result:<user>:<status>:<kyc updated_at unix>`, **required**.
  - Titles: "You're verified" / "We couldn't verify you" / "We need a bit more from you".
  - No BVN or NIN in the body.
- **Welcome:** sent once, after the email is verified, by identity as an email job. The `email_tokens` consumption makes it one-off. It's a service notice, outside preferences.
- **Monthly summary:**
  - Event `monthly_summary`, optional, key `monthly_summary:<user>:<YYYY-MM>`.
  - It covers the previous Lagos month: salary received, allocated to wallets, sent to beneficiaries, skipped rules, and number of runs.

**Monthly scheduling**

```go
const KindMonthlySummaries = "notifications.monthly_summaries"
func (s *Service) HandleMonthlySummaries(ctx context.Context, payload json.RawMessage) error
// For every customer with a split execution or salary payment in the previous month, enqueue notify (deduped by key).
// Then enqueue itself for the 1st of next month at 08:00 Lagos.
func EnsureMonthlyJob(ctx context.Context, db DBTX, now time.Time) error
// At startup: INSERT a monthly_summaries job for the next 1st 08:00 Lagos only if no queued one exists
// (one statement, INSERT … WHERE NOT EXISTS).
```

- The figures come through a `MonthlyFigures(ctx, user, from, to)` port, implemented in main by the reporting service.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestKycApprovalNotifies`: approve → one notify job, event `verification_result`, required.
  - `TestWelcomeAfterVerify`: verify → a `welcome` email job; verifying again is refused and there's no second welcome.
  - `TestMonthlySummaryOncePerMonth`: run the handler twice for the same month → one notify per customer, and the next run is scheduled for the 1st at 08:00 Lagos.
  - `TestEnsureMonthlyJobIdempotent`: called twice → one queued job.
  - Render tests for the 3 new templates.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(notifications): verification result, welcome email, monthly split summary`, with a build-log entry.

### Task 23: Account closure (FR-25)

**Files**
- Create: `backend/db/migrations/NNNNN_user_closed.sql`. It adds `users.closed_at timestamptz`.
- Modify:
  - identity: app (`CloseAccount`), login (refuses closed accounts), `Authenticate` (rejects sessions of closed users), handlers;
  - `cmd/server/main.go` (the `ClosureCheck` port);
  - reporting admin (a "Closed" status in the user list; not eligible);
  - `web/src/pages/Settings.tsx`: the danger zone;
  - template `account_closed.html`.

**Interfaces (produces)**

```go
type ClosureCheck func(ctx context.Context, userID uuid.UUID) (blocker string, err error)
// "" when closable. Otherwise "Move the money out of your wallets and salary account first"
// or "Wait for your transfers in progress to finish".
// Implemented by reporting: salary balance + wallet balances == 0 and no pending transfers.
var ErrAccountClosed = errors.New("identity: account closed")
func (s *Service) CloseAccount(ctx context.Context, actor domain.User, password string, meta RequestMeta) error
// Customer only. Wrong password → ErrWrongPassword. A blocker → ValidationError{"account": blocker}.
// Otherwise: closed_at = now, delete all sessions, audit "account_closed", email account_closed.
// Records are kept (nothing deleted).
```

- **Route:** `POST /api/auth/me/close {password}`.
- **Login of a closed account** → 403 `account_closed` "This account is closed. Contact support to reopen it."
- **Money arriving after closure:** a salary still sent to the virtual account is **still recorded** (money must never be lost). Admins see it on the user, who shows as closed. Known limit: the Monnify reserved account isn't deactivated.
- **UI:** Settings → "Close account" explains what happens (records kept, sign-in blocked, money must be moved out first), then asks for the password and confirmation.

**Steps**
- [ ] **1. Write the failing tests:**
  - `TestCloseAccountBlockedByBalance`;
  - `TestCloseAccountBlockedByPendingTransfer`;
  - `TestCloseAccount`: zero balances → closed, sessions gone, login → `ErrAccountClosed`, the ledger rows still there, audit and email queued;
  - web: `close account asks for password and explains`.
- [ ] **2. Run.** Expected: FAIL.
- [ ] **3. Implement.**
- [ ] **4. Run.** Expected: PASS.
- [ ] **5. Commit** `feat(identity): account closure that keeps records and requires empty balances`, with a build-log entry.

---

## FR coverage (audit 2026-12-08)

✅ = built in M1–M4. Otherwise the task that closes the gap.

| FR | Status |
|---|---|
| FR-01 Register and verify | ✅ (M1) |
| FR-02 Dashboard and resume onboarding | ✅. The "explain locked actions" banner on Splits and Wallets is Task 17. |
| FR-03 Country and phone | ✅ (M2) |
| FR-04 Identity and liveness | ✅ Nigeria (BVN/NIN + liveness). **International: the config-driven country list is in place, but only Nigeria is enabled.** This was a deliberate scope cut in the main design and goes in the README. The provider OTP step doesn't apply: the Dojah lookup has none. |
| FR-05 Verification status | ✅ (M2) |
| FR-06 Eligibility on the backend | ✅ (M2–M4) |
| FR-07 Salary account | ✅. Share is Task 20. |
| FR-08 Expected salary date | ✅ date and clamping. Expected split date on Splits is Task 17; "salary still awaited" is Task 20. |
| FR-09 Wallets | ✅ name and target. Category and description, and "Save and create split rule", are Task 16. |
| FR-10 Wallet detail | Task 19 |
| FR-11 Wallet → salary | ✅ move. Review step with fee, and duplicate-safe requests, are Task 18. |
| FR-12 Beneficiaries | ✅ lookup. Name, category, narration, edit, "Save and create rule" and masking are Task 16. |
| FR-13 Beneficiary detail | Task 19 |
| FR-14 Create rule | ✅. Rule name and preselected destination are Tasks 16 and 17. |
| FR-15 Allocation and priority | ✅ algorithm. **Priority 1–10** and editing priority in the UI are Task 17. |
| FR-16 Review and activate | Task 17 (activation review) |
| FR-17 Manage rules | Task 17 (status tabs, edit, rule page with history) |
| FR-18 Auto and manual split | ✅ (M4). Duplicate-safe Run Now is Task 18. |
| FR-19 Insufficient funds | ✅. "Available" shown on skipped lines is Task 17. |
| FR-20 Split history | Task 5 |
| FR-21 Dashboard | Tasks 3, 4, 20 |
| FR-22 Transaction history | Tasks 1, 3, 4, 21 |
| FR-23 Detail and receipts | Tasks 1, 2, 4, 20 |
| FR-24 Notifications | Tasks 10, 11, 22 (plus 12–14 for in-app, push and SMS) |
| FR-25 Profile and settings | Tasks 9, 23 |
| FR-26 Access control | ✅, plus 404 and 403 tests in Tasks 3 and 6 |
| FR-27 Ledger | ✅ (M3) |
| FR-28 Duplicates and failures | ✅ (M4). Recorded attempts are Task 21. |
| FR-29 Admin access | ✅ (M1). Logging admin views of a customer is Task 6. |
| FR-30 Users | Task 6 |
| FR-31 Salary and destinations | Task 6 (status filter, categories, masking) |
| FR-32 Pay-ins | Tasks 7, 8, 20 (test labels) |
| FR-33 Admin settings | Task 9 |
