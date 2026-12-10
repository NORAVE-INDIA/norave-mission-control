# Returns and exchanges

What the team does with a shopper's request to return or exchange pieces (Phase 5b, built 9 and 10 Dec 2026). Plan and impact map: `norave-workspace/08-strategy/tech/PHASE-5B-RETURNS-PLAN.md`. The shopper's side (asking, the 7 days, the held size, the order page): the store's `docs/RETURNS.md`.

## The rules the screens follow

- A shopper asks within 7 days of delivery: a damaged or wrong piece with 1 to 4 photos, or another size of an unworn piece. Another size is held for them at once (`catalog.hold_for_exchange`, up to 21 days).
- No change of mind returns. NORAVÉ pays the return pickup. A refund is only what was paid for the piece.
- A piece that comes back worn, without its tags or damaged on an exchange is sent back to the shopper at NORAVÉ's cost, with a reason they read.

## The steps, in Orders, Return requests

1. **Asked (5b2).** The request shows on the order with its pieces, why, and the shopper's photos. Approve, or refuse with a reason the shopper is emailed (a held size goes back on sale). Blinking Dot `return_asked`, loud.
2. **The pickup (5b3).** On an approved request: Book the return pickup (Shiprocket picks the courier and charges its wallet; only on the live Mission Control), or Booked by hand with the courier and tracking number (the only way for a test order). The shopper is emailed the pickup and can no longer call it off. A pickup Shiprocket did not book shows its words and Ask for the pickup again (Blinking Dot `pickup_failed`). Each Shiprocket step is saved as it works in `ops.return_bookings`, so a booking stopped half way goes on from there and is never made twice.
3. **The piece arrives (5b4).** Scan a returned piece's barcode under Return requests (or open the order and choose Check this piece). Fine goes back in stock (`catalog.return_to_stock`, a "return" movement); not fine stays out with why, a note and an optional photo. Each check is a row in `ops.return_checks`, never changed after: a mistake is put right with Adjust stock. The first check tells the store the request is with us. Blinking Dot `return_arrived` (quiet) while Shiprocket says it reached us and nothing is checked.
4. **Settle (5b5).** Once every piece is checked: each piece is refunded, sent in the size held for it, or (only when none of it came back fine) sent back with a reason. A new size and a piece sent back go out on an exchange order with nothing to pay, packed and sent like any order. A refund asks a fresh code. Each return gets its own credit note for the refunded and exchanged pieces (`finance.credit_note_lines`). A refund that fails is `refund_failed`.

## Who may do what

| Role | Sees | Does |
|---|---|---|
| Owner, admin | Everything, photos and the address | Every step, the refund with a fresh code |
| Operations | Everything, photos and the address | Every step except the refund ("Only owners and admins refund.") |
| Finance | Requests, steps and outcomes, photos and the address | Nothing ("Returns are handled by operations.") |
| Editor, viewer | Requests, steps and outcomes, no photos or address | Nothing |

Permissions: `orders.fulfil` answers, books, checks and settles; `orders.refund` refunds; `orders.view_contact` sees photos and the shopper. Each is checked on the route and in the service.

## Search and connected apps (5b6)

- **Search bar:** returns are found by their number (R-1026), the order's number or a piece's name (close spellings too); by the shopper's name or email only for roles that see contact details. A result opens its order.
- **Apps (MCP):** `list_orders` with `status` returns reads the queue and `get_order` one order's requests. `answer_return` approves or refuses, `book_return_pickup` books the pickup (Shiprocket, by hand, or again) and `check_return_piece` checks a piece in, each asked first. Settling, refunds, the barcode scan and photos stay on the screen (`how_to_in_mission_control`).

## Where it lives

- Backend: `internal/orders/returns.go` (reading and answering), `return_pickup.go`, `return_checks.go`, `return_settle.go`, routes in `handler_returns.go`; app tools in `internal/mcp/tools_returns.go` and `answer_return` in `tools_fulfil.go`; search in `internal/search/sources.go`.
- Migrations: `00105_hold_for_exchange`, `00106_return_bookings`, `00107_return_checks`, `00108_credit_note_lines`. The requests themselves are the store's (`commerce.return_requests`, `return_lines`, `return_photos`); Mission Control changes them only through the store's signed calls.
- Screen: `frontend/src/features/orders/components/order-return.tsx` with `order-return-pickup.tsx`, `order-return-check.tsx`, `order-return-settle.tsx` and `return-scan.tsx`.
- Tests: `internal/app/returns_http_test.go`, `return_pickup_http_test.go`, `return_check_http_test.go`, `return_settle_test.go`, `mcp_returns_http_test.go`.
