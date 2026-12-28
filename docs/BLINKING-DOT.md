# Blinking Dot

Mission Control's mark for anything new (S10a1-4, built 2 Dec 2026, plan in `norave-workspace/08-strategy/tech/BLINKING-DOT-PLAN.md`). Ask for it by name: "add a Blinking Dot".

## What a team member sees

1. **A dot on the menu tab.** Each tab with news shows its count and a dot. While it has news the person has not looked at yet, the tab sits in a **New** group at the top of the menu and its dot breathes. On a phone the menu button carries a dot too.
2. **Tap the tab.** Its page opens, the dots stop blinking and stay steady, and the tab springs back to its usual place in the menu. A thin **trail** (21st.dev's Gradient Tracing, made one shot in our tokens) runs from the tab's dot to the first row with news; the dot it lands on bounces once on a spring.
3. **The row.** A row with news has a dot. News whose row is on another page of the list is named under the heading ("New on other pages"), with its dot, so nothing hides on page 4.
4. **Open the row.** The trail runs on to the exact **part** waiting (the request to cancel, the parcel, the sizes), which scrolls into view and takes the keyboard focus. Once the part has been on screen for a moment it counts as **seen for that person only**; the dot stops blinking but stays until the sheet or page is closed.
5. **Mark all seen** at the top of a list clears that tab for that person.

Loud news (it waits on us, often with a clock) is the danger colour with a ring, and its label says "waiting on us"; quiet news is an ink dot. New loud news is announced once, politely, to screen readers. Reduced motion: steady dots, no trail, no bounce. Keyboard taps never get a trail.

## The kinds

The registry is `kinds` in `backend/internal/news/kinds.go` (the kinds worked out on read, such as failed jobs, GST due and payouts, have their readers in `readers.go`); each kind reads facts that already exist (no event writers) through one query in `db/queries/news.sql`, newest first, 100 at most, within the person's window (the later of 30 days ago and the day they joined).

| Kind | When | Tab, part | Permission | Loud |
|---|---|---|---|---|
| `order_paid` | An order is paid ("New reservation" when it holds a batch piece, ", a gift" after either for a gift) | Orders, the sheet itself | orders.view | |
| `cancel_requested` | A shopper asks to cancel | Orders, `cancel-request` | orders.view | Loud |
| `return_asked` | A shopper asks to return or exchange pieces (5b2) | Orders, `return-request` | orders.fulfil | Loud |
| `ticket_opened` | Help with an order | Complaints, `messages` | support.view | Loud |
| `shopper_wrote` | A shopper writes again on a ticket | Complaints, `messages` | support.view | Loud |
| `ticket_clock` | An open ticket passes 3 weeks, then 4 | Complaints, `clock` | support.view | Loud |
| `parcel_problem` | The courier says a parcel needs a look | Orders, `parcel` | orders.view | Loud |
| `parcel_long` | A parcel on its way past the Long on the road line in Sales, Delivery | Orders, `parcel` | orders.view | Loud |
| `parcel_back` | A parcel someone else marked as come back to us, waiting to be sent again or refunded | Orders, `parcel` | orders.view | Loud |
| `address_check` | The address check before dispatch (Phase 5a1) found something on a paid or packed order's current address (no courier reaches the pin code, no house number, very short, a made up phone) and nobody said "It is right"; keyed by the order and the address checked, so a changed address flagged again is news again | Orders, `address` (the Delivery part) | orders.fulfil (owners, admins, operations: the people who can put it right) | Loud |
| `pickup_failed` | A Shiprocket booking (Phase 5a2) whose pickup Shiprocket did not book, on a dispatched order, until a later ask works; keyed by the order and the time of the ask, so failing again after it was seen is news again. Since 5b3 also a return pickup Shiprocket did not book (part `return-request`, Returns and exchanges), until it is asked again or the return is on its way | Orders, `parcel` (Pack and dispatch) or `return-request` | orders.fulfil (owners, admins, operations: the people who can ask again) | Loud |
| `return_arrived` | A return or exchange the courier says reached us (Phase 5b4) and of which nobody has checked a piece in yet; keyed by the request, so checking any piece settles it | Orders, `return-request` (Returns and exchanges) | orders.fulfil (owners, admins, operations: the people who check it in) | Quiet |
| `review_new` | A buyer wrote or changed a review that waits to be read (Phase 8b); keyed by the review and when it changed, so changed words are news again | Reviews, `review` (the review's card) | reviews.manage (owners, admins and editors: the people who answer) | |
| `stock_low` | A size falls to its low stock line, or sells out | Products, `sizes` | catalog.view | |
| `batch_milestone` | A batch goes ahead, or is fully reserved | Batches, `reservations` | batches.view | |
| `batch_clock` | A batch's dispatch clock turns red (3 days) | Batches, `reservations` | batches.view | Loud |
| `refund_made` | A refund went through (not one the person made) | Orders, `refund` | money.view | |
| `refund_failed` | A refund the payment engine refused, until a later one of the same order goes through (13b-3d) | Orders, `refund` | money.view | Loud |
| `store_call_failed` | A change to the store gave up | System, `details` | outbox.manage | Loud |
| `amazon_difference` | A product newly differs from Amazon (not in a check the person ran) | Amazon, `differences` | amazon.view | |
| `people_forgotten` | A customer deleted their account on the store (Phase 6c): removed, or anonymised as orders stay for GST; the record names nobody | People, named under the heading (the person is gone from the list); a tap marks it seen | people.manage | |
| `code_nearly_used` | A redeem code with a limit reaches 80 percent of its uses (once per code, while it is on; Phase 7e) | Discounts, `uses` | price.change | |
| `creator_code_used` | An order is paid with a code that names a creator (one per order; Phase 7e). The plan said owners only; owners and admins both change codes, so both get it | Discounts, `uses` | price.change | |
| `list_joins` | People joined a Notify me list (one per list per day) | Lists, `joins` | people.view | |
| `waiting_by_phone` | A product or sold out size can be bought (ready stock, or an open batch) and people who left only a number still wait to be told (G5). Worked out on read; keyed by the list, the day it came in and how many wait; it goes once the list is marked told | Lists, `phone` | people.manage (owners, admins: they read the numbers and mark the list told) | Loud |
| `share_opened` | A share link was opened on the store (Phase 17c): one per link per IST day, the key holds the count, so more openings that day light it again | Share links, `openings` (who opened it, in the link's sheet) | catalog.manage (owners, admins and editors: the emails are people's) | |
| `site_link_broken` | A link on the live site (menu, footer, footer note, announcement bar, redirects, a page's button or featured piece) leads to a page no longer on the store, such as a product hidden after the footer that links to it was published (E1d). Worked out on read from the published site with the same checks publishing runs; keyed by the problem's words, so each broken link is its own news; it goes once the link is fixed and published or the page is back | Site content, `links` (the Before publishing list) | content.edit (owners, admins, editors: the people who can fix it) | Loud |
| `live_no_category` | A live product that no published category holds, so a shopper browsing the store never meets it (E3c). Worked out on read; keyed by the product and when it was last published, so publishing it again while still in no category is news again; it goes once a published category holds it. The product page's Readiness says the same and jumps to Where it shows, and Needs you counts these pieces and opens the list filtered to them | Products, `categories` (Where it shows on the product page) | catalog.manage (owners, admins, editors: the people who can put it in a category) | |
| `gst_due` | Last month's GSTR-1 (12th) or GSTR-3B (20th), from 5 days before | GST returns, `return` | invoices.view | Loud |
| `expense_share` | Another partner paid an expense in which the person (a partner) has a share; not the payer's own, not one the person added (Phase 9d) | Expenses, `split` | expenses.view (partners through `auth.Allowed`) | |
| `recurring_added` | A recurring cost added its month to Expenses by itself (Phase 11c). Money roles see every one; a partner sees the ones they share in (such an expense is not also an `expense_share`) | Expenses, `split` | expenses.view (partners through `auth.Allowed`) | |
| `recurring_paused` | A recurring cost paused itself: the partner who pays it left, no partners, its category archived or its vendor switched off (Phase 11c). Money roles and the paying partner; the row is `recurring-<id>`, and the Expenses list's "New on other pages" opens the Recurring view | Expenses, Recurring, the reason line | expenses.view | |
| `po_late` | An ordered purchase order past its ready day (IST), from the day after it (Phase 12a). Owners, admins, finance and operations; the row is the PO; the key holds the day, so a new day warns again; it stops once received, closed short or cancelled | Purchase orders, the row | purchases.view | Loud |
| `bis_expiry` | A maker's BIS licence entering its last 30 days (from 30 days before its last day), and again once ended (the day after). Owners, admins and finance; the row is the vendor; the key holds the stage and the last day, so a renewed licence with a new day starts again; a removed licence stops | Vendors, the row | vendors.manage | Loud |
| `task_assigned` | A board card someone else made for this person or changed to them, not yet done; the line names who gave it; the key holds the time it was given, so giving it again warns again (Phase 12e) | Board, the card | board.view | Quiet |
| `settlement_mismatch` | Something in Razorpay's payouts needs a look: a row the store does not know, another amount, a payment not paid out after 7 days, a failed payout, an adjustment, or Razorpay not answering (Phase 10; worked out on read, like `gst_due`) | Razorpay payouts, the item's line | money.view | Loud |
| `job_failed` | A worker job that touches money did not finish (recurring costs, scheduled prices, settling old cancel requests, sending changes to the store, reading Razorpay payouts); one item per job per IST day. A store call that gave up or Razorpay not answering does not fail its job (those have their own dots), so this always means the job itself broke (Phase 13a1) | System, the job's row on the Jobs card | audit.view | Loud |
| `job_failed_quiet` | A clean up job did not finish (uploads, bills, Amazon checks, seen news, sign in tries, old job runs, the store's hourly clean up, delivered parcels, order alerts); one per job per day (Phase 13a1) | System, the job's row | audit.view | Quiet |
| `scheduler_stopped` | No tick for over an hour where a scheduler runs the worker (staging and production, never localhost); worked out on read, as a stopped worker cannot say so; keyed by the last tick, so a new stop is news again (Phase 13a1) | System, the line above the jobs | audit.view | Loud |
| `sign_in_locked` | An account locked everywhere after 20 wrong sign in tries from many addresses (opening check 2, S14b); five from one address lock only that address, which is not news | Team, the person's row | team.view | Loud |
| `campaign_live` | A campaign reached its first day (IST) and is running (15b); the key holds the first day, so a campaign moved to a new first day is news again | Campaigns, the card | campaigns.view (owners, admins, editors, operations, viewers) | |
| `campaign_email_sent` | A campaign's email was handed to the store and started going out (15d), sent now or when its time came | Campaigns, the card | campaigns.view (owners, admins, editors, operations, viewers) | |
| `campaigns_held` | The store's send run stopped for the day's share (or Resend's day) while campaign emails still wait (15f); one per IST day, read from the `store_messages` run's reason | Campaigns, the Journeys tab's sending line (row `journeys`, part `sending`) | campaigns.view | |
| `campaigns_stopped` | The store's send run stopped because the email service refused the key or is not set up (15f); one per IST day | Campaigns, the Journeys tab's sending line | campaigns.send (owners and admins) | Loud |
| `app_connected` | An app such as Claude Code was connected to a member's account by MCP (Phase 18), with Look only or Look and change | Team, the member's row | team.view (owners and admins) | |
| `app_blocked` | An app was disconnected because its sign in came back after it was used, a copied refresh token (Phase 18) | Team, the member's row | team.view | Loud |
| `store_design` | The store design switch moved in a published site version (Phase 19a): team devices or everyone now see the new store, or everyone sees today's store again; not for the person who published it. Read from the published versions, with anything but team or everyone counted as today's store, as the store reads it | Site content, `design` (the Store design card; Mark all seen in the page header) | content.view (every role) | |
| `season_look` | The season's look turned on or off, or its dates moved while it runs by dates, in a published site version (W2); not for the person who published it. Dates saved while the look does not use them are not news | Site content, `season` (the Season look card; Mark all seen in the page header) | content.view (every role) | |
| `womens_side` | The women's side opened to everyone, put on for the team only or switched off in a published site version (H2); not for the person who published it. Its colours, menu and search words alone are not news | Site content, `women` (the Women's side card; Mark all seen in the page header) | content.view (every role) | |
| `season_stays` | A look put on by hand is still on the store past its time (W6): Christmas from 1 January, New Year from 11 January, until November; worked out on read, one item a year for each look. A look that runs by its dates leaves by itself and never shows here | Site content, `season` (the Season look card; Mark all seen in the page header) | store.design (owners and admins) | Loud |

Test orders count everywhere but production, so the dots can be tried before a real order. A role gets only the kinds whose screen it may open (a partner also those `auth.Allowed` adds, expenses); the server checks it on every read and every mark (`TestEveryRoleGetsItsKinds` pins the table).

## Adding a kind (the rule)

Every feature that creates something a team member should notice adds its kind in the same step:

1. **Query** in `db/queries/news.sql`: `item_key` (letters, digits and dashes, 64 at most), `row_id`, the time, the person's window and `with_test` if it is about orders, and `NOT EXISTS` against `admin.news_seen` for this kind. Then `sqlc generate`.
2. **Registry** entry in `kinds`: name, the screen's permission, tab (its menu link), part, loud or quiet, and a plain line for the menu and screen readers (no em dashes).
3. **Screen:** `<RowDot tab row />` on the list's row and card, `<NewsPart row part>` around the part in the sheet or page, `<MarkAllSeen tab />` in the page header, and `<NewsElsewhere tab shown onOpen />` above the list.
4. **Tests:** the role table test, a DB test or a unit test for the query's rule, and the journey in the browser as the owner and one limited role.
5. **Impact map:** every step's plan has the line "Blinking Dot: which kind, or none and why".

## Pieces

- Server: `internal/news` (registry, `Feed`, `Seen`, `Looked`, `SeenAll`, `Forget` on development only), routes `GET /v1/news`, `POST /v1/news/seen | looked | seen-all`, tables `admin.news_seen` and `admin.news_looked`, the worker's daily `news_purge` (seen rows older than 60 days).
- Screens: `components/shared/blinking-dot/` (`blinking-dot.tsx` the dot, `dot-trail.tsx` the trail, `config.ts` the `TRAIL_ON` switch), `features/news/` (`useNews` polls every 30 seconds and on focus; `RowDot`, `NewsPart`, `NewsElsewhere`, `MarkAllSeen`, `MenuNews`), and the New group in `components/shell/app-sidebar.tsx`.
- Development only: "Show my dots again" in the account menu clears the person's own seen and looked marks.

## Known limits

- Low stock reads stock on hand, not on hand minus open reservations.
- GST returns assume a monthly filer; there is no "filed" mark, so a return stays news until seen.
- A list with many news rows names the newest three on other pages; Mark all seen clears the rest.
