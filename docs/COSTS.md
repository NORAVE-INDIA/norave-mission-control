# Costs (Phase 11)

Vendors, purchase cost per size, recurring costs and input credit. Plan: `norave-workspace/08-strategy/tech/PHASE-11-COSTS-PLAN.md`.

## 11a Vendors (built 5 Dec 2026)

The people and companies NORAVÉ buys from or pays: makers, services, marketplaces.

- **Where:** Money, Vendors (`/vendors`, `?vendor=<id>` opens one, `?show=no|all` for switched off ones). Also the search bar (name, GSTIN, what they make).
- **A vendor:** name (unique, case ignored), GSTIN (checked like invoices, unique), what they make or do, phone, email, notes, active. Never deleted: switched off, it is no longer offered on new expenses and old expenses keep it.
- **From a lead:** Leads, open a lead, Make a vendor. Carries the name, the category as "what they make" and the phone, and links back to the lead. A second tap opens the vendor already made. A lead whose name is already a vendor says so and offers Open that vendor.
- **On an expense:** the Vendor pick fills Who was paid and the GSTIN. The expense keeps the name it was saved with (`vendor_name`) beside `vendor_id`; typing another name drops the pick. Old Phase 9 expenses have no vendor until edited.
- **What was spent:** the vendor sheet shows the total, the count and the five latest expenses, each a link, for people who see expenses.

### Who may do what

| Role | Sees vendors | Sees spend | Adds or changes | Make a vendor from a lead |
|---|---|---|---|---|
| Owner, admin | yes | yes | yes | yes |
| Finance | yes | yes | yes | no (no Leads) |
| Operations | yes | no | no | no |
| Editor, viewer | only as partners | as partners | no | no |

Permissions `vendors.view` (partners get it through `partnerPermissions`) and `vendors.manage`. Every refusal says who may, beside the control.

### Code

- Table `finance.vendors` (migration `00069_vendors.sql`), `finance.expenses.vendor_id`. Queries `db/queries/finance_vendors.sql`, search in `search.sql`.
- Service `internal/finance/vendors` (List, Get, Save, FromLead; audit `vendor.added`, `vendor.changed`). `Input.Active` left out keeps what is stored.
- Screens `features/finance/components/vendors-view.tsx`, `vendor-sheet.tsx`, the pick in `expense-sheet.tsx`, the button in `features/leads/components/lead-sheet.tsx`.
- Tests: `internal/app/vendors_http_test.go` (roles, duplicates, versions, from a lead, expenses), `internal/auth/permissions_test.go`, `vendors-view.test.tsx`, `expense-sheet.test.tsx`.
- Blinking Dot: none (a vendor is not news).

## 11b Purchase cost per size (built 6 Dec 2026)

What one piece of each size costs to buy, before delivery and packing (Phase 12 adds those as landed cost), who it is bought from and from which day.

- **Where:** a product, Purchase cost (under Prices; also in the section bar). Shown only to owners, admins and finance. Everyone else sees neither the section nor its menu item, and the address answers 403.
- **Set cost:** pick the sizes (all by default), the cost of one piece, the vendor (starts on the one in use when it is still active; a switched off one is named in the hint) and the first day (today or earlier, IST), with an optional note.
- **History, never overwritten:** a new cost ends the one in force on its first day. A cost on the same first day replaces it (a typo fixed) and the old row stays, marked Corrected. A day before the cost in force starts is refused and names the size. The same save twice changes nothing. A database guard lets an end day or a replaced time be set once and nothing else change.
- **Archived sizes** keep their rows and take no new cost. Their history stays in the database and the answer, but the screen lists active sizes only.
- **Batch cost** (written on Go ahead) is now hidden from anyone without `costs.view`, on every batch answer (`BatchDetail.ForViewer`).
- **Never on the store:** the costs live in `finance.variant_costs`, read only through `/v1/products/{id}/costs`, never joined into product reads, the store, search or the audit sentence for other roles (the audit log is owners and admins only).
- **Phase 13** takes the cost in force on a day as the row with `starts_on <= day`, `ends_on` empty or after it, and `replaced_at` empty.

### Who may do what

