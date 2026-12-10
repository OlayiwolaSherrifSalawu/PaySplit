# PaySplit demo video script

**Purpose.** A 3–5 minute walkthrough of PaySplit for the assessment, recorded automatically with Playwright and narrated by a text-to-speech voice. It follows one new customer from the landing page to their first automatic salary split, with the admin paying the salary in from a separate browser.

**Target length.** About 4 minutes 40 seconds of video. Narration is about 650 words, roughly 4 minutes 20 seconds at 150 words per minute; the rest is holds and screen actions.

**Base URL.** `http://localhost:8081` (every `Screen:` line below uses it).

---

## Demo kit values (sandbox only, no real person's data)

| Item | Value |
|---|---|
| Customer name | First Name `John`, Last Name `Musa` (the dev KYC fake only matches John Musa) |
| Email | `demo+<unix timestamp>@paysplit.test`, fresh for each take |
| Password | `Salary2026!x` |
| Phone | `08031234567` |
| ID method | NIN `70123456789` |
| Date of birth | `1982-01-01` |
| Payday | `25th` |
| Wallet 1 | Name `Rent`, Category `Rent` |
| Wallet 2 | Name `Savings`, Category `Savings` |
| Beneficiary | Bank `GTBank`, Account number `1234567890`. The lookup returns **Ahamad Musa**. Category `Family`, Name (optional) `Mum` |
| Rule 1 | `Rent`: wallet Rent, Fix Amount `120000`, Priority `1` |
| Rule 2 | `Savings`: wallet Savings, Percentage `15`, Priority `2` |
| Rule 3 | `Mum`: beneficiary Mum, Fix Amount `50000`, Priority `3` |
| Salary pay-in | `350000` |
| Admin | `admin@paysplit.test` / `<your-admin-password>` (local demo database only) |

**Why that bank account resolves.** With no Monnify keys, the server uses the fake bank (`backend/internal/payments/adapters/fakebank/fake.go`). Its bank list is Access Bank (044), GTBank (058) and Wema Bank (035). `ResolveAccountName` knows one demo account per bank, `1234567890`, and returns the name "Ahamad Musa". Any other number gets "account not found".

**Expected figures after the split** (all integer kobo on the server):

| Line | Requested | Moved |
|---|---|---|
| #1 Rent (wallet, fixed) | ₦120,000.00 | ₦120,000.00 |
| #2 Savings (wallet, 15% of ₦350,000, rounded down) | ₦52,500.00 | ₦52,500.00 |
| #3 Mum (transfer to Ahamad Musa) | ₦50,000.00 | ₦50,000.00, sent |
| Allocated | | ₦222,500 (64% of salary) |
| To wallets / to beneficiaries | | ₦172,500 / ₦50,000 |
| Left in salary account | | ₦127,500 (36% left) |

"Preview split" afterwards, over the ₦127,500 left, shows Rent ₦120,000 fitting and **Savings (needs ₦19,125.00) and Mum (needs ₦50,000.00) skipped: not enough money**. The script cancels it, so no money moves.

---

## Prerequisites

1. **Fresh database.** The demo server at `http://localhost:8081` runs the production build with `APP_ENV=development` on the database `paysplit_demo`. It needs no customer that has already used NIN `70123456789`. The duplicate-ID guard refuses a second account with the same NIN ("This ID is already linked to another PaySplit account."), so **reset `paysplit_demo` before every retake**.
2. **Admin account.** `admin@paysplit.test` / `<your-admin-password>`, made with `backend/cmd/admin`, which reads the password from stdin when it isn't a terminal:
   `printf '<your-admin-password>\n' | (cd backend && DATABASE_URL=<paysplit_demo url> go run ./cmd/admin create -email admin@paysplit.test -first Demo -last Admin)`
   (or `make admin-local ARGS="create -email admin@paysplit.test -first Demo -last Admin"` and type the password at the prompt). Run it again after each database reset.
3. **Dev mode, emails logged.** With no Brevo key, emails are written to the server log as JSON lines with `"msg":"DEV EMAIL (not sent)"`. The log is the demo server's stdout file, `demo-server.log` in the recording scratchpad folder. The verification link is inside the `html` field.
4. **No provider keys.** The dev KYC fake approves John Musa, born 1982-01-01, and passes any selfie. The fake bank provisions the salary account and resolves `1234567890`. Payout outcomes are simulated through the real signed-webhook handler.
5. **Do not restart** the servers on ports 5173 or 8080. Use only 8081.

