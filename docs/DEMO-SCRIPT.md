# Demo video script (target 4½ minutes, limit 3–5)

The example is the brief's own: a ₦600,000 salary split into 10% savings, ₦100,000 to Mum, ₦50,000 to a brother and ₦200,000 saved. One extra rule shows a failed transfer and its refund.

**Expected result after the split:**

| Destination | Rule | Amount |
|---|---|---|
| Emergency fund (wallet) | 10% | ₦60,000 |
| Rent (wallet) | fixed | ₦200,000 |
| Mum (beneficiary) | fixed | ₦100,000, sent |
| Brother (beneficiary) | fixed | ₦50,000, sent |
| Test payee (beneficiary) | ₦1,000.13 | **fails**, then refunded |
| Left in the salary account | | **₦190,000** |

---

## Before you record (about 30 minutes, the day before)

Do all the slow parts off camera, so the video shows results rather than waiting.

1. **Wake the server:** open https://paysplit-5kze.onrender.com a minute before recording.
2. **Customer A, set up but not yet paid** (for the main demo):
   - Register as **John Musa**, date of birth **1982-01-01**, with an email address you can open on camera. Verify the email.
   - Complete identity with **NIN 70123456789** and the selfie, and confirm the dashboard shows the salary account.
   - Create the wallets **Emergency fund** and **Rent** (target ₦1,200,000).
   - Create the beneficiaries **Mum**, **Brother** and **Test payee**. Use the sandbox bank account that worked in the live check, and make sure the name lookup shows a name for each one.
   - Create the five rules above, in this priority order: Emergency fund 1, Rent 2, Mum 3, Brother 4, Test payee 5. **Leave them as Draft.** You'll activate one on camera.
3. **Customer B, new and unverified:** registered and email-verified only. You'll use it to show that an unverified user can't move money.
4. **Admin:** sign in once in a **separate browser or private window** and leave it open on the pay-in page.
5. **Screen:** browser zoom at 110–125% so text is readable. Hide bookmarks and close other tabs. Mute notifications.
6. **Have open in tabs:** the customer app, the admin pay-in page, your email inbox, and the README on GitHub.

---

## The script

Timings are a guide. Say the **bold** lines more or less as written; the rest is what to click.

### 0:00–0:20 · What it is
**"This is PaySplit. When salary lands in your PaySplit account, it splits it automatically, using your rules, into savings wallets and bank transfers to people you support, and keeps an exact record of every naira."**
- Show the landing or sign-in page and the live URL.

### 0:20–0:55 · Sign-up and verification
- Show **customer B** briefly: try to activate a rule or press Run now. The app refuses with a clear reason.
  - **"Until identity is verified you can set things up but you can't move money, and that's enforced on the server, not just hidden in the UI."**
- Switch to **customer A**. Show the verification status, **Approved**, and the **dedicated salary account** on the dashboard.
  - **"Verification is real: Dojah's sandbox checks the NIN, then a selfie for liveness and a face match. Once approved, Monnify creates a reserved bank account just for this user."**

### 0:55–1:45 · Wallets, beneficiaries, rules
- Wallets page: Emergency fund, and Rent with its ₦1.2m target.
- Beneficiaries: open one and point at the confirmed account name.
  - **"The account name comes from a bank lookup before it's saved, so you can't send to a typo."**
- Rules page: show the five rules, their amounts and priorities. Activate the last draft on camera.
  - **"Rules run in priority order. If money runs short, a rule is skipped, never partly paid. Percentages are rounded down, so we can never allocate more than the salary."**

### 1:45–2:35 · Salary arrives, the split runs
- Admin tab: pay **₦600,000** into customer A's account.
  - **"In the sandbox, the admin simulates the employer's payment. It goes through the same signed webhook path as a real one."**
- Show the run page: payment received → salary confirmed → split ran.
- Customer tab: refresh the dashboard. Point at the salary received, the allocated amount, the wallet balances, and **₦190,000 unallocated**.
  - **"That happened automatically, once. If the bank sends the same notification twice, a unique reference makes the second one a no-op."**

### 2:35–3:25 · History, transactions, receipts
- Split history: open the run and show each line with its status. One transfer **failed**.
- Transactions: filter by a wallet or search "Mum". Open a transfer and show its detail and status. Download the **PDF receipt**.
- Download a **statement** (CSV or PDF) for this month.
  - **"Opening balance plus money in minus money out equals the closing balance. It's tested, and it matches the dashboard."**

### 3:25–4:05 · Failure handled safely
- Open the failed transfer to Test payee, then the **refund** entry next to it. Show that the salary balance includes the refunded ₦1,000.13.
  - **"Transfers never change history. A failure adds a separate refund entry, so the record stays auditable."**
- Open the notification bell (split summary, salary received, failed transfer), then the matching **email** in the inbox.
  - **"Users are told in the app and by email. Failed-transfer notices can't be switched off."**

### 4:05–4:40 · Under the hood
- Show the README on GitHub: the architecture diagram and the "Never twice" table.
  - **"Amounts are integer kobo in a double-entry ledger; every entry sums to zero, checked in code and by the database. Retries reuse the same transfer reference, so a beneficiary can never be paid twice. It's a Go server with the React app built in, on Postgres, deployed on Render."**
  - **"In the sandbox, payout results are simulated, because Monnify holds every sandbox transfer for an emailed OTP. The README says exactly what's real and what's simulated."**

### 4:40–4:50 · Close
**"That's PaySplit: salary in, split automatically, every movement recorded. Thanks for watching."**

---

## If something goes wrong while recording

- **A slow first load:** the free server was asleep. Wait a few seconds and keep talking.
- **The split looks unfinished:** refresh after 2–3 seconds. Jobs run in the background.
- **Out of time:** shorten "Under the hood" to the two bold lines.
- **Mistake in a take:** keep recording and cut it out afterwards.