| Role | Sees costs | Sets costs | Sees batch cost |
|---|---|---|---|
| Owner, admin, finance | yes | yes | yes |
| Operations, editor, viewer (partners too) | no | no | no |

Permissions `costs.view` and `costs.manage` (not given by being a partner). Everyone who plans batches may write their cost (a test keeps it so).

### Code

- Table `finance.variant_costs` (migration `00072_variant_costs.sql`), queries `db/queries/finance_costs.sql`, service `internal/finance/costs` (Product, Set; audit `cost.set`).
- Screens `features/catalog/components/costs-section.tsx`, `cost-dialog.tsx`, `cost-history-sheet.tsx`, hooks `features/catalog/api/costs.ts`; the section bar takes `sectionsFor(can)` from `lib/readiness.ts`.
- Tests: `internal/app/costs_http_test.go` (roles, history, same day, earlier and future days, archived, switched off vendor, repeat save, guard, product read has no cost, batch cost by role), `internal/finance/costs/types_test.go`, `internal/auth/permissions_test.go`, `costs-section.test.tsx`.
- Blinking Dot: none (a cost is not news for the team). Search: not joined (costs are not records to find).

## 11c Recurring costs (built 6 Dec 2026)

A cost that comes every month (the domain, a tool, a subscription), added to Expenses by itself on its day.

