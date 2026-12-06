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

## Next

12b receiving and landed cost, 12c running low, 12d BIS licences, 12e the team board.
