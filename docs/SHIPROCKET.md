# Shiprocket by API (Phase 5a)

How Mission Control talks to Shiprocket with the API user saved in Integrations. Plan and reasons: `norave-workspace/08-strategy/tech/PHASE-5A-SHIPROCKET-PLAN.md`.

## The address check before dispatch (5a1)

- The worker job `address_checks` (every tick, up to 50 orders) checks each paid or packed real order's address: no courier reaches the pin code (asked of Shiprocket), no house, flat or plot number, a very short address, a made up phone. Checkout already refuses a wrong phone or pin code shape and a pin code of another state.
- What it found is kept in `ops.order_address_checks` with a fingerprint of the address (`ops.address_key`), so a changed address is checked again at once and loses an earlier "It is right".
- The order's Delivery part shows "Address needs a look before dispatch"; owners, admins and operations say "It is right" (audited `order.address_fine`). Blinking Dot `address_check`.

## Book with Shiprocket (5a2)

- On a packed real order, Pack and dispatch shows the couriers that take the parcel (price, days, rating), Shiprocket's pick first, and the wallet. Book makes Shiprocket's order, takes the tracking number (this charges the wallet), dispatches the order through the same path as by hand (courier "Shiprocket", the courier's price as the parcel charge, the On its way email), asks for the pickup and makes the label.
- Each step is saved in `ops.order_bookings` as it works. A booking is claimed first: a second tap or person is told it is being booked; a claim older than two minutes (Mission Control stopped mid booking) is taken over and goes on from the last step, so Shiprocket never gets the order twice.
- A pickup that fails shows its reason with "Ask for the pickup again" (also makes a missing label). Blinking Dot `pickup_failed`.
- A booking the order did not leave with (the dispatch was refused, for example the shopper asked to cancel in that moment) shows "Cancel the booking", which cancels it in Shiprocket and gives the wallet back.
- Roles: `orders.fulfil` books, asks and cancels. The price shows only to people who see parcel charges, the label (it carries the address) only to people with `orders.view_contact`.
- MCP: `get_couriers`, `book_shiprocket` (its preview names the courier and price), `book_together`, `ask_pickup_again`, `cancel_booking`, `mark_address_right`.

## Book together on batch day (5a3)

- In Orders, Packed, tick the orders and choose Book with Shiprocket. Each order is booked exactly as Book on its page, with Shiprocket's pick for its pin code (or the first courier when Shiprocket names none), one by one, so a refused order says why and never stops the rest.
- `POST /v1/orders/book-many` books in rounds of about 10 seconds and answers each order tried, the ones `left`, and `stopped` when no order can be booked now (the wallet too low, no pickup address, Shiprocket not set up or not answering, not live). The screen asks again with the left ones until none are, counting "Booking 8 of 12 done", then names each refused order with why.
- One audit row `orders.booked_together` per round, beside each order's own `order.booked`.
- Download for Shiprocket (the bulk file) and Match tracking stay beside it as the fallback.
- MCP: `book_together` does one round; the app sends `left` again.

## Money and safety

- Shiprocket has no test mode. Outside production, booking with the real Shiprocket is refused ("works only on the live Mission Control"); reading couriers and the wallet works everywhere.
- On this Mac, `SHIPROCKET_BASE=http://127.0.0.1:8193` in `backend/.env` points Mission Control at the stand-in (`go run ./cmd/devshiprocket`, started by `npm run mc` when the line is there). The stand-in: pin codes starting with 9 have no courier; a pretend wallet of ₹2,500; the first pickup ask for a pin code ending in 7 fails.
- Database tests use a fake Shiprocket through `app.Params.Shiprocket`.
