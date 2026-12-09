# UI to Figma: comparison, improvements and build order

**Status:** approved by the user on 2026-12-09 ("see ways you can make it better, document it and then build it").

**Source:** the PaySplit Figma file, page "Web App design". It was read through the Figma connection from the user's own copy, because the original is view-only. These flows were read: Authentication, KYC, Dashboard, Split Rules, Transactions, My Wallet (Destinations), Profile & Setting, Admin.

## Why

The brief says: "The web app matches the provided Figma, with a dashboard, the split-rule builder, history, and settings." The current screens were built for correctness first. They are plain Tailwind slate and emerald cards in a narrow centred column, with a different colour, layout and navigation from the design. They work, but they don't look like the product the graders were given.

## What the Figma design is

**Tokens taken from the file**

| Token | Value | Used for |
|---|---|---|
| Brand blue | `#33a7f5` | primary buttons, active tab underline, links, chart accents |
| Page background | `#fbfdff` | behind everything |
| Surface | `#ffffff` | navigation bar, panels, table cards |
| Inset surface | `#f9f9f9` | grey "tray" that holds a white table card |
| Hero tint | `#eaf6ff` → transparent (top to bottom) | summary cards |
| Border | `#e4e4e4` | every card, input and row divider |
| Text | `#171918` main, `#555653` labels, `#727a90` muted, `#7c7c7c` footnotes | |
| Success | text `#0f9523` / `#589e67`, background `#eef5f0` | money in, success pills |
| Danger | text `#af4b4b`, background `#f7eded` | failed pills, money out to people |
| Allocation colours | `#33a7f5`, `#33f5f1`, `#121212`, `#0c466d`, `#0f3795` | split bar segments |
| Font | Inter: 14 px body, 12–13 px labels, 18 px panel titles, 24 px page titles, 28 px amounts | |
| Radii | 12 px inputs and buttons, 20 px cards, 24 px trays, 32 px page panel | |

**Layout pattern (every signed-in page)**
1. **Top navigation bar:**
   - the "Paysplit" logo on the left;
   - centred tabs: Dashboard · Transactions · Destination · Split Rules. The active tab is semibold with a 4 px blue underline;
   - on the right, 40 px square icon buttons (search, notifications) and a profile button.
2. **Page header:**
   - a 24 px title;
   - a breadcrumb trail ("Dashboard / Split Rules");
   - the page's main action on the right, as a large blue button.
3. **One large white panel** with rounded corners, holding:
   - a **summary card** with a blue tint at the top;
   - **trays:** grey, each with a title, search and a segmented filter (All / Active / Paused), wrapping a white table card. A "Showing N of M" footer sits under the table.
4. **Status pills** are small, rounded and tinted (Success in green).

**Screens**
- **Dashboard:**
  - a dark hero banner with "Good afternoon, {name}!", the date, a notification card, and Export and Create Wallet buttons;
  - a stat row: salary account balance, split allocation, total in wallets, expected next split run;
  - a cash-flow chart;
  - a "Salary Partition" ring (salary remaining);
  - Recent Activity & Splits as a table;
  - a Wallets list with coloured icon tiles.
- **Split Rules:**
  - a summary card: monthly baseline, total allocated, remainder, and an **allocation progress bar** split by rule with a legend;
  - an "All Salary Rules" table with pause, edit and delete actions.
- **Create rule (modal):**
  - rule name and priority;
  - destination type as two choice cards (Move to Wallet / Send to Beneficiary);
  - a destination select;
  - Fixed / Percentage as a segmented control, then the amount.
- **Transactions:** the history table with reference, destination, category, date, a status pill and the amount, plus Export Statement and pagination.
- **Destinations:**
  - Wallets / Beneficiary tabs;
  - pastel wallet cards (green, peach, lilac) with an icon tile, balance, target progress, and "View wallet";
  - an activity table.
- **Profile & Setting:**
  - left column: profile card, account details card (salary account number) and wallets;
  - right column: personal details, salary source, notification toggles and security, each as a titled tray.
- **KYC:** a two-pane card. On the left, a step list (Profile Basics → Identity Verification → Biometrics Liveness); on the right, the form.
- **Auth:** a dark landing hero with modal forms.

## Gap: what we have vs the design

