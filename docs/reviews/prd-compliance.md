# PaySplit: PRD compliance review

Reviewed on 2026-12-10 against PRD v1.2 (FR-01 to FR-33 and section 11, the non-functional requirements) and the Full Stack assessment brief. I read the code rather than trusting comments, and I ran both test suites:

- **Go:** `go test ./...` with `TEST_DATABASE_URL` set. All 37 packages pass, with 366 test functions. I checked that the database tests really run and aren't skipped: `TestAutoSplitRunsOncePerSalary`, `TestConcurrentRunsNeverOverAllocate` and `TestSendTimeoutThenRetryPaysOnce` all run with `-v` and print PASS.
- **Web:** `npx vitest run` passes 137 of 137 tests in 12 files.
- **Live site:** `https://paysplit-5kze.onrender.com/healthz` answered `200 {"status":"ok","db":"ok"}`.

## Status since this review

This is the review as written, before its findings were fixed. What changed afterwards, all on 2026-12-10:

| Gap below | Now |
|---|---|
| 1. Run Now could split a salary twice (FR-18) | **Fixed.** Each salary payment is split once, by the automatic split or Run Now, and the database enforces it |
| 2. No demo video | **Done.** Provided with the submission |
| 3. Payouts and pay-ins simulated on the live site | **Unchanged, on purpose.** The reasons are in the README |
| 4. Two KYC statuses never reached (FR-05) | **Fixed.** A rejected customer can ask for a review; an admin can ask a customer to verify again or decline the review |
| 5. No "provisioning failed" state (FR-07) | **Fixed.** The customer is told, and can try again |
| 6. Audit log missed customer changes (FR-26) | **Fixed.** Beneficiary and rule changes are audited |
| 7. Confidential PDFs not in `.gitignore` | **Fixed** |
| 8. README counts out of date | **Fixed** |
| 9–11. Link to the existing rule, admin salary payment page, fees not in the ledger | **Open**, low cost |

With these, FR-05, FR-07, FR-18 and FR-26 are implemented: 29 implemented, 4 deliberately simplified, 0 missing.

## Verdict

PaySplit is a strong, honest build. Every FR has working code behind it. The money core is the best part, and it's the part the brief grades hardest:

- integer kobo, with percentages rounded down;
- a double-entry ledger that is checked at commit and can't be edited;
- `UNIQUE` constraints, row locks and request IDs, so nothing runs twice;
- transfer status that only moves forward, plus reconciliation.

All of it is backed by real-Postgres tests. Nothing is missing outright.

The risks are elsewhere:

1. **Run Now can split the same salary twice.** After the automatic split, Run Now applies the active rules again to whatever is left of that salary, so a fixed beneficiary can be paid twice in one pay cycle. The dashboard even offers it. This is the one real correctness gap against the PRD.
2. **The live payments aren't real provider calls.** On the live site, the pay-in and every payout outcome are signed webhooks the server sends itself, and payouts never call Monnify at all. The brief says payments must use real sandboxes, not mocks. The README explains why, and its reasons are sound, but a grader may still mark it down.
3. **The demo video doesn't exist yet**, and it is a required deliverable.

Smaller gaps:

- two KYC statuses that the code never reaches;
- no "provisioning failed" state for the salary account;
- the audit log doesn't cover the customer's beneficiary and rule changes;
- README test counts are out of date;
- the confidential PDFs aren't in `.gitignore`.

## FR-by-FR

Status key: **Impl** = Implemented; **Partial** = Partially implemented; **Simplified** = Deliberately simplified, with the reason written down in the docs.

Paths are relative to the repo root: `be/` means `backend/internal/` and `web/` means `web/src/`.

