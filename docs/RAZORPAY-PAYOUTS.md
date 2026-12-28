# Razorpay payouts

Phase 10 (plan: `norave-workspace/08-strategy/tech/PHASE-10-SETTLEMENTS-PLAN.md`). Razorpay pays the store's money into the bank in batches (payouts; Razorpay calls them settlements), less its fee, the GST on that fee and any refunds. Mission Control reads Razorpay's own record and matches it to the store's payments and refunds.

## What a team member sees

- **Money, Razorpay payouts** (owners, admins and finance; `money.view`). Editors, operations, viewers and partners without money rights have no menu item and the API refuses them.
- **Needs a look**, at the top, each with a loud Blinking Dot (`settlement_mismatch`) and the order it is about: a Razorpay payment or refund the store does not know; one whose amount differs from the store's; a live payment captured more than 7 days ago that is not paid out; a payout that did not reach the bank; an adjustment by Razorpay; Razorpay refusing the keys or not answering. A payment, refund or adjustment can be marked reviewed for everyone (who and when, in the audit log); the dot's seen is per person, as always.
- **The month** (arrows, as on Expenses): paid into the bank, Razorpay fees (with the GST on them), the GST on the fees (may be claimed back), refunds taken back. Months are IST.
- **Payouts**, newest first: day, amount, how many paid and refunded, fees, bank reference, and "Paid in", "On its way" or "Did not reach the bank". One opens (`?payout=`) to every payment, refund and adjustment in it, each linked to its order, with Razorpay's fee and GST.
- **Check now** reads Razorpay at once. With no keys or only test keys the page says payouts come only with the live keys, and Check now stays off.

## How it works

- **Reading:** `internal/finance/payouts` (`client.go`) calls `GET /v1/settlements/recon/combined` (this month and last, in IST, 1,000 rows a page until a short page) and `GET /v1/settlements` with the live key ID and secret from the Vault (Integrations, Razorpay), read on every sync. A 429 is waited out and tried again; 401 is "Razorpay refused the saved keys", anything else "could not be reached". Keys are never logged or sent to the browser. Only ids, amounts, fees, method and times are kept: no notes, descriptions or card details.
- **Keeping:** `finance.razorpay_rows` by (mode, type, entity id) and `finance.razorpay_payouts` by (mode, id), upserted on every read, so running twice (the API and the worker at once) is safe; rows not settled yet belong to no payout. `finance.razorpay_sync` keeps when syncing first worked with live keys, when it last worked, and its last problem (cleared when the keys are no longer live).
- **When:** the worker's `razorpay_settlements` job, second last in every tick (half hourly, only `media_lighten` runs after it) so a slow Razorpay never holds up prices or store calls. No live keys: not set up. A Razorpay problem is kept and logged as a warning, never a failed tick.
- **Matching** (on read, `MatchedRows` and `NeedsLook`): only live Razorpay payments (`engine = 'razorpay' AND mode = 'live'`; simulator payments never). A payment by `provider_payment_id`; a refund by `provider_refund_id`, or when the store never got its id back (a timed out call), the same store payment's refund of the same amount. Not paid out: captured after the first live sync and more than 7 days before the last sync that worked, with no settled row and not refunded first, so a stop in syncing never fills the list.
- **Routes:** `POST /v1/payouts/check`, `GET /v1/payouts?month=`, `GET /v1/payouts/{setl_id}`, `POST /v1/payouts/rows/{type}/{id}/reviewed`, all `money.view`.
- **Pieces:** migration `00068_razorpay_payouts.sql`, queries `db/queries/razorpay_payouts.sql`, `internal/finance/payouts` (client, sync, read, handler), worker `cmd/worker/razorpay_payouts.go`, news kind `settlement_mismatch`, screens `features/finance/components/payouts-view.tsx` and `payout-sheet.tsx`, the shared `components/shared/month-stepper.tsx` and `lib/month.ts`.
- **Tests:** `client_test.go` (pages, refused keys, 429, a 502, a garbled answer, no answer, IST months), `TestPayoutsCheckHTTP` (roles, test keys, kept once, unsettled rows, a refused check kept as the problem and cleared when the keys go), `TestPayoutsMatchHTTP` (a match by id, a refund by its payment and amount, not ours, another amount, not paid out and the payments that are not, rows marked reviewed, finance's loud dot, an editor and a viewer refused), `payouts-view.test.tsx`.

## Known limits

- Tested against a fake Razorpay: real payouts exist only with live keys. Field types follow Razorpay's documentation as read on 5 Dec 2026.
- After more than a month without a sync, only the last two months are read again, so a payment settled in a month in between can show as not paid out until it is looked at in Razorpay.
- The Amazon half (Amazon's payouts) waits with Amazon.