## Recording conventions (for the Playwright agent)

- **Browser.** Chromium, viewport 1440 × 900, `deviceScaleFactor` 1, video recording on. Launch with `--use-fake-ui-for-media-stream` and `--use-fake-device-for-media-stream`, and grant the `camera` permission for `http://localhost:8081`. The fake camera shows a test pattern; no real face is used.
- **Two browser contexts.** `customer` (scenes 1–13 and 16–21) and `admin` (scenes 14–15). Keep the customer context open while the admin works; record both and cut between them.
- **Names.** "click button X" means `getByRole('button', { name: X })`, "click link X" means `getByRole('link', { name: X })`, and "fill label X" means `getByLabel(X)`. Names are substring matches unless marked **exact**.
- **Password fields** must use `{ exact: true }`. The Show/Hide buttons are named "Show password" and "Show confirm password", so a loose `getByLabel('Password')` matches two elements.
- **Required labels in the rule form** ("Rule Name", "Select Wallet", "Select Beneficiary") get a CSS `*` that can appear in the accessible name, so match them as substrings.
- **Radio cards** ("Move to Wallet", "Send to Beneficiary") use visually hidden inputs. Click the visible text instead of `check()`.
- **Pacing.** Type with `pressSequentially(value, { delay: 40 })` for fields the viewer should read: the name, email, NIN and amounts. Fill everything else instantly. Move the cursor to each target before clicking (about 300 ms), so the viewer can follow.
- **Timing.** Start each scene's narration audio when its first action starts. If the actions finish first, wait out the narration, then the `Hold`.

---

## Scene 1 — Landing page

**Narration:** This is PaySplit. Salary lands in a dedicated account, and PaySplit splits it automatically, by your rules, into savings wallets and bank transfers to people you support. Let's follow one new customer from sign-up to first split.

**Screen:** `customer` · http://localhost:8081/

**Actions:**
1. Go to `http://localhost:8081/`.
2. Wait for the heading "We automate salary partitions that ignite financial clarity."
3. Hover the link "Get Started" (do not click yet).

**Hold:** 2 s

## Scene 2 — Sign up

**Narration:** John signs up with his name as it appears on his I D, since the identity check compares names. The password checklist updates live, and the server repeats every check.

**Screen:** `customer` · http://localhost:8081/register

**Actions:**
1. Click link "Get Started". Wait for the heading "Create an account".
2. Fill label "First Name" with `John` (typed).
3. Fill label "Last Name" with `Musa` (typed).
4. Fill label "Email" with `demo+<timestamp>@paysplit.test` (typed). Save this email for later scenes.
5. Fill label "Password" (**exact**) with `Salary2026!x` (typed, so the checklist ticks).
6. Fill label "Confirm password" (**exact**) with `Salary2026!x`.
7. Click button "Confirm".
8. Wait for the URL `/check-email` and the heading "Check your email".

**Hold:** 2 s

## Scene 3 — The verification email, then sign in

**Narration:** PaySplit sends a verification email. Its link confirms the token with a single post, so an email scanner can't verify the account by accident. Then John signs in.

**Screen:** `customer` · http://localhost:8081/verify-email?token=… then http://localhost:8081/login