| Area | Today | Design |
|---|---|---|
| Colour | emerald green | brand blue `#33a7f5` |
| Font | system sans | Inter |
| Width | `max-w-3xl` column | full-width page (1440 px frame, 36 px gutters) |
| Navigation | 6 text links + sign-out button | 4 tabs + icon buttons + profile menu |
| Page header | `<h1>` only | title + breadcrumbs + primary action |
| Cards | one flat card style | panel → tray → table card layering |
| Dashboard | stacked cards | hero banner, stat row, two-column body |
| Split rules | list of cards | summary + allocation bar + table |
| Wallets | list | pastel cards with target progress |
| Settings | stacked forms | two-column profile layout |

## Improvements on the design (and why)

These are places where copying the Figma exactly would make the product worse, or where it needs a state the design doesn't show.

1. **Contrast on the primary button.**
   - Problem: white text on `#33a7f5` measures about **2.6:1**, which fails WCAG AA (4.5:1). The brief asks for "reasonable accessibility".
   - Fix: filled buttons use a deeper blue from the same hue, `#0a6fbd` (about **5.2:1**). The Figma blue stays for accents, the tab underline, charts, focus rings and tints.
2. **Don't colour-code money alone.** The design marks money in and out only by colour (green, blue, red). We keep the colours but always show the sign (`+₦` / `−₦`) and a text label, so the meaning survives colour-blindness and greyscale printing.
3. **No controls that do nothing.**
   - The design's global search button, avatar photo upload, "Tier 2", employer field and table row checkboxes have no feature behind them, so they're left out rather than shown dead.
   - The dashboard cash-flow chart needs month-by-month history we don't record; showing it with made-up data would be dishonest. The **salary partition ring** is kept, because it's real (allocated vs remaining this month).
4. **Truthful labels.** The design says "Expected Next Split Run". Splits run when salary arrives, so we label it **"Next expected salary"** and give the user's salary date.
5. **States the design doesn't draw.** Every panel keeps its loading, empty and error message, such as "No wallets yet" or "Couldn't load…". These already exist and are tested.
6. **Mobile.** The tabs collapse into a scrollable row, the dashboard columns stack, and tables become stacked rows below `md`.
7. **Keyboard.** Every new control (tabs, profile menu, segmented filters) is a real link or button with a visible focus ring.
8. **One profile menu.** Settings and Sign out move into the profile button's menu, matching the design and freeing the bar for the four main tabs. Wallets and Beneficiaries sit under **Destinations**, with tabs between them, as in the design.

## Build order (most visible first)

1. **Foundation:**
   - Inter (bundled locally: the CSP only allows our own origin);
   - colour tokens in `index.css`;
   - emerald → brand everywhere;
   - restyled shared pieces: card, buttons, inputs, alerts, pills.
2. **App shell:** top navigation, profile menu, page header with breadcrumbs, full-width layout.
3. **Dashboard:** hero, stat row, partition ring, activity and wallets.
4. **Split rules:** summary with allocation bar, rules table.
5. **Transactions:** tray and table look.
6. **Destinations:** wallet cards with target progress; beneficiaries under the same tabs.
7. **Settings:** two-column layout.
8. **Onboarding (KYC) and sign-in pages:** step list and branded background.
9. **Admin:** the shell and tables pick up the new styles.

**Rules while building:**
- The look changes; logic, API calls and accessible names don't.
- `npm test` (88 tests), `npm run build` and oxlint must stay green after each step.
- Browser maths is only for display ratios (bar widths, ring); amounts shown are always the server's formatted strings.

## Build notes (what changed while building)

- **Split rules summary uses the last split run, not a "monthly baseline".** The Figma card shows a salary baseline and total allocated. We have no baseline separate from what actually arrived, so the card shows the last run: available, allocated, what stayed in salary, and one bar segment per rule that received money. Amounts are the server's strings; kobo is used only for segment widths.
- **Short buttons, full names.** Row actions show "Pause", "Edit", "Delete", "Archive" and "Remove". Each one's accessible name still includes the item ("Edit Rent"), through an `aria-label` that starts with the visible word, so speech users can say what they see.
- **Inline styles and the CSP.** The allocation bar sets widths with React `style`. Our CSP is `style-src 'self'`, which blocks style *attributes in HTML* but not styles set from script (the CSSOM). This was checked by serving the production build with the real CSP header: segments render, and there were no violations.
- **Onboarding** keeps the single centred card on the dark background and gains a three-step progress list ("Country and phone", "Identity", "Selfie", current step marked `aria-current="step"`). A two-pane layout added nothing for three short forms.
- **Admin** uses the customer header style, with a dark top strip and an "Admin" tag so an admin always knows where they are.
- **Wallet colours** live in `components/walletLooks.ts` (data) and `components/walletLook.tsx` (icon and target bar), so fast refresh keeps working.