- **Where:** Expenses, Show Recurring (`/expenses?view=recurring`). New recurring cost opens a sheet like the expense one: vendor pick or name, category, amount each month, what for, the day of the month (29 to 31 fall on a shorter month's last day), how it is paid, from and until (optional), who pays (the company or a partner) and the GST on the bill.
- **On its day (IST):** the worker's `recurring_costs` job (every tick) adds that month's expense, made by "Recurring", dated the due day, split between the partners by their shares that day (there is no share history, so a month caught up after the worker was down also uses today's shares). The expense carries `recurring_id` and `recurring_month`; that pair is unique, so a month is added once, ever, even run twice or from two workers. A cost behind by months is caught up one month at a time, up to today.
- **A start in the past** begins from the next due day and never adds the months before. A change (amount, day, vendor) applies to the months to come; an expense already added is never changed.
- **Pause** keeps the next due day; **Resume** starts from the next due day from today, so paused months are never added; **End** stops it for good (it stays in the list as ended, and the months already added stay).
- **Pauses itself** when a month cannot be added (the partner who pays it left, no partners, its category archived, its vendor switched off), with the reason on its row and a quiet dot, instead of failing every run. Resume once fixed.

### Who may do what

| Role | Sees | Adds, changes, pauses, ends |
|---|---|---|
| Owner, admin, finance | every one | every one |
| A partner with another role | every one | only the ones they pay themselves |
| Operations, editor, viewer (not partners) | none | none |

Same rights as expenses (`expenses.view`, `expenses.manage`); the server keeps a partner to their own.

### Code

- Table `finance.recurring_costs`, `finance.expenses.recurring_id` and `recurring_month` (migration `00073_recurring_costs.sql`); queries `db/queries/finance_recurring.sql`; news queries `NewsRecurringAdded`, `NewsRecurringPaused`.
- Service `internal/finance/expenses/recurring.go` (RecurringCosts, SaveRecurring, SetRecurringState, AddDue). The worker adds each month through the expense `write` (the same checks, split, audit row) inside its own transaction. Audit `recurring.added`, `.changed`, `.paused`, `.resumed`, `.ended`; each month added is an `expense.added` by "Recurring".
- Worker job `cmd/worker/recurring_costs.go`, on every tick.
- Screens `features/finance/components/recurring-view.tsx`, `recurring-sheet.tsx`, hooks `features/finance/api/recurring.ts`.
- Tests: `internal/app/recurring_http_test.go` (roles, once per month, a second run, catching up, pause and resume, a partner leaving, the dots, end, versions), `internal/finance/expenses/recurring_test.go` (due days, short months, pause reasons), `internal/news/news_test.go`, `recurring-view.test.tsx`.
- Blinking Dot: `recurring_added` and `recurring_paused` (see `docs/BLINKING-DOT.md`). Search: not joined (a recurring cost is found under Expenses, Recurring).

## 11d Input credit by hand (built 6 Dec 2026)

Where the GST paid on each bill stands, so the partners and the CA see what may be claimed back.

- **Where:** Expenses, Show Input credit (`/expenses?view=credit`), owners, admins and finance only. A month (by the date on the bill, the day paid when there is none) shows three tiles: Claimable (seen in GSTR-2B), Waiting (not claimable yet) and Blocked, then every bill with GST and its state; a bill opens its expense. Razorpay's fee GST for the month (from its payouts, by the day paid out) is one line, waiting for Razorpay's monthly invoice, linked to Razorpay payouts, and counts in Waiting.
- **States, worked out from the bill** in this order: Blocked (its category, or blocked by hand), No GSTIN (no credit without the seller's GSTIN), Reverse charge (claimed after we pay its tax), Seen in GSTR-2B (set by hand, with the month), Waiting for the bill (a recurring month with no bill number yet), Waiting. An expense without GST has none. The expense sheet shows the state as one line to everyone who sees the expense.
- **By hand:** Seen in 2B asks for the GSTR-2B month, from the bill's own month to the newest one out (a month's GSTR-2B comes out on the 14th of the next month, IST). Block (for gifts, free samples, food, cab rides) asks first. Undo takes either mark off. Seen is refused without a GSTIN, on reverse charge, and where the category already blocks it. The same mark twice changes nothing.
- **A changed bill:** editing a marked bill's GSTIN, bill number, date, GST, category or reverse charge takes the mark off, and the edit's audit row says so (the mark was for the bill as it was).
- **Reverse charge** is now a switch under the bill's GST on the expense sheet.
- **The CA's spreadsheet** (Download the month) keeps "GST can be claimed" (Yes or No by category) and adds "Input credit" (the state above).
- Input credit is shown beside the GST returns, never taken off them: the CA decides what is claimed.

### Who may do what

| Role | Sees | Marks |
|---|---|---|
| Owner, admin, finance | the month and every bill's state | seen, blocked, undo |
| A partner with another role | the state on the expenses they open | refused ("Only owners, admins and finance mark input credit.") |
| Operations, editor, viewer (not partners) | none | none |

### Code

- Table `finance.expense_credit` (one row per marked expense: seen with its month, or blocked; migration `00074_expense_credit.sql`), queries `db/queries/finance_credit.sql`; GetExpense and the month download read it too.
- Service `internal/finance/expenses/credit.go`: `creditOf` (the state), `creditAllowed`, `SetCredit` (locks the expense, then reads it, so two marks at once take turns), `CreditMonth`. Audit `expense.credit` with the state before and after; `expense.edited` rows carry `credit` too.
- Routes `GET /v1/expenses/credit?month=`, `PUT /v1/expenses/{id}/credit` (`{"state": "seen" | "blocked" | "", "month": "2026-10"}`).
- Screens `features/finance/components/credit-view.tsx`, hooks `features/finance/api/credit.ts`, words and months `features/finance/lib/credit.ts`.
- Tests: `internal/app/credit_http_test.go` (roles, every state, the sums, months, the same mark twice, undo, an edited bill, a deleted one), `internal/finance/expenses/credit_test.go`, `credit-view.test.tsx`.
- Blinking Dot: none yet; marks are made by money roles themselves. The 2B dot comes with 11e. Search: not joined.

## 13b Margin (built 6 Dec 2026)

The Margin page (Money, Margin, `/margin`) says what each sale earned. Plan: `norave-workspace/08-strategy/tech/PHASE-13-MONEY-PLAN.md`.

- **Sales are invoiced sales,** dated by the invoice: an invoice is issued at packing, so a pre-order shows when it is packed, not when it was paid. Every line of the issued invoices in the range (This month, Last month, 30 days, 90 days), store and Amazon, blank invoices too.
- **After the pieces (CM1):** the line's price before GST, less its share of a credit note on its invoice (a credit note covers the whole invoice and is shared by value), less what its pieces cost.
- **The cost of a piece,** in this order: a pre-order line takes its batch's purchase order (`purchases.LandedByVariant`: the price before GST with its share of freight and packing, and the goods' GST too when it may not be claimed back); a ready stock line the last order sent for that size on or before the sale's day; else the purchase cost in force that day (11b); else the batch's cost typed at Go ahead, a piece, when the batch has no purchase order. Nothing known: the line is listed apart under "No piece cost yet" with a link to set its cost, never counted as free.
- **Credited and back:** a credited order whose parcel came back costs nothing (the piece is back in stock); a lost parcel keeps its cost as a loss.
- **After fees and refunds (CM2):** less Razorpay's fee before its GST (Razorpay's fee already holds its GST, which is claimed back, so fee less tax; from Razorpay's live rows, shared across the order's lines by value), less a refund after packing with no credit note (part or goodwill), before its GST. Never both a credit note and a refund. A fee Razorpay has not reported yet is "Fee not known yet", never ₹0; Amazon lines too, as Amazon's fees are not read. Shipping joins when Shiprocket's costs come in (5a); marketing (CM3) with campaign spend (Phase 15).
- **Shown:** four tiles, sales and CM1 by day (Bklit area), then every order, size and batch, the weakest first, each linking to its order, the product at its purchase costs (`/products/<id>#costs` now opens at that part), or the batch.
- **Links in and out:** an order sheet (its invoice part), a product's Purchase cost and a batch page each have "See what it earned", opening Margin narrowed to that record over 12 months (`?order=`, `?product=`, `?batch=`; the page says "Only NRV-1192" with Show everything). Razorpay payouts has "See margins", and "Fee not known yet" on Margin links to payouts. Profit and loss (13c) and the dashboard (13d) will link here too.
- **Who:** money and costs rights both (owners, admins, finance); the route and the service check both; anyone else reads "Your role does not allow this" and does not see it in the menu. Reads only: no audit rows, no Blinking Dot (nothing new to notice).
- **Tests:** the cost order, credit notes, returns, refunds, fees and Amazon lines (`internal/finance/margin/margin_test.go`), the range rules, and a database test that runs every query on the development data and checks roles.