**Actions:**
1. Off camera: read the demo server log, find the newest JSON line with `"msg":"DEV EMAIL (not sent)"` whose `"to"` is the email from scene 2, and pull the token from its `html` with the regex `verify-email\?token=([A-Za-z0-9_-]+)`. (The link's host may differ; use only the token.)
2. Go to `http://localhost:8081/verify-email?token=<token>`. Wait for the heading "Verify your email" and the success notice (the "Verifying…" status goes away).
3. Click link "Sign in". Wait for the heading "Welcome back!".
4. Fill label "Email" with the scene 2 email.
5. Fill label "Password" (**exact**) with `Salary2026!x`.
6. Click button "Confirm".
7. Wait for the URL `/dashboard`.

**Hold:** 1 s

## Scene 4 — The new customer's dashboard at zero

**Narration:** A new customer gets the full dashboard at zero, with no made-up numbers. The Complete Onboarding strip shows what's left: identity verification, then a short setup checklist.

**Screen:** `customer` · http://localhost:8081/dashboard

**Actions:**
1. Wait for the text "Salary Account Balance" and "Your account number comes after verification".
2. Scroll slowly to show "No activity yet" and "No wallet yet", then scroll back to the top.
3. Click button "Complete Onboarding".
4. Wait for the dialog "Complete Onboarding" with "Complete your account setup", the steps "Signup Account" (Done), "Complete KYC" and "Setup Checklist", and the ring at 33%.
5. Hold 2 s, then click link "Start: Complete KYC".
6. Wait for the URL `/onboarding` and the heading "Complete KYC".

**Hold:** 1 s

## Scene 5 — KYC: Profile Basics

**Narration:** Identity verification starts with the basics: country and mobile number.

**Screen:** `customer` · http://localhost:8081/onboarding

**Actions:**
1. Wait for the heading "Profile Basics". Country already shows "Nigeria".
2. Fill label "Mobile Phone Number" with `08031234567` (typed).
3. Click button "Continue".

**Hold:** 1 s

## Scene 6 — KYC: Select Verification Region (Nigeria, NIN)

**Narration:** Next, the region: Nigeria, and his N I N with date of birth. The full number is never stored, only a keyed hash and the last four digits. That hash is also a duplicate I D guard: one N I N can't open two accounts.

**Screen:** `customer` · http://localhost:8081/onboarding

**Actions:**
1. Wait for the heading "Select Verification Region". "Nigeria Identity" is already chosen; "International ID" is disabled.
2. Click button "National ID (NIN)".
3. Fill label "Your NIN" with `70123456789` (typed).
4. Fill label "Date of birth" with `1982-01-01`.
5. Click button "Verify NIN". It reads "Checking your details…" while busy.

**Hold:** 1 s

## Scene 7 — KYC: Biometric Liveness Verification

**Narration:** Then biometric liveness: face in the oval, take a shot, use the photo. The provider checks for a live person matching the I D record, and the photo is discarded.

**Screen:** `customer` · http://localhost:8081/onboarding

**Actions:**
1. Wait for the heading "Biometric Liveness Verification".
2. Click button "Turn on camera".
3. Wait for the video "Camera preview" to have `videoWidth > 0`, and the text "Position your face inside the oval". Hold 1.5 s on the oval.
4. Click button "Take shot".
5. Wait for the image "Your selfie" in the circle.
6. Click button "Use this photo". It reads "Checking your selfie…" while busy.

**Hold:** 0 s

## Scene 8 — Identity Approved

**Narration:** Identity approved. Only now can John activate rules and receive money, and the server enforces that.

**Screen:** `customer` · http://localhost:8081/onboarding

**Actions:**
1. Wait for the dialog "Identity Approved" with "Your NIN and liveness check have been authenticated by the provider."
2. Hold 2 s.
3. Click link "Continue to Setup Checklist".
4. Wait for the URL `/dashboard?setup=1` and the dialog "Configure your Salary Partitions".

**Hold:** 1 s

## Scene 9 — Setup checklist: payday and first wallet

**Narration:** The setup checklist puts the real forms in order. First, the expected payday, so PaySplit can flag a late salary. Then a first wallet: Rent.

**Screen:** `customer` · http://localhost:8081/dashboard?setup=1

**Actions:**
1. In the dialog, wait for "Salary Income Source".
2. Select label "Expected Payday Day of Month" option `25th`.
3. Click button "Next" (**exact**).
4. Wait for the heading "Create First Wallet".
5. Fill label "Name" (**exact**) with `Rent` (typed).
6. Select label "Category" option `Rent`.
7. Click button "Next" (**exact**).

**Hold:** 0.5 s

## Scene 10 — Setup checklist: first beneficiary, with the account-name lookup

**Narration:** Next, a recipient. John picks a bank and enters a ten digit account number, and PaySplit looks up the account holder's name with the bank before he can save it. He saves it as Mum.

**Screen:** `customer` · http://localhost:8081/dashboard?setup=1

**Actions:**
1. Wait for the heading "Create First Recipient/Beneficiary".
2. Select label "Bank" option `GTBank`.
3. Fill label "Account number" with `1234567890` (typed).
4. Click button "Check account".
5. Wait for the status text "Account name: Ahamad Musa" and "Is this who you want to pay?". Hold 1.5 s.
6. Select label "Category" option `Family`.
7. Fill label "Name (optional)" with `Mum`.
8. Click button "Next" (**exact**).

**Hold:** 0.5 s

## Scene 11 — Setup checklist: first split rule

**Narration:** Finally, a first split rule: one hundred and twenty thousand naira to Rent, priority one. The whole rule is written out in plain words before he confirms.

**Screen:** `customer` · http://localhost:8081/dashboard?setup=1

**Actions:**
1. Wait for the heading "Create First Split Rule".
2. Fill label "Rule Name" with `Rent`.
3. Select label "Priority" option `1`.
4. Click the text "Move to Wallet".
5. Select label "Select Wallet" option `Rent (balance ₦0.00)`.
6. Click button "Fix Amount (₦)". It is usually already chosen.
7. Fill label "Amount (₦)" with `120000` (typed).
8. Wait for the summary "Rent gets ₦120,000 from each salary, as priority 1 of 10." Hold 1.5 s.
9. Click button "Complete Setup & Launch Dashboard".
10. Wait for the dialog to close (the URL drops `?setup=1`).

**Hold:** 1 s

## Scene 12 — The salary account number (profile popover)

**Narration:** The profile menu now shows John's dedicated salary account number, created once he was verified. That's what he gives his employer.

**Screen:** `customer` · http://localhost:8081/dashboard

**Actions:**
1. Reload the page if "Your account number is being set up" still shows (the account is made by a background job, usually within a second or two).
2. Click button "account menu" (its full name is "John account menu").
3. Wait for the dialog "John Musa" with the status "Verified" and the text "Account Number:", followed by a 10-digit number, "Account Name:" and "Bank Name:".
4. Hold 3 s.
5. Click button "Close" inside that dialog.

**Hold:** 0.5 s

## Scene 13 — A second wallet and two more rules

**Narration:** John adds a Savings wallet and two more rules: fifteen percent to Savings, priority two, and fifty thousand naira to Mum, priority three. Amounts are integer kobo and percentages are basis points, rounded down, so there's no floating point near the money.

**Screen:** `customer` · http://localhost:8081/wallets then http://localhost:8081/splits

**Actions:**
1. Click link "Destinations" in the "Main" navigation. Wait for the heading "Destinations".
2. Click button "Create Wallet". Wait for the dialog "Create Wallet".
3. Fill label "Name" (**exact**) with `Savings`. Select label "Category" option `Savings`.
4. Click button "Save wallet". Wait for the status "Savings created."
5. Click link "Split Rules" in the "Main" navigation. Wait for the heading "Split Rules".
6. Click button "Add New Rule". Wait for the dialog "Create Split Rule".
7. Fill label "Rule Name" with `Savings`. Select label "Priority" option `2`. Click the text "Move to Wallet". Select label "Select Wallet" option `Savings (balance ₦0.00)`.
8. Click button "Percentage (%)". Fill label "Percentage of each salary (%)" with `15` (typed).
9. Wait for "Savings gets 15% of each salary, as priority 2 of 10." Click button "Activate Split Rule". Wait for the status "Savings is active. It runs on every salary from now on."
10. Click button "Add New Rule". Fill label "Rule Name" with `Mum`. Select label "Priority" option `3`. Click the text "Send to Beneficiary". Select label "Select Beneficiary" option `Mum · GTBank`.
11. Fill label "Amount (₦)" with `50000` (typed). Click button "Activate Split Rule". Wait for "Mum is active."
12. Hold on the "All Salary Rules" table: Rent ₦120,000, Savings 15% and Mum ₦50,000, all Active, priorities 1, 2 and 3.

**Hold:** 2 s

## Scene 14 — Admin signs in and pays the salary

**Narration:** Now the admin, in a separate browser. The sandbox has no real employer, so the admin finds John in Manage Users and pays three hundred and fifty thousand naira. The pay-in is a signed provider webhook, sent through the same handler as real money.

**Screen:** `admin` · http://localhost:8081/admin/login then http://localhost:8081/admin/users

**Actions:**
1. In the `admin` context, go to `http://localhost:8081/admin/login`. Wait for the heading "Welcome back!".
2. Fill label "Email" with `admin@paysplit.test`. Fill label "Password" (**exact**) with `<your-admin-password>`.
3. Click button "Confirm". Wait for the URL `/admin`.
4. Click link "Manage Users" in the "Admin" navigation. Wait for the heading "All Employees".
5. Fill label "Search employees" with `Musa` (typed). Wait for the row "John Musa", which shows "Verified", "NIN + selfie", Wema bank, a masked account number and Pay Date "25th".
6. Click button "Pay salary to John Musa". Wait for the dialog "Pay salary".
7. Fill label "Amount (₦)" with `350000` (typed). Show "Rules that will run": "1. Rent", "2. Savings", "3. Mum". Hold 1.5 s.
8. Click button "Send salary".

**Hold:** 0 s

## Scene 15 — The pay-in run page

**Narration:** The run page follows it: salary confirmed, then the split, rule by rule. If the same notification arrived twice, its unique reference means the second posts nothing.

**Screen:** `admin` · http://localhost:8081/admin/pay-ins/<id>

**Actions:**
1. Wait for the heading "Pay-in to John Musa" and the reference starting `SIM-`.
2. Wait (up to 30 s; the page polls) for the "Split by rule" table with #1 Rent, #2 Savings and #3 Mum, and the totals Salary ₦350,000.00, Allocated ₦222,500.00, Left in salary ₦127,500.00. The badge reads "Split successful" once Mum's transfer is confirmed ("Split pending" for a moment before that).
3. Hold 2 s.

**Hold:** 1 s

## Scene 16 — Back as the customer: the split has run

**Narration:** Back as John. The salary arrived and the split ran by itself: two hundred and twenty-two thousand five hundred naira allocated, sixty four percent. The Salary Partition ring shows wallets in blue, Mum's transfer in black, and one hundred and twenty-seven thousand five hundred left to spend.

**Screen:** `customer` · http://localhost:8081/dashboard

**Actions:**
1. Switch to the `customer` context. Click link "Dashboard" in the "Main" navigation and reload.
2. Wait for "Salary Account Balance" to show ₦127,500 and the card "Split Allocation" to show ₦222,500 with "3 rules running" and "64% of salary". The Complete Onboarding strip is gone.
3. Scroll to the panel "Salary Partition": "Salary Remaining" ₦127,500, "36% left", Wallets ₦172,500, Beneficiaries ₦50,000. Hold 2 s.
4. Scroll to "Recent Activity & Splits": the rows "Salary received (test pay-in)" (+₦350,000.00), "To Rent", "To Savings" and "Transfer to Ahamad Musa".

**Hold:** 1.5 s

## Scene 17 — A transaction detail and its receipt

**Narration:** Opening the transfer to Mum shows its reference, status and the split that sent it, and once the bank confirms, a P D F receipt.

**Screen:** `customer` · http://localhost:8081/transactions/<id>

**Actions:**
1. Click link "Transfer to Ahamad Musa" in "Recent Activity & Splits".
2. Wait for the heading "Transfer to Ahamad Musa", the status "Successful", and the details Type "Transfer", Reference, To, Provider reference, and Split run "Automatic, when salary arrived".
3. Wait for the link "Download receipt". Reload once if the transfer still shows as pending.
4. Click link "Download receipt" inside `page.waitForEvent('download')`. Save the PDF (it is not shown on screen).
5. Hold 1.5 s on the detail.

**Hold:** 1 s

## Scene 18 — Split Rules: allocation, split history and the skip rule

**Narration:** Split history shows each rule's turn, in priority order. Rules are paid in full or skipped, never part paid. A preview of another run shows it: Rent fits, but Savings and Mum are skipped for insufficient funds instead of overdrawing. Nothing moves until confirmed, so John cancels.

**Screen:** `customer` · http://localhost:8081/splits

**Actions:**
1. Click link "Split Rules" in the "Main" navigation.
2. Wait for the allocation panel: "Monthly Salary Baseline" ₦350,000, "Total Allocated" ₦222,500, "Spend Account Remainder" ₦127,500, and "Allocation Progress: 64% of Salary". Hold 1.5 s.
3. Scroll to "Split history": "Automatic · Successful", the totals "Available to split", "To wallets", "To beneficiaries" and "Left in salary", and the lines "#1 Rent", "#2 Savings" and "#3 Mum" ("₦50,000.00 requested → ₦50,000.00 moved · Sent").
4. In the "Run now" card, click button "Preview split".
5. Wait for "₦120,000.00 of ₦127,500.00 will move." and the lines "Skipped: not enough money (needed ₦19,125.00)" for Savings and "Skipped: not enough money (needed ₦50,000.00)" for Mum. Hold 2 s.
6. Click button "Cancel" (**exact**) in the Run now card.

**Hold:** 0.5 s

## Scene 19 — Transactions: filters and a CSV statement

**Narration:** Transactions filter by type, status, destination or date. And a statement for any period downloads as C S V or P D F, with balances that reconcile.

**Screen:** `customer` · http://localhost:8081/transactions

**Actions:**
1. Click link "Transactions" in the "Main" navigation. Wait for the heading "Transaction & Splits History".
2. Click button "Wallet" (**exact**) in the "Show" group. Wait for the rows "To Rent" and "To Savings". Then click button "All" (**exact**).
3. Click button "Filters". Select label "Wallet or beneficiary" option `Beneficiary: Mum`. Click button "Apply filters". Wait for the single row "Transfer to Ahamad Musa".
4. Click button "Clear".
5. Click button "Export Statement CSV". Wait for the heading "Download statement" (From and To default to this month).
6. Click link "Download CSV" inside `page.waitForEvent('download')`.

**Hold:** 1 s

## Scene 20 — Notifications bell

**Narration:** The bell tells the same story: verified, salary received, salary split, transfer sent. Each is emailed too.

**Screen:** `customer` · http://localhost:8081/transactions

**Actions:**
1. Click the button whose name starts with "Notifications" (for example "Notifications, 4 unread").
2. Wait for the list "Notifications" with "You're verified", "Salary received", "Salary split" and "Transfer sent".
3. Hold 2.5 s, then press Escape.

**Hold:** 0.5 s

## Scene 21 — Close

**Narration:** Why trust it with a salary? Every naira moves through a double entry ledger that always balances, every webhook and split is idempotent, and eligibility is decided on the server. That's PaySplit. Thanks for watching.

**Screen:** `customer` · http://localhost:8081/dashboard

**Actions:**
1. Click link "Dashboard" in the "Main" navigation.
2. Wait for the dashboard with its figures. Scroll slowly from the top to the Salary Partition ring.

**Hold:** 3 s

---

## Estimated duration

| Scene | Narration words | Estimated time |
|---|---|---|
| 1 Landing page | 37 | 0:17 |
| 2 Sign up | 31 | 0:16 |
| 3 Verification email, sign in | 28 | 0:14 |
| 4 Dashboard at zero, Complete Onboarding | 29 | 0:16 |
| 5 Profile Basics | 10 | 0:06 |
| 6 Verification region, NIN | 45 | 0:19 |
| 7 Liveness | 31 | 0:15 |
| 8 Identity Approved | 17 | 0:09 |
| 9 Payday and first wallet | 25 | 0:12 |
| 10 First beneficiary, name lookup | 37 | 0:17 |
| 11 First split rule | 27 | 0:14 |
| 12 Salary account (profile popover) | 22 | 0:11 |
| 13 Second wallet, two more rules | 43 | 0:22 |
| 14 Admin signs in, pays salary | 46 | 0:20 |
| 15 Pay-in run page | 28 | 0:13 |
| 16 Customer dashboard after the split | 47 | 0:21 |
| 17 Transaction detail, receipt | 25 | 0:12 |
| 18 Split Rules, history, skip preview | 47 | 0:21 |
| 19 Transactions filters, CSV | 27 | 0:13 |
| 20 Notifications bell | 17 | 0:09 |
| 21 Close | 35 | 0:17 |
| **Total** | **about 654** | **about 4:44** |

If a take runs long, trim scene 13's second sentence and scene 4's scroll first. If it runs short, lengthen the holds in scenes 16 and 18.
