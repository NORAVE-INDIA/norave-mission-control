# Sourcing

Phase 12: orders to makers, receiving them, what each piece really cost, and the team's board. Plan: `norave-workspace/08-strategy/tech/PHASE-12-SOURCING-PLAN.md`.

## 12a Purchase orders (built 6 Dec 2026)

An order to a maker for pieces of some sizes, at a price a piece before GST, ready by a day.

- **Where:** Store, Purchase orders (`/purchase-orders`, `?po=<id>` opens one). New purchase order opens a sheet: the vendor (an active one from Vendors), the batch it fills (optional: a pre-order batch takes that product's sizes only, one live order per batch), the ready by day, the sizes and a note.
- **Sizes:** Add a size picks from every size on sale (Add every size fills a batch's product). A new line starts at the size's last order price, else its purchase cost (11b); a line with no price is refused before sending ("or 0" for a free sample). Prices are before GST.
- **Draft, then ordered:** a draft changes freely (at the version read, so two people never overwrite each other). Save and order sends it to the maker: it needs the ready by day, checks again that the vendor is on, the batch still open and the sizes still on sale, and from then the sizes are fixed (the database refuses a line change once ordered). A draft left past its day still saves; ordering asks for a day to come.
- **Cancel** a draft or an ordered PO, with a reason; it keeps its number (PO-0001 up, never reused) and stays readable. Nothing is deleted. Received and Closed short come with 12b.
- **Late:** an ordered PO past its ready day (IST) shows Late and a loud dot (`po_late`) for owners, admins, finance and operations, until it is received, closed short or cancelled.
- **Elsewhere:** the vendor's page lists its POs (`purchases.view`); the batch's page names its PO (a link with `purchases.view`, the number only otherwise). The search bar finds POs by number, vendor or the batch's product.
- **Store:** not touched. POs live in `finance`, where the store has no rights.

### Who may do what

| Role | Sees | Makes, orders, cancels |
|---|---|---|
| Owner, admin, finance | every PO with prices | yes |
| Operations | every PO without prices (they deal with makers) | no ("Owners, admins and finance make purchase orders.") |
| A partner with another role, editor, viewer | none (a batch's PO number only) | no |

Permissions `purchases.view` (owner, admin, finance, operations) and `purchases.manage` (owner, admin, finance); prices also need `costs.view`.

### Code

- Tables `finance.purchase_orders`, `finance.purchase_order_lines`, sequence `finance.purchase_order_number`, the draft-only trigger (migration `00075_purchase_orders.sql`); queries `db/queries/finance_purchases.sql`, `SearchPurchaseOrders` in `search.sql`, `NewsPurchaseOrdersLate` in `news.sql`.
- Service `internal/finance/purchases` (List, Get, FormFor, Save, Order, Cancel; permission and audit inside each). Audit `purchase_order.added`, `.changed`, `.ordered`, `.cancelled`.
- Routes `GET /v1/purchase-orders`, `GET /v1/purchase-orders/form`, `GET /v1/purchase-orders/{id}`, `POST /v1/purchase-orders`, `PUT /v1/purchase-orders/{id}`, `POST /v1/purchase-orders/{id}/order`, `POST /v1/purchase-orders/{id}/cancel`.
- Screens `features/finance/components/purchase-orders-view.tsx`, `po-sheet.tsx`, `po-lines.tsx`, hooks `features/finance/api/purchase-orders.ts`.
- Tests: `internal/app/purchases_http_test.go` (roles, prices hidden, start prices, versions, ordering and the recheck, the trigger, a switched off vendor, batches, the late dot, search, cancel, audit), `internal/finance/purchases/types_test.go`, `internal/auth/permissions_test.go`, `internal/news/news_test.go`, `purchase-orders-view.test.tsx`.
- Blinking Dot: `po_late` (`docs/BLINKING-DOT.md`). Search: purchase orders (`docs/SEARCH.md`).

## 12b1 Receiving (built 6 Dec 2026)

- **Receive pieces** on an ordered order (owners, admins and operations: whoever brings stock in): count what came in per size (it starts at what is still to come); it goes into stock as ready to ship, a restock movement per size noted "Received on PO-0007", with a receipt row against the order, all in one save. Part or all; each size shows "6 of 10 in". More than ordered asks first ("Take them in anyway"). A save sent again (its answer lost) adds nothing; a changed count under the same save, or a count already used on another order or a Stock in, is refused in plain words. Once every size is in, the order is Received. An archived size takes no stock in (take it off the count).
- **Close short** (owners, admins, finance), with a reason, when the rest is not coming: what came in stays, the order is no longer late. Cancel is only before any piece is in.
- **A batch's order** is never received or closed by hand: Go ahead on the batch sends a draft order to the maker (after the same checks as Order: the vendor on, every size still sold; a ready day gone by becomes the batch's dispatch day), and Arrived records the good pieces against it and marks it Received; a draft made after Go ahead is sent and received at arrival. The Go ahead form fills the maker from the order's vendor. The order keeps its own ordered and received rows in the audit log.
- **Locks:** a batch, then its order, then sizes in one fixed order; Receive takes the order, then sizes in the same fixed order, so two saves never wait on each other.
- **Code:** migration `00076_purchase_receipts.sql` (`finance.purchase_order_receipts`, append only, tied to the order's line, unique per save key and per batch); `internal/finance/purchases/states.go` (Order, Cancel, CloseShort, Receive); `catalog.ReceiveIn` (`internal/catalog/stock.go`); `internal/catalog/batch_po.go`; routes `POST /v1/purchase-orders/{id}/receive` (key, lines, over) and `/close-short`; screens `po-receive.tsx`, `po-sheet.tsx`. Audit `purchase_order.received`, `.closed_short`. Tests: `TestPurchaseReceivingHTTP`, `purchase-orders-view.test.tsx`.

## 12b2 Money on an order and landed cost (built 6 Dec 2026)

- **An expense names the order it pays** (the expense form, under "Purchase order it pays"): the goods (an advance, the balance, any number of them) or freight and packing (the courier, the boxes). Expenses stay the one record of money paid; nothing is typed twice. Only people who see purchase orders (owners, admins, finance, operations) choose it; a partner without that right reads "Pays PO-0042, freight and packing" and a save from them keeps the stored link. A cancelled order cannot be chosen; one cancelled after it was chosen stays on the expense.
- **The order shows what was paid** (owners, admins, finance, who see prices): the goods paid with GST against the order's value before GST, and freight and packing before GST, with a link to each expense. A deleted expense leaves at once.
- **Landed cost a piece** on each line: the price a piece plus freight and packing spread by line value over the pieces in (the pieces ordered until any come in); the last line takes the rounding paise. Freight counts its taxable value when its GST can be claimed back (input credit eligible, the seller's GSTIN on it, not marked blocked), else its whole total. Landed cost stays on the order and never feeds the product's purchase cost (it would count twice).
- **A batch with an order costs what its order does:** the batch page reads the order's value, and Go ahead refuses a typed cost ("This batch's cost comes from PO-0007.").
- **Code:** migration `00077_expense_purchase_orders.sql` (`purchase_order_id`, `purchase_part`, both or neither); queries `ExpensePurchasePicks`, `PurchaseOrderState`, `PurchaseOrderExpenses` in `finance_purchases.sql`; `landedCost` in `internal/finance/purchases/types.go`; the link in `internal/finance/expenses/service.go`; screens `expense-purchase.tsx`, `po-sheet.tsx` (`POMoney`), `batch-action-dialog.tsx`. Tests: `TestLandedCost`, `TestPurchaseMoneyHTTP`. `expense-sheet.tsx` is at 504 lines: split at its next change.

## 12c Running low (built 6 Dec 2026)

- **Purchase orders, Show: Running low** (`?view=low`), for everyone who sees purchase orders: the ready to ship sizes of live products whose stock free to sell (on hand less live holds) is at or under the size's low stock line, the same line the store uses for "only a few left". No second level; the line is still set on the product's size.
- **Each size shows** what is left, its line, pieces sold in the last 30 days (less those put back by a cancelled or returned order), pieces still to come on ordered POs, and how many more bring it back above its line once those come in ("Covered by what is on order" when they already do).
- **Grouped by maker:** the vendor of the size's last order sent to a maker, else of its purchase cost, only while that vendor is on; a draft never picks the maker. Sizes with neither sit under "No maker on record".
- **Order more** (owners, admins, finance) opens a new draft to that maker with each size that still needs pieces, at that count and at the last sent order's price (else the purchase cost); nothing is saved until the person saves it, and every check of a new order applies. Operations see the list without prices or Order more.
- **Not touched:** the low stock line, the `stock_low` Blinking Dot (still the news for a size falling to its line), the store.
- **Code:** query `RunningLow` in `finance_purchases.sql` (shortcut: at most 500 sizes); `Service.RunningLow` and `suggest` in `internal/finance/purchases`; route `GET /v1/purchase-orders/running-low`; screens `running-low-view.tsx`, `purchase-orders-view.tsx`, `po-sheet.tsx` (`start`). Tests: `TestSuggest`, `TestRunningLowHTTP`, `purchase-orders-view.test.tsx`.

## 12d BIS licences (built 6 Dec 2026)

- **On a vendor** (Vendors, the vendor sheet, BIS licences): the licence number (kept once among licences not removed), the Indian Standard, what it covers, the first and last day in force (IST days) and one optional file, a photo or the PDF, kept like expense bills (checked from its bytes, a photo re-encoded so no location survives, the private bucket, opened only through Mission Control; an upload never saved is cleared by the bills cleanup). Read by everyone who sees purchase orders; added, changed and removed by owners, admins and finance. Removing marks it and keeps it in the record; the database refuses deleting one.
- **State, a day at a time:** not yet in force, in force, ending soon (its last 30 days), ended. A vendor's BIS line is its best licence in force today, else ended, else none. The vendor list shows a "BIS ending" or "BIS ended" badge; purchase orders and the batch a PO fills say so in a line.
- **Footwear asks first:** Order on a purchase order (Save and order too) and Go ahead on a batch with an order, when any size's product has an HSN starting 64 or no HSN and the maker has no licence in force today: a 409 `BIS_ASK` the person answers with "Order anyway" or "Go ahead anyway" (`bis_ok`); the order's audit row says it went with no licence in force. Saying no leaves the draft saved, not ordered.
- **Blinking Dot** `bis_expiry` (loud, `vendors.manage`): a licence entering its last 30 days, and again once ended.
- **Not added:** licences in the search bar (few, read on the vendor).
- **Code:** migration `00078_vendor_licences.sql`; queries `finance_vendor_licences.sql`, `NewsBISExpiry`; `internal/finance/vendors/licences.go`; the shared rules `catalog.BISAsk`, `LicenceState`, `BISOf`, `VendorBIS` (`internal/catalog/batch_po.go`, as purchase orders and batches both need them); file checks shared from `expenses` (`ReadyFile`, `DeclaredKind`, `QuarantineKey`); routes `POST /v1/vendors/licence-files`, `POST|PUT /v1/vendors/{id}/licences[/{licence}]`, `POST .../remove`, `GET .../file`; screens `vendor-licences.tsx`, `po-sheet.tsx` (the ask), `batch-action-dialog.tsx` (Go ahead anyway). Tests: `TestLicenceState`, `TestVendorLicencesHTTP`, `vendors-view.test.tsx`, `purchase-orders-view.test.tsx`.

## 12e The team board (built 6 Dec 2026)

- **Board** (`/board`, in Overview under Dashboard): cards in To do, Doing and Done, read by every role. A card says what needs doing, a note, who it is for (one team member or anyone), a due day (late ones marked) and optionally a Mission Control page (pasted from the address bar; another site is refused). Done cards moved more than 30 days ago fold under "Done before".
- **Built after Velocity's board** (`velocity/frontend/src/components/board`): drag with dnd-kit (a mouse after a small move, a finger after a long press, or the keyboard: Space to pick up, arrows, Space to drop), the card lifted under the pointer and the column lit; a toolbar with the count, search (what or the note), For (everyone, me, each person with their count, anyone), one board or a row per person (folding rows), and the order (due day first, newest moved, A to Z), all kept in the address. Every card's menu also moves, changes and removes it (phones, screen readers).
- **Who may do what:** `board.view` every role; `board.use` every role but viewer. A card is changed, moved and removed by its maker, the person it is for, owners and admins; the server checks each. A viewer reads only and is told so.
- **Blinking Dot** `task_assigned` (quiet): a card someone else gave you, naming who gave it; giving it again warns again.
- **Search:** cards by what or the note, close spellings too, opening the board on the card (a folded Done card opens its fold).
- **Code:** migration `00079_board.sql` (`admin.board_cards`); queries `admin_board.sql`, `NewsTaskAssigned`, `SearchBoardCards`; `internal/board`; routes `GET /v1/board`, `POST /v1/board/cards`, `PUT /v1/board/cards/{id}`, `POST .../move`, `POST .../remove`; screens `features/board` (`board-view`, `board-column`, `board-card`, `board-toolbar`, `card-form`, `lib/board-filters`). Tests: `TestCleanLink`, `TestClean`, `TestMayChange`, `TestBoardPermissions`, `TestBoardHTTP`, `board-view.test.tsx`, `board-filters.test.ts`.

## Next

Phase 12 is built. Phase 13 next (see `ROADMAP-REVISED.md`).