## 13c Profit and loss (built 6 Dec 2026)

Money, Profit and loss (`/profit`): a financial year (April to March, IST) month by month, with the year so far beside each month.

- **The lines:** sales before GST (issued invoices by their day), credit notes (by the note's day), cost of pieces sold (Margin's rule, a day at a time; lines with no cost are counted apart and the month warns that profit reads high, linking to Margin), gross profit, Razorpay's fees before their GST (every live row, refunded payments too, as Razorpay keeps its fee), running costs by category, profit.
- **Never twice:** an expense that names a purchase order (goods, freight, packing) and the Stock purchase category are in the cost of pieces, not running costs. A Razorpay bill typed as a Marketplace fees expense in a month with Razorpay's own fees is flagged as maybe counted twice.
- **Running costs:** before GST when the bill says the GST may be claimed back (the same rule purchase orders use), else the whole bill, in the bill's month (else the day it was paid). Expenses filters by the day paid, so a category's link can show a bill of a neighbouring month.
- **Cash in and out:** paid in by Razorpay (live payouts marked processed, by the payout's day), paid out for running costs and for stock bought (expenses the company paid, GST included, by the day paid); a partner's own payments are on Balances.
- **Links:** every line opens where it comes from (Invoices for the month, Margin, Razorpay payouts for the month, Expenses for the month and category, Purchase orders, Balances); Margin and Expenses link here (Expenses for its month).
- **Download for the CA:** one Download menu (the shared `DownloadMenu`, as on Expenses) with the year as a PDF (`invoicepdf.RenderPnl`: the NORAVÉ lockup, three figures, month by month, running costs as ink bars, cash in and out, each table closed under the year), a spreadsheet (a row per line, a column per month and the year, costs negative so columns add up) or Markdown. Money and costs rights and a fresh 2FA code; the audit log names the year and the format ("Downloaded the profit and loss of April 2026 to March 2027 as a PDF").
- **Who:** money and costs rights both, on the route and in the service. **Tests:** the year's edges in IST, a month adding up, the year as its months, the sheet (with a guard against formulas), and a database test on development data with roles and the download behind a fresh code.

## 13d The dashboard's overview (built 7 Dec 2026)

The dashboard's "These days" part (renamed from "The business" in D3, 8 Dec 2026) is for a range of days (Today, 7 days, 30 days, This month, Last month; in the address as `?range=`), after Needs you, which holds every count that waits on someone now.

- **The Sales card, five tiles at most,** each opening its page: paid orders and pieces sold in the days (Orders), paid by shoppers at checkout before refunds, real orders only (Razorpay payouts; money.view only; for today the same figure as `money_paise` of `GET /v1/orders/today`, which Mission Control's MCP `orders_today` reads), while paid orders and pieces count test orders everywhere but production, invoiced sales before GST, counted when packed (Profit and loss), and after the pieces (CM1, with its share of invoiced sales and how many lines have no cost; Margin). The two counts sit side by side; a money tile takes the whole row below 1280 px and three share a row from there, so an amount in lakhs never spills out of its tile. Under them the chart by day and one line, Refunds in the last 7 days, on its own clock as the list it opens. People without money read "Only owners, admins and finance see money." The old Today tiles left the page in D3: Orders today and Money in today are the Sales card on Today, Money this month is the card on This month (the default), To pack, Late, Long on the road and Open complaints are lines in Needs you, and Waiting to pack went with them. Sizes running low is its own tile under "The store and stock" (`GET /v1/purchase-orders/running-low`, which the MCP `dashboard` tool now reads too; the overview no longer carries `low` or `to_pack`, which Needs you reads from `GET /v1/orders/today`). Changing the days changes only the address in the browser, with no trip to the server, so on a lost connection the page stays and says its numbers are from the days before.
- **Charts:** invoiced sales and margin by day (Bklit area; a line says so until two days have sales), what sold (the six products that sold most, each opening Margin for that product) and where orders went (the states paid orders ship to).
- **Who sees what,** decided on the server (`GET /v1/dashboard/overview`, `internal/dashboard`): orders and states for orders.view, running low for purchases.view, sales and margin for money and costs rights (Margin's rule, the same numbers). A role with none of these sees no overview. The System overview on the dashboard stays short (status, speed, publishing queue); Jobs and Services stay on System.

## 13e The e-way bill flag (built 7 Dec 2026)

A consignment worth more than its limit, GST included, needs an e-way bill before it moves (Rule 138). Mission Control says when; it does not make the bill (NORAVÉ makes it on the portal, or Shiprocket on NORAVÉ's say-so).

- **The limits** are a card on Seller details: between states (the law's ₹50,000) and within the home state (the state's own notified limit, ₹50,000 until the CA confirms another). They live in their own row (`finance.eway_settings`), not in Seller details, because each Seller details save makes a version that invoices copy. Read by everyone who reads Seller details (owner, admin, finance); changed only by the owner, over the version read, audited (`eway.limits_saved`, before and after). Restore default puts back ₹50,000: the one amount with a default, because it is the law's (see `DEFAULTS.md`).
- **Invoices:** an issued invoice over its limit carries an "E-way bill" mark on the list and a line on its page; an order's invoice links to the order.
- **Orders:** the order's invoice part says "Needs an e-way bill before it ships". Whoever packs (owners, admins, operations) types the 12 digit number there (`PUT /v1/orders/{id}/eway`, `ops.order_eway`, audited `order.eway_set` with the number it replaced); finance sees it, editors and viewers see neither. A number is refused for an order whose invoice does not need one. Dispatch is not held back by a missing number: the line stays on the order until it is typed.
- **Purchase orders:** a maker without a GSTIN whose goods are over the lower of the two limits (the maker's state is not on record) gets a line that NORAVÉ makes the e-way bill for the goods coming in. People who do not see prices still see the line: it tells only that the value is over the limit.
- **Blinking Dot:** none. The line sits on the order the packer is already packing, and a new order already has its dot.
- **Code:** `internal/finance/eway` (`Needed`, `Limits`, the service and routes), the flags in `invoice` (Get, List, OfOrder), `orders.Detail.Eway`, `purchases` (Get). Tests: `TestNeeded`, `TestEwayLimitsHTTP`, `TestPackInvoiceHTTP` (an invoice over the limit asks for its number), `order-eway.test.tsx`.

## Next

11e the GSTR-2B upload, once a real file arrives from the owner.