| FR | Requirement (my words) | Status | Evidence | Tests |
|---|---|---|---|---|
| 01 | Register with first and last name, email, password and confirm password; rules shown and enforced; duplicates handled safely; verify email by an expiring link; resend with a rate limit; no onboarding until verified | Impl | `be/identity/app/register.go:19` (Register; a duplicate gets an email, never an error), `:86` (all fields validated), `:106` (password and confirm), `:119` (VerifyEmail), `:152` (resend with throttle); `be/identity/app/login.go:90` (unverified customer can't sign in); `web/auth/validation.ts:4-9`, `web/pages/Register.tsx:62-65` (live checklist) | `TestRegisterValidationCollectsAllFields`, `TestRegisterDuplicateDifferentCase`, `TestRegisterConcurrentSameEmail`, `TestVerifyEmailExpired`, `TestVerifyEmailTokenReuse`, `TestResendRateLimited`, `TestLoginUnverified`; web `auth.test.tsx:20,29,55,86` |
| 02 | Dashboard after verification; shows what onboarding is left; resume without redoing steps; configuration allowed before KYC, money blocked, with an explanation | Impl | `be/kyc/domain/case.go:128-140` (`NextStep` comes from the steps already passed); `web/pages/Dashboard.tsx` (Complete Onboarding strip and popover, `:147`); Splits verification banner | `TestStepOrder`, `TestProfileEditableUntilApproved`; web `onboarding.test.tsx:28` (resumes), `dashboard.test.tsx:40,65,131`, `splits.test.tsx:148,280` |
| 03 | Country and phone are required; phone checked against the country's format; both saved | Impl | `be/kyc/domain/phone.go:16-41` (country table, Nigerian format, E.164); `be/kyc/app/profile.go:39` (saved and audited) | `TestNormalizePhone`, `TestSaveProfileNormalizesPhoneAndAudits`, `TestSaveProfileValidation`; web `onboarding.test.tsx:34,60` |
| 04 | Nigeria: choose BVN or NIN, then liveness; international fields per country; retries; approved only after every check passes | Simplified | Nigeria only. `be/kyc/app/identity.go`, `be/kyc/app/selfie.go:26-100` (Dojah liveness and face match; approved only on a pass, `case.go:100-106`; 3 attempts). International is shown but disabled (`web/pages/onboarding/IdentityStep.tsx`). Documented in the README ("Limits") and the build log (M5 FR audit, M6 steps 1 and 14) | `TestIdentityPassesNIN`, `TestIdentityDOBMismatchThenRetryPasses`, `TestSelfieNotLive`, `TestSelfieFaceMismatch`, `TestSelfieThreeFailuresRejected`, `TestSandboxIdentity`/`TestSandboxSelfie` (opt-in); web `onboarding.test.tsx:72,157,184` |
| 05 | The full status set (including Pending review and Re-verification required); provider statuses mapped consistently; clear next step; identity data masked | Partial | All 7 statuses are defined (`be/kyc/domain/status.go:15-23`), but nothing ever sets `pending_review` or `reverification_required`. The comments say "reached in M5", but M5 never built that admin action. A rejected customer can only be told to contact support, and no tool exists to reopen their case. Masking: `be/kyc/domain/mask.go` | `TestCaseHappyPath`, `TestIdentityFailuresThenRejected`, `TestMasking`, `TestKycStatusCheck`; web `dashboard.test.tsx:81,92` |
| 06 | The backend checks every restricted action; a direct API call can't skip it; saved setup doesn't run without eligibility; KYC doesn't bypass balance checks | Impl | `be/kyc/app/eligibility.go:34-47` (one decision point); `be/kyc/adapters/http/eligibility.go:16` (middleware); wired in `backend/cmd/server/main.go` for rule activation, Run Now, withdrawals and pay-ins (eligible = KYC approved and the account isn't closed); balance is checked separately under a lock | `TestRequireEligible`, `TestEligibility`, `TestSplittingOverHTTP`, `TestDestinationsOverHTTP`, `TestPayInRequiresSalaryAccount`; web `splits.test.tsx:95,148` |
| 07 | Virtual account provisioned after KYC; name, number and bank shown; copy and share; payments credited to the right user once; failed or pending provisioning shown with a next step | Partial | `be/kyc/app/selfie.go:86` queues provisioning in the approval transaction; `be/payments/app/provision.go:18`; `be/payments/app/money_in.go:81` (receive); `UNIQUE(provider, provider_reference)` in `backend/db/migrations/00007_payments_money_in.sql:28`. **Gap:** `be/payments/app/account.go:32-41` only knows `pending` and `ready`. If the provision job runs out of retries (`be/platform/jobs/worker.go:68`), the customer sees "being set up" forever, with no failed state and no next step | `TestProvisionCreatesAccountOnce`, `TestProvisionProviderDownRetries`, `TestWebhookCreditsOnce`, `TestConcurrentDuplicateWebhooksCreditOnce`, `TestUnknownAccountCreditsNobody`, `TestSalaryAccountPendingThenReady`; web `money.test.tsx:25,43`, `transactions.test.tsx:229,252,264` |
| 08 | Salary day 1–31; clamped to the last day of short months; shown on the dashboard and the Splits page; an estimate only, never a trigger; "salary awaited" when late | Impl | `be/payments/domain/salary.go:35` (`NextExpectedDate` with clamping), `:49` (`CycleDate`), `:58` (`Awaiting`); `be/payments/app/salary.go:70`. Auto-splits are started only by a received payment (`money_in.go`) | `TestNextExpectedDate`, `TestValidateSalaryDay`, `TestSalaryAwaiting`, `TestSalaryDayRange`; web `onboarding.test.tsx:226`, `transactions.test.tsx:275` |
| 09 | Wallet: name, category (8 values), optional target and description; starts at 0; Save, or Save and create rule; one rule per wallet; can't silently delete a funded wallet | Impl | `be/destinations/app/wallets.go:100` (create), `:126` (edit), `:152-166` (archive refused unless the balance is 0); `backend/db/migrations/00011_destination_details.sql`; one rule per wallet enforced by `00010_splitting.sql:23`. If a rule exists, the form says so (`web/pages/Splits.tsx:363-366`) and the wallet page links to it | `TestWalletCategoryRequired`, `TestWalletValidation`, `TestArchiveWallet`, `TestOneRulePerDestination`; web `money.test.tsx:56,87,119,135` |
| 10 | Wallet detail: balance, target progress, total allocated, total moved back, linked rule, recent activity | Impl | `be/reporting/app/destinations.go:30` (totals come from the ledger); `be/destinations/domain` (`Progress`); `web/pages/WalletDetail.tsx` | `TestWalletActivityTotals`, `TestProgress`, `TestGetWalletAndBeneficiary`; web `destinations.test.tsx:43,84` |
| 11 | Move money from a wallet back to salary: review with fee, balance checked, recorded as an internal move, safe to repeat | Impl | `be/destinations/app/wallets.go:179` (both locks, request ID); `be/destinations/adapters/postgres/store.go:185` (wallet → salary ledger entry); KYC guard in `main.go`; `web/components/Withdraw.tsx` (review showing "Fee: ₦0.00") | `TestWithdrawToSalary`, `TestConcurrentWithdrawsCannotOverdraw`, `TestWithdrawSameRequestMovesOnce`, `TestWithdrawValidationAndOwnership`; web `splits.test.tsx:381,394` |
| 12 | Beneficiary: name, category (7), bank, account number, name lookup before saving, optional narration; Save or Save and create rule; masked; bank details checked again on change; removing keeps history | Impl | `be/destinations/app/beneficiaries.go:61-94` (lookup required), `:125` (edit can't change the account; a new account means a new beneficiary, so it is looked up again), `:165` (soft delete) | `TestResolveAndAddBeneficiary`, `TestBeneficiaryValidation`, `TestBeneficiaryDetailsAndEdit`, `TestDeletedDestinationKeepsLabel`; web `money.test.tsx:162,187,206` |
| 13 | Beneficiary detail: category, bank, masked number, name, narration, date added, linked rule, transfers with receipts, no balance | Impl | `web/pages/BeneficiaryDetail.tsx`; `be/reporting/app/destinations.go:39` | `TestBeneficiaryActivityTotals`; web `destinations.test.tsx:65`, `money.test.tsx:223` |
| 14 | Rule: name, destination type and destination, method, value, priority; one rule per destination; destination pre-chosen when starting from a wallet or beneficiary; review before activating; can't run until eligible | Impl | `be/splitting/app/rules.go:135` (create), `:115` (priority 1–10); partial unique indexes in `00010_splitting.sql:23-24`; `web/pages/Splits.tsx:227` ("has a rule" marker) | `TestCreateAndListRules`, `TestRuleValidation`, `TestOneRulePerDestination`, `TestRuleNameRequiredAndPriorityRange`; web `splits.test.tsx:49,109,139` |
| 15 | Fixed or %; % of the original salary, and the base doesn't shrink as rules run; priority 1 to 10, ascending, ties go to the older rule; total never exceeds what's available | Simplified | `be/splitting/domain/plan.go:53-92` (order, `big.Int` rounding down, full or skip). For the **automatic** split, the base is the salary payment (`execute.go:199`). For **Run Now**, the base is the current salary balance (`execute.go:241-246`). That choice is written down in `docs/learning/M4-notes.md:27` | `TestPlanPriorityAndTies`, `TestPlanPercentOfBase`, `TestPlanAvailableBelowBase`, `TestPlanRoundsDown`, `TestPlanNeverExceedsAvailable`, `TestPlanHugeBaseDoesNotOverflow` |
| 16 | Review shows the whole rule; explicit confirmation; invalid values block it; saving a draft moves no money; can edit or cancel | Impl | `web/pages/Splits.tsx` (modal sentence plus Activate or Save as draft; the table asks before activating); `be/splitting/app/rules.go:189` (status change, KYC guard) | web `splits.test.tsx:49,81,95,109,160,246` |
| 17 | List shows name, destination, method, priority and status; All/Active/Paused/Draft tabs; rule page with history; edit, pause, resume, delete; deleting keeps history | Impl | `be/splitting/app/rules.go:121,165,189,215,247`; soft delete; `web/pages/SplitRule.tsx` | `TestUpdatePauseAndOwnership`, `TestRuleHistoryShowsAvailableBefore`; web `splits.test.tsx:176,262,414,436` |
| 18 | Auto split on confirmed salary, only once per payment; only active rules; each line recorded; pending isn't counted as success; Run Now with a preview; never allocate the same funds twice; **Run Now must not split the same salary payment again** | Partial | Auto: queued in the salary transaction, protected by `UNIQUE(salary_payment_id) WHERE trigger='auto'` (`00010_splitting.sql:40`); `execute.go:194-204`. Run Now: lock plus request ID (`execute.go:224-246`, `00013_request_ids.sql:7`); preview at `execute.go:160`. **Gap:** Run Now takes the whole salary balance as its base, so after an automatic split it applies the rules again to the rest of that same payment. A ₦100,000 fixed rule to Mum can be paid twice in one cycle. The dashboard offers Run Now whenever money is left and a rule is active (`be/reporting/app/dashboard.go:54`) | `TestAutoSplit`, `TestAutoSplitRunsOncePerSalary`, `TestConcurrentRunsNeverOverAllocate`, `TestRunNowSameRequestRunsOnce`, `TestPreviewMatchesRunNow`; web `splits.test.tsx:293,317`. No test covers "Run Now after an auto split of the same payment" |
| 19 | Skip, never part-fill; record requested and available amounts; keep going with later rules; overall Successful/Partial/Failed/Pending; the remainder stays in salary; rounding never exceeds what's available | Impl | `plan.go:79-92`; `execute.go:117-136` (status worked out when read); `available_before` in rule history | `TestPlanSkipsWithoutPartialFill`, `TestRuleHistoryShowsAvailableBefore`, `TestHistoryBreakdown`, `TestArchivedDestinationSkipped` |
| 20 | History of runs: date, amount, wallets total, beneficiaries total, remainder, status; breakdown per rule with reason; stays correct after a rule is edited | Impl | `execute.go:138-155`; priority and label stored on each line (`00015_split_line_priority.sql`); `web/components/SplitRun.tsx` | `TestHistoryBreakdown` (still shows the old priority after an edit), `TestOldRuleAbovePriorityTenStillSplits`; web `splits.test.tsx:335` |
| 21 | Dashboard: account and balance, salary this month, allocated, wallet total, remainder, expected dates, recent splits and transactions, prompts; pending isn't shown as success; copy and share; Run Now when eligible | Impl | `be/reporting/app/dashboard.go:41-71` (all figures come from the ledger; only bank-paid transfers count as allocated); cash flow at `:71`; `web/pages/Dashboard.tsx` | `TestDashboardFigures`, `TestCashFlow`; web `transactions.test.tsx:137,170,184,213,229`, `dashboard.test.tsx` (9 tests) |
| 22 | One history of every movement type, fees and reversals included; filters for type, status, destination and dates; search; statements in CSV and PDF; failed and reversed rows stay visible; no duplicate rows | Simplified | `be/reporting/app/transactions.go:72` (read straight from the ledger, keyset paging, literal search). **Fees are never recorded**: PaySplit absorbs the provider's ₦35, as the README "Limits" section and the M4 design "Non-goals" say | `TestTransactionTypesAndDirections`, `TestTransactionFilters`, `TestTransactionPaging`, `TestFailedTransferShowsRefund`, `TestTransferLifecycleInList`; web `transactions.test.tsx:33,45,51,68` |
| 23 | Detail page with reference, type, amount, status, source, destination, rule or run, provider reference, fee; an uncertain result isn't shown as failed; receipts only for successful transactions; statements reconcile | Impl | `be/reporting/app/transactions.go:117`, `statement.go:63-108` (receipt only when successful); `be/reporting/adapters/pdf`; `web/pages/TransactionDetail.tsx:55` | `TestTransactionDetail`, `TestReceiptOnlyWhenSuccessful`, `TestStatementReconciles`, `TestStatementCSVEscapesFormulas`, `TestStatementPDF`, `TestReceiptPDF`; web `transactions.test.tsx:86,103,117,281` |
| 24 | Notification preferences; emails for welcome and verify, verification result, salary received, a receipt per payout, failed transfer, monthly summary; required notices kept apart from optional ones; no duplicates; no sensitive data | Impl | `be/notifications/app/notify.go:134-143` (one notify job per event, unique key, `adapters/postgres/store.go:46`), `preferences.go:10-20` (required events), `monthly.go:50`; web push; SMS goes through a port with a log-only adapter (documented) | `TestNotifyTwiceSendsOnce`, `TestRequiredEventIgnoresPreference`, `TestMonthlySummaryOncePerMonth`, `TestKycApprovalNotifies`, `TestWelcomeAfterVerify`, `TestTransferSuccessQueuesReceipt`, `TestRenderAllTemplates`; web `settings.test.tsx:126,141,151`, `notifications.test.tsx:18` |
| 25 | Profile, verification status, salary account and copy, salary day; sensitive changes confirmed; closing the account keeps records | Impl | `be/identity/app/profile.go:26,62` (password change needs the current password); `closure.go:26` (password plus an empty balance; nothing deleted); `web/pages/Settings.tsx` | `TestUpdateProfile`, `TestChangePassword`, `TestCloseAccount`, `TestCloseAccountBlockedByBalance`; web `settings.test.tsx:31,48,63,80,104` |
| 26 | Owner-only access to every resource; masking; no secrets in the client or logs; sensitive actions auditable; unauthorised access refused | Partial | Ownership: another customer's IDs return 404. `RequireRole` on admin routes; masking on the server (`be/shared/mask/mask.go:8`); CSP and cross-origin protection (`be/platform/httpserver/security.go:23,66`); HMAC webhooks. **Gap:** the audit log (`audit_events`) covers auth, KYC and admin views, but not adding or editing a beneficiary, rule activation, Run Now or withdrawals. The ledger and run tables record the money, but nobody can see who changed payout details, or when | `TestOtherCustomersTransactionIs404`, `TestAdminRoutesForbidCustomers`, `TestCrossSitePostRejected`, `TestSecurityHeaders`, `TestBadSignatureRejected`, `TestAttemptErrorSummaries` (no secrets in errors) |
| 27 | Double-entry ledger; unique references; movement types told apart; entries balance; reversals are new entries; balances come from the ledger | Impl | `backend/db/migrations/00006_ledger.sql:28` (unique reference), `:47-56` (no edits), `:76` (deferred balance trigger); `be/ledger`; no stored balances | `TestPostAndBalance`, `TestUnbalancedRejectedByDatabase`, `TestLedgerAppendOnly`, `TestDuplicateReference`, `TestEntryValidateOverflow`, `TestSuccessThenReversedReturnsMoney` |
| 28 | Unique salary reference; never two auto runs; a unique idempotency reference per transfer; retries never pay twice; uncertain results checked before a retry; failures leave balances correct; attempts recorded; everything traceable | Impl | `be/payments/app/transfers.go:57-100` (attempt counted before the call; a duplicate reference means read the status), `:157-200` (forward-only under a row lock); reconciliation backs off for 24 h; `00014_transfer_attempts.sql` | `TestSendTimeoutThenRetryPaysOnce`, `TestDisburseDuplicateReadsStatus`, `TestLateFailureAfterSuccessIgnored`, `TestPendingTransferQueuesCheckThenFailureReturnsMoney`, `TestCheckTransferSettlesFromStatus`, `TestSendAttemptsRecorded`, `TestSandboxPayoutContract` (opt-in) |
| 29 | Separate admin area; admin sign-in; forgot and reset password; sessions protected; admin access and actions logged; customers locked out | Impl | `be/identity/adapters/http/handlers.go:46-48`; `password_reset.go:38-40` (admin reset link); `login.go:102-112` (`admin.login_succeeded` audited); 30-minute idle timeout for admins; `web/App.tsx:59-67` | `TestAdminLoginAndMe`, `TestCustomerCannotUseAdminLogin`, `TestAdminCannotUseCustomerLogin`, `TestForgotPasswordAdminGetsAdminLink`, `TestAuthenticateAdminIdle30m`, `TestAdminViewIsAudited`; web `admin.test.tsx:246`, `auth.test.tsx:225` |
| 30 | Totals for all, verified and unverified users and confirmed salary; search; open a user; only verified users with an account can take a pay-in, with the reason shown | Impl | `be/reporting/app/admin.go:168-226`; eligibility reason in SQL; `web/pages/admin/AdminUsers.tsx`, `AdminUser.tsx` | `TestAdminStatsAndEligibility`, `TestAdminStatsPending`, `TestAdminUserColumns`; web `admin.test.tsx:67,96,108,140,193` |
| 31 | Every salary payment on the platform, with filters; provider reference; a user's destinations (masked), rules and run outcomes; history kept | Impl | `be/reporting/app/admin.go:226`; admin routes in destinations and splitting; `web/pages/admin/AdminSalaryPayments.tsx:33-46` (provider reference shown in the row; there is no separate detail page) | `TestAdminSalaryPaymentsFilter`, `TestAdminUserMasksAccounts`; web `admin.test.tsx:212` |
| 32 | Pay in to an eligible user **through the provider**, using the provider's event flow; review the rules first; record the run (admin, amount, time, reference, result); never claim success early; test money kept apart from real | Simplified | `be/payments/app/money_in.go:162` builds a Monnify-shaped webhook, signs it with the Monnify secret and sends it through the real handler; `00016_admin_pay_ins.sql` (append-only run record); `be/reporting/app/payins.go:85` (status worked out step by step); `SIM-` label everywhere. Why: the Monnify sandbox has no API to pay into an account (README, "What's real and what's simulated") | `TestPayInCreditsThroughWebhookPath`, `TestPayInIsRecorded`, `TestPayInRunView`, `TestTestPayInLabelled`; web `admin.test.tsx:118,204` |
| 33 | Admin edits first name, last name and phone; changes or resets password; changes audited | Impl | `be/identity/app/profile.go:26` (phone for admins only, `profile_updated` audited), `:62`; `web/pages/admin/AdminSettings.tsx` | `TestUpdateProfile`, `TestProfileAndPasswordRoutes`; web `settings.test.tsx:96`, `admin.test.tsx:234` |

**Counts:**

| Status | FRs |
|---|---|
| Implemented | 25 |
| Partially implemented | 4 (FR-05, FR-07, FR-18, FR-26) |
| Deliberately simplified, documented | 4 (FR-04, FR-15, FR-22, FR-32) |
| Missing | 0 |

### Non-functional requirements (PRD section 11)

| Area | Status | Notes |
|---|---|---|
| Security and privacy (11.1) | Met | BVN/NIN are never stored, only a keyed hash and the last 4 digits; the selfie isn't kept; Argon2id passwords; only a hash of each session token is stored; strict cookies and CSP; secrets live only in env vars, and production refuses to start without its keys (`TestLoadProductionRequires*`). Gap: customer audit coverage, see FR-26 |
| Financial reliability (11.2) | Mostly met | Idempotent events and requests; duplicate and late events handled; status only moves forward; reconciliation before a retry. Gap: Run Now on a salary that was already split (FR-18) |
| Performance and accessibility (11.3) | Met | Loading, empty and error states on every page; labelled fields; skip link; focus-trapped modals; ARIA tablists; money never shown by colour alone; the mobile layout stacks rows. Note: the Figma `cta` blue is about 2.6:1 against white, below WCAG AA, and the build log admits it (M6 step 6) |
| Regional adaptability (11.4) | Partial | The country table is data-driven (`be/kyc/domain/phone.go:16`), but only Nigeria and NGN exist |
| Ledger, audit, notifications | Met | See FR-24, FR-27 and FR-29 |

## Brief deliverables

| Deliverable | Status | Evidence |
|---|---|---|
| Code repository with a clear README (setup, run, approach) | Present | `README.md`. It is thorough, but its test counts are out of date: it says "Web: 88 tests" when there are 137, and the M6 log says 137 too |
| Working deployment on a free host | Present | Render plus Neon; `/healthz` returned 200 on 2026-12-10 |
| Demo video, 3 to 5 minutes | **Missing** | `demo-video/` is empty. The README still says "link added at submission". A script is ready at `docs/DEMO-SCRIPT.md` |
| Tool-choice write-up (required) | Present | `docs/TOOL-CHOICES.md`: languages, libraries, each sandbox (with Paystack rejected and why), platforms |
| Real sandboxes for auth, KYC and payments, not mocked | Partial | KYC (Dojah), email (Brevo), virtual accounts and name lookup (Monnify) are real. The **pay-in and payouts are simulated on the live site**, and payouts don't call Monnify at all (`backend/cmd/server/main.go`: `payments.Payouts = &fakebank.Payouts{}` when `PAYOUTS_SIMULATED`). This is documented with reasons, and a real payout adapter passes an opt-in sandbox contract test |
| Matches the Figma | Mostly | Rebuilt screen by screen in M6. Every difference is listed with a reason in the build log, and no pixel-by-pixel comparison was done |
| Smaller correct slice over a large broken one | Met | Everything is green. The scope is large, but the core is tested hardest |

## Gaps, ranked by grading and interview cost

1. **Run Now can split the same salary payment twice (FR-18, FR-15).**
   - *Cost:* high. It breaks a stated rule and contradicts the "never twice" story the README tells. An interviewer who asks "what does Run Now do after the auto split?" will find it.
   - *Smallest fix:* make Run Now split only salary payments that have no execution yet. In `be/splitting/app/execute.go:241-246`, set the base to the sum of those payments, not the whole balance. In `be/reporting/app/dashboard.go:54`, show Run Now only when such a payment exists.
   - Add a test: an auto split, then Run Now, gives `ErrNothingToSplit`.
   - If leaving it as is was a deliberate choice, write the ruling into the build log and the README.
2. **No demo video.**
   - *Cost:* high. It is a required deliverable.
   - *Fix:* record it from `docs/DEMO-SCRIPT.md`, then put the link in the README and remove the placeholder.
3. **Payouts and pay-ins are simulated on the live site (brief: "not mocked"; FR-32 says "through the provider").**
   - *Cost:* medium to high, depending on the grader. The README explains it well.
   - *Smallest fix:* build option B from the build log (M6 step 1). Send each payout to Monnify for real, so the request and the duplicate-reference check happen against the sandbox, and simulate only the result webhook while the OTP blocks it.
   - Also show the `go test -tags sandbox` contract run in the demo video.
4. **KYC statuses Pending review and Re-verification required are never reached (FR-05).**
   - *Cost:* medium. The M2 docs promised these for M5, and M5 never built them, so it reads as a forgotten item.
   - *Smallest fix:* add an admin action on the user page that sets `reverification_required` and resets the attempt counters, so a rejected customer can be let back in. Write it into the build log, or else record a ruling that it was left out.
5. **The salary account can't show that provisioning failed (FR-07).**
   - *Cost:* medium. If the job dies, the customer sees "being set up" forever.
   - *Smallest fix:* in `be/payments/app/account.go:32`, return `failed` when the provision job is dead (or after N hours) with "Contact support". Add a retry button, or an admin "retry provisioning" action.
6. **The audit log misses the customer's own sensitive actions (FR-26, PRD 11.1).**
   - *Cost:* low to medium.
   - *Smallest fix:* write an `audit_events` row when a beneficiary is added, edited or removed, and when a rule is activated, paused or deleted. Run Now and withdrawals are already traceable in the ledger.
7. **The confidential PDFs aren't in `.gitignore`.**
   - *Cost:* low, but leaking them would be serious.
   - *Fix:* add `Copy of *.pdf` (or `*.pdf`) to `.gitignore`.
8. **README counts are out of date** ("Web: 88 tests"; "about 360" Go tests, while there are 366 functions).
   - *Cost:* low, but a grader will notice the mismatch.
   - *Fix:* update the numbers in the Tests section.
9. **"A rule already exists" only tells the customer to go and find the rule (FR-09, FR-12, PRD 10.7).**
   - *Cost:* low.
   - *Fix:* at `web/pages/Splits.tsx:363-366`, make the rule name a link to `/splits/rules/:id`, or open its edit modal.
10. **No detail page for an admin salary payment (FR-31).**
    - *Cost:* low. The row already shows the provider reference and the customer.
    - *Fix:* link each row to its pay-in run page, or to a small detail view.
11. **Transfer fees aren't in the ledger (FR-22, FR-23).**
    - *Cost:* low. This is documented. If asked, the answer is "the platform absorbs them, which is a business choice".

## Deviations and extras

### Beyond the PRD or brief, with documentation

- Web push with self-generated VAPID keys, an SMS port with a log-only adapter, and an in-app notification bell. Build log: M5 Tasks 12–14.
- Account closure with a balance check and records kept (M5 Task 23).
- "Remember me" sessions (M6 step 6).
- A cash-flow chart endpoint (M6 step 8).
- A landing page (M6 steps 4 and 5).
- A setup checklist wizard (M6 step 18).
- Transfer attempt tracking with safe error summaries (M5 Task 21).
- CSV formula-injection escaping (M5 Task 2).
- Architecture test enforcing which contexts may import which (`be/architecture_test.go`).
- A failure trigger for demos: an amount ending in 13 kobo fails (`be/payments/app/transfers.go:145`). This is in the README.

### Deviations from the PRD

| Deviation | Documented? |
|---|---|
| Nigeria only; international KYC disabled | Yes: README, build log M5 FR audit and M6 step 14 |
| Run Now base is the current balance, not the original salary | Yes: `docs/learning/M4-notes.md:27`. Its consequence, re-splitting a salary's remainder, is **not** written down |
| Pay-in and payout outcomes simulated | Yes: README and TOOL-CHOICES; build log M6 step 1 (option A was chosen) |
| Fees not charged or recorded | Yes: README and M4 design |
| Wallets exist only in the ledger (one pooled provider balance) | Yes: README "Money" |
| SMS sends nothing | Yes: README and build log M5 Task 14 |
| Pending review and Re-verification required statuses | **No.** Promised for M5 in the M2 notes and design, never built, and no later ruling. M6 step 1 even says "all 33 FRs are built" |
| Old rules can keep priority up to 999 although new rules are 1–10 | Yes: build log, M5 final review, fix 1 |
| Figma changes (no tiers, no expected salary amount, the "Last Salary" column, "Do this later" instead of "Skip", disabled International card, the `cta` contrast) | Yes: build log M6 steps 6–18 and `docs/superpowers/specs/2026-12-09-ui-figma-design.md` |
| A customer's phone can be changed only through verification | Yes: build log M5 Task 9 |
