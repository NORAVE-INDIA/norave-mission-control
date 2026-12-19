-- Orders (S9a-3). The store writes commerce.orders and everything under it; Mission Control reads them here. The
-- address copy and phone are read only for people with orders.view_contact, the service leaves them out otherwise.

-- name: OrdersList :many
-- One page of orders, newest first. status is optional (NULL means all); q matches the order number or its tracking
-- number (5a5), and the email
-- or the name on the order only when contact is true (people who may see them), so a search never reveals them.
SELECT o.id::text AS id, o.number, o.email::text AS email, COALESCE(o.ship_name, '')::text AS ship_name,
       o.status, o.total_paise, o.is_test, o.created_at, o.paid_at, o.version, COALESCE(o.gift, false)::bool AS gift,
       COALESCE((SELECT sum(l.quantity) FROM commerce.order_lines l WHERE l.order_id = o.id), 0)::int AS pieces,
       COALESCE(lp.method, '')::text AS pay_method, COALESCE(lp.status, '')::text AS pay_status,
       d.leave_by::date AS leave_by, COALESCE(d.waiting, false)::bool AS waiting, COALESCE(d.waiting_batch, 0)::int AS waiting_batch,
       COALESCE(o.courier, '')::text AS courier, COALESCE(o.awb, '')::text AS awb, o.shipped_at, o.delivered_at,
       COALESCE(h.reason, '')::text AS hold_reason, cr.requested_at AS cancel_requested_at,
       -- Long on the road (13b-3a): IST days on the road (ops.road_start: since it left us or was sent again, none while it
-- is back with us), and whether that reached the line in Sales, Delivery: the same rule as the tile and the dot.
       COALESCE(CASE WHEN o.status = 'shipped' THEN ((now() AT TIME ZONE 'Asia/Kolkata')::date - ops.road_start(o.id, o.shipped_at)) END, 0)::int AS road_days,
       COALESCE(o.status = 'shipped' AND ((now() AT TIME ZONE 'Asia/Kolkata')::date - ops.road_start(o.id, o.shipped_at)) >= COALESCE(rd.days, 7), false)::bool AS long_on_road,
       -- Came back to us (13b-3c): back with us and waiting to be sent again or refunded.
       EXISTS (SELECT 1 FROM ops.parcel_returns pr WHERE pr.order_id = o.id AND pr.settled_at IS NULL)::bool AS came_back,
       -- A return or exchange in progress (5b2): its step, and whether a piece changes size.
       COALESCE(rq.state, '')::text AS return_state, COALESCE(rq.exchange, false)::bool AS return_exchange,
       count(*) OVER ()::bigint AS total_rows
FROM commerce.orders o
LEFT JOIN (SELECT road_days AS days FROM ops.delivery_settings ORDER BY version DESC LIMIT 1) rd ON true
-- A hold counts only while the order has not left us (13b-2a).
LEFT JOIN ops.order_holds h ON h.order_id = o.id AND o.status IN ('paid', 'packed')
-- The shopper's open request to cancel (S10a1-2): its own list, and To pack leaves those orders out.
LEFT JOIN commerce.cancel_requests cr ON cr.order_id = o.id AND cr.state = 'open'
-- The one return or exchange in progress on the order, if any (the store allows one at a time).
LEFT JOIN LATERAL (
    SELECT rr.state, rr.asked_at, rr.exchange_order_id IS NOT NULL AS exchange
    FROM commerce.return_requests rr WHERE rr.order_id = o.id AND rr.closed_at IS NULL
    ORDER BY rr.asked_at DESC LIMIT 1
) rq ON true
LEFT JOIN LATERAL (
    SELECT p.method, p.status FROM commerce.payments p WHERE p.order_id = o.id ORDER BY p.created_at DESC, p.id DESC LIMIT 1
) lp ON true
-- When the order should leave us (its latest line date), and whether a pre-order piece waits for its batch to arrive.
LEFT JOIN LATERAL (
    SELECT max(l.dispatch_by) AS leave_by,
           bool_or(b.id IS NOT NULL AND b.state NOT IN ('ready', 'dispatched')) AS waiting,
           min(b.number) FILTER (WHERE b.state NOT IN ('ready', 'dispatched')) AS waiting_batch
    FROM commerce.order_lines l LEFT JOIN catalog.batches b ON b.id = l.batch_id
    WHERE l.order_id = o.id
) d ON true
-- On hold is its own list, so To pack and Packed leave held orders out.
WHERE (sqlc.narg(status)::text IS NULL
       OR (sqlc.narg(status)::text = 'held' AND h.order_id IS NOT NULL AND cr.order_id IS NULL)
       OR (sqlc.narg(status)::text = 'cancel_requested' AND cr.order_id IS NOT NULL)
       -- Returns (5b2): every order with a return or exchange in progress, whatever its step.
       OR (sqlc.narg(status)::text = 'returns' AND rq.state IS NOT NULL)
       -- Refunded lately (D1): the dashboard's Refunds tile, so the same rule as OrdersToday's refunded count.
       OR (sqlc.narg(status)::text = 'refunds' AND NOT o.is_test AND EXISTS (
           SELECT 1 FROM commerce.refunds r WHERE r.order_id = o.id AND r.status = 'processed' AND r.created_at >= now() - interval '7 days'))
       OR (o.status = sqlc.narg(status)::text AND (h.order_id IS NULL OR sqlc.narg(status)::text NOT IN ('paid', 'packed'))
           AND (cr.order_id IS NULL OR sqlc.narg(status)::text <> 'paid')))
  AND (sqlc.narg(q)::text IS NULL OR o.number ILIKE '%' || sqlc.narg(q)::text || '%'
       OR o.awb ILIKE '%' || sqlc.narg(q)::text || '%'
       OR (sqlc.arg(contact)::bool AND (o.email::text ILIKE '%' || sqlc.narg(q)::text || '%'
                                        OR o.ship_name ILIKE '%' || sqlc.narg(q)::text || '%')))
-- To pack (paid) is a queue: the earliest leave-by date first, then the oldest order. On its way (shipped) shows the
-- longest on the road first. Every other list is newest first.
-- Returns waiting for an answer first, then the oldest request: the queue the team works through.
ORDER BY CASE WHEN sqlc.narg(status)::text = 'returns' THEN rq.state <> 'asked' END ASC,
         CASE WHEN sqlc.narg(status)::text = 'returns' THEN rq.asked_at END ASC,
         CASE WHEN sqlc.narg(status)::text = 'paid' THEN d.leave_by END ASC NULLS LAST,
         CASE WHEN sqlc.narg(status)::text = 'paid' THEN o.created_at END ASC,
         -- Back with us (no road start) first, they wait on us; then the longest on the road (13b-3c).
         CASE WHEN sqlc.narg(status)::text = 'shipped' THEN ops.road_start(o.id, o.shipped_at) END ASC NULLS FIRST,
         CASE WHEN sqlc.narg(status)::text = 'shipped' THEN o.shipped_at END ASC,
         o.created_at DESC, o.id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: OrderStatusCounts :many
-- How many orders are in each state, for the tabs. Orders still waiting for payment are not counted.
-- A held order counts under held, not under To pack or Packed.
-- An order the shopper asked to cancel counts under cancel_requested, first: it waits for a decision.
-- A return in progress is counted again under returns, which the tab shows on its own.
SELECT (CASE WHEN cr.order_id IS NOT NULL THEN 'cancel_requested' WHEN h.order_id IS NOT NULL THEN 'held' ELSE o.status END)::text AS status,
       count(*)::int AS n
FROM commerce.orders o
LEFT JOIN ops.order_holds h ON h.order_id = o.id AND o.status IN ('paid', 'packed')
LEFT JOIN commerce.cancel_requests cr ON cr.order_id = o.id AND cr.state = 'open'
WHERE o.status <> 'pending_payment'
GROUP BY 1
-- Returns (5b2) is a list of its own across states: the orders stay counted under Delivered too.
UNION ALL
SELECT 'returns'::text, count(*)::int FROM commerce.return_requests WHERE closed_at IS NULL;

-- name: OrdersByBatch :many
-- One page of the paid and later orders holding pieces of one batch, newest first.
SELECT o.id::text AS id, o.number, o.email::text AS email, COALESCE(o.ship_name, '')::text AS ship_name,
       o.status, o.total_paise, o.is_test, o.created_at, o.paid_at, COALESCE(o.gift, false)::bool AS gift,
       COALESCE(sum(l.quantity), 0)::int AS pieces,
       -- The piece numbers are gathered apart, so a line holding two numbers never counts its pieces twice.
       COALESCE((SELECT array_agg(n ORDER BY n) FROM commerce.order_lines l2 CROSS JOIN LATERAL unnest(l2.piece_nos) AS n
                 WHERE l2.order_id = o.id AND l2.batch_id = sqlc.arg(batch_id)::uuid), '{}')::int[] AS piece_nos,
       count(*) OVER ()::bigint AS total_rows
FROM commerce.orders o
JOIN commerce.order_lines l ON l.order_id = o.id AND l.batch_id = sqlc.arg(batch_id)::uuid
WHERE o.status <> 'pending_payment'
GROUP BY o.id
ORDER BY o.created_at DESC, o.id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: OrderGet :one
SELECT o.id::text AS id, o.number, o.email::text AS email, COALESCE(o.customer_id::text, '')::text AS customer_id, o.status,
       o.subtotal_paise, o.shipping_paise, o.discount_paise, o.total_paise, COALESCE(o.code, '')::text AS code,
       COALESCE(o.ship_name, '')::text AS ship_name, COALESCE(o.ship_phone, '')::text AS ship_phone,
       COALESCE(o.ship_line1, '')::text AS ship_line1, COALESCE(o.ship_line2, '')::text AS ship_line2,
       COALESCE(o.ship_landmark, '')::text AS ship_landmark, COALESCE(o.ship_city, '')::text AS ship_city,
       COALESCE(o.ship_state_code, '')::text AS ship_state_code, COALESCE(o.ship_pincode, '')::text AS ship_pincode,
       COALESCE(o.ship_note, '')::text AS ship_note, COALESCE(o.gstin, '')::text AS gstin,
       COALESCE(o.pay_engine, '')::text AS pay_engine, COALESCE(o.pay_mode, '')::text AS pay_mode, o.is_test,
       o.created_at, o.paid_at, o.cancelled_at, COALESCE(o.cancel_reason, '')::text AS cancel_reason,
       o.version, COALESCE(o.courier, '')::text AS courier, COALESCE(o.awb, '')::text AS awb,
       COALESCE(o.track_url, '')::text AS track_url, o.shipped_at, o.delivered_at,
       (SELECT p.charge_paise FROM ops.order_parcels p WHERE p.order_id = o.id) AS charge_paise,
       -- An exchange order (5b5): the order whose return it settles, by id and number; "" for any other order.
       COALESCE(xf.id::text, '')::text AS exchange_of_id, COALESCE(xf.number, '')::text AS exchange_of,
       -- A gift (U7): the parcel carries no prices and the note goes on a card.
       COALESCE(o.gift, false)::bool AS gift, COALESCE(o.gift_note, '')::text AS gift_note
FROM commerce.orders o
LEFT JOIN LATERAL (SELECT f.id, f.number FROM commerce.return_requests rr JOIN commerce.orders f ON f.id = rr.order_id
                   WHERE rr.exchange_order_id = o.id LIMIT 1) xf ON true
WHERE o.id = sqlc.arg(id)::uuid;

-- name: OrderLines :many
SELECT l.id::text AS id, l.product_name, l.sku, l.size, l.colour, l.unit_price_paise, l.quantity, l.line_total_paise, l.discount_paise,
       COALESCE(l.sent_back, false)::bool AS sent_back, COALESCE(l.batch_id::text, '')::text AS batch_id, COALESCE(b.number, 0)::int AS batch_number, l.dispatch_by,
       COALESCE(l.piece_nos, '{}')::int[] AS piece_nos,
       -- A pre-order piece can be packed once its batch has arrived; a Ready to ship piece always can.
       (b.id IS NULL OR b.state IN ('ready', 'dispatched'))::bool AS arrived,
       -- The size's barcode now, so packing can check each piece by scanning (Phase 3); empty when it has none.
       COALESCE(bc.code, '')::text AS barcode,
       -- Every code the size ever had, so a piece still wearing a replaced label is accepted too.
       COALESCE((SELECT array_agg(x.code ORDER BY x.code) FROM catalog.barcodes x WHERE x.variant_id = l.variant_id), '{}')::text[] AS barcodes
FROM commerce.order_lines l
LEFT JOIN catalog.batches b ON b.id = l.batch_id
LEFT JOIN catalog.barcodes bc ON bc.variant_id = l.variant_id AND bc.status = 'active'
WHERE l.order_id = sqlc.arg(order_id)::uuid
ORDER BY l.created_at, l.id;

-- name: OrderPayments :many
SELECT p.id::text AS id, p.engine, p.mode, p.provider_order_id, COALESCE(p.provider_payment_id, '')::text AS provider_payment_id,
       p.amount_paise, p.status, COALESCE(p.method, '')::text AS method, COALESCE(p.failure_reason, '')::text AS failure_reason,
       p.captured_at, p.created_at
FROM commerce.payments p
WHERE p.order_id = sqlc.arg(order_id)::uuid
ORDER BY p.created_at, p.id;

-- name: OrderRefunds :many
SELECT r.id::text AS id, r.amount_paise, r.reason, COALESCE(r.provider_refund_id, '')::text AS provider_refund_id,
       r.status, r.actor, COALESCE(s.full_name, '')::text AS actor_name, r.created_at, r.updated_at
FROM commerce.refunds r
LEFT JOIN admin.staff_users s ON s.id = CASE WHEN r.actor ~ '^mc:[0-9a-f-]{36}$' THEN substr(r.actor, 4)::uuid END
WHERE r.order_id = sqlc.arg(order_id)::uuid
ORDER BY r.created_at, r.id;

-- name: OrderEvents :many
-- The order's timeline. A Mission Control actor is shown by name; the id is cast only when well formed, so the
-- staff key is matched by its index and a strange actor never breaks the query.
SELECT e.id, COALESCE(e.from_status, '')::text AS from_status, e.to_status, e.actor,
       COALESCE(s.full_name, '')::text AS actor_name, COALESCE(e.note, '')::text AS note, e.created_at
FROM commerce.order_events e
LEFT JOIN admin.staff_users s ON s.id = CASE WHEN e.actor ~ '^mc:[0-9a-f-]{36}$' THEN substr(e.actor, 4)::uuid END
WHERE e.order_id = sqlc.arg(order_id)::uuid
ORDER BY e.created_at, e.id;

-- name: OrderEmails :many
-- The order emails the store tried, and how each went (sent, failed, or email not set up).
SELECT e.kind, e.status, e.at FROM commerce.order_emails e WHERE e.order_id = sqlc.arg(order_id)::uuid ORDER BY e.at, e.id;

-- name: BatchState :one
-- A batch's state, so its orders are refunded only while it can still be called off.
SELECT b.state FROM catalog.batches b WHERE b.id = sqlc.arg(batch_id)::uuid;

-- name: BatchOrdersToRefund :many
-- The paid orders still holding pieces of a batch, oldest first, for calling the batch off.
SELECT o.id::text AS id, o.number, o.created_at
FROM commerce.orders o
WHERE o.status = 'paid'
  AND EXISTS (SELECT 1 FROM catalog.batch_pieces x WHERE x.batch_id = sqlc.arg(batch_id)::uuid AND x.order_id = o.id AND x.state = 'held')
ORDER BY o.created_at, o.id
LIMIT 100;

-- name: BatchHeldOrders :one
-- How many orders still hold pieces of a batch.
SELECT count(DISTINCT x.order_id)::int FROM catalog.batch_pieces x WHERE x.batch_id = sqlc.arg(batch_id)::uuid AND x.state = 'held';

-- Pack, dispatch and delivered (S10a1-1). Each runs the store's own order function as mc_api, which checks the move,
-- the order's version and who may make it.

-- name: OrderForFulfil :one
SELECT o.number, o.status, o.version, o.is_test, COALESCE(o.courier, '')::text AS courier, COALESCE(o.awb, '')::text AS awb,
       EXISTS (SELECT 1 FROM commerce.order_lines l JOIN catalog.batches b ON b.id = l.batch_id
               WHERE l.order_id = o.id AND b.state NOT IN ('ready', 'dispatched'))::bool AS waiting,
       COALESCE((SELECT h.reason FROM ops.order_holds h WHERE h.order_id = o.id), '')::text AS hold_reason
FROM commerce.orders o WHERE o.id = sqlc.arg(id)::uuid;

-- name: PackOrder :one
SELECT commerce.transition_order(sqlc.arg(order_id)::uuid, 'packed', sqlc.arg(actor)::text, NULL, NULL, NULL,
                                 sqlc.arg(expected_version)::int)::int AS version;

-- name: CancelPackedOrder :one
-- A packed order cancelled in Mission Control (nothing has left us): its pieces go back, then the store refunds it.
SELECT commerce.transition_order(sqlc.arg(order_id)::uuid, 'cancelled', sqlc.arg(actor)::text, sqlc.arg(note)::text, NULL, NULL,
                                 sqlc.arg(expected_version)::int)::int AS version;

-- name: ShipOrder :one
SELECT commerce.mc_ship_order(sqlc.arg(order_id)::uuid, sqlc.arg(actor)::text, sqlc.arg(courier)::text, sqlc.arg(awb)::text,
                              sqlc.narg(track_url)::text, sqlc.arg(expected_version)::int)::int AS version;

-- name: DeliverOrder :one
SELECT commerce.mc_deliver_order(sqlc.arg(order_id)::uuid, sqlc.arg(actor)::text, sqlc.arg(delivered_on)::date,
                                 sqlc.arg(expected_version)::int)::int AS version;

-- name: BatchNewDate :many
-- The orders of a batch take its new dispatch date; the paid ones come back, to email each shopper (13b-2c).
SELECT order_id::text FROM commerce.mc_batch_new_date(sqlc.arg(batch_id)::uuid, sqlc.arg(actor)::text, sqlc.arg(dispatch_by)::date);

-- name: ChangeAddress :one
SELECT commerce.mc_change_address(sqlc.arg(order_id)::uuid, sqlc.arg(actor)::text, sqlc.arg(name)::text, sqlc.arg(phone)::text,
                                  sqlc.arg(line1)::text, sqlc.arg(line2)::text, sqlc.arg(landmark)::text, sqlc.arg(city)::text,
                                  sqlc.arg(state_code)::text, sqlc.arg(pincode)::text, sqlc.arg(note)::text, sqlc.arg(reason)::text,
                                  sqlc.arg(expected_version)::int)::int AS version;

-- name: CorrectTracking :one
SELECT commerce.mc_correct_tracking(sqlc.arg(order_id)::uuid, sqlc.arg(actor)::text, sqlc.arg(courier)::text, sqlc.arg(awb)::text,
                                    sqlc.narg(track_url)::text, sqlc.arg(note)::text, sqlc.arg(expected_version)::int)::int AS version;

-- name: SaveOrderParcel :exec
-- What the courier charged for this parcel, typed at dispatch.
INSERT INTO ops.order_parcels (order_id, charge_paise, created_by, created_by_name)
VALUES (sqlc.arg(order_id)::uuid, sqlc.narg(charge_paise), sqlc.narg(created_by)::uuid, sqlc.arg(created_by_name))
ON CONFLICT (order_id) DO UPDATE SET charge_paise = EXCLUDED.charge_paise, updated_at = now();

-- name: BatchOrdersWaiting :one
-- Orders holding a batch's pieces that have not left us yet: the batch is not dispatched while any waits. on_other
-- counts those that also wait for another batch to arrive, so the message can say why they cannot go yet.
SELECT count(DISTINCT o.id)::int AS waiting,
       (count(DISTINCT o.id) FILTER (WHERE EXISTS (
         SELECT 1 FROM commerce.order_lines l2 JOIN catalog.batches b2 ON b2.id = l2.batch_id
         WHERE l2.order_id = o.id AND b2.id <> sqlc.arg(batch_id)::uuid AND b2.state NOT IN ('ready', 'dispatched'))))::int AS on_other
FROM commerce.orders o
JOIN commerce.order_lines l ON l.order_id = o.id AND l.batch_id = sqlc.arg(batch_id)::uuid
WHERE o.status IN ('paid', 'packed');

-- name: OrderHold :one
-- 13b-2a: why an order is held and who held it.
SELECT h.reason, h.created_by_name, h.created_at FROM ops.order_holds h WHERE h.order_id = sqlc.arg(order_id)::uuid;

-- name: HoldOrder :execrows
-- A second hold on an order already held changes nothing.
INSERT INTO ops.order_holds (order_id, reason, created_by, created_by_name)
VALUES (sqlc.arg(order_id)::uuid, sqlc.arg(reason)::text, sqlc.narg(created_by)::uuid, sqlc.arg(created_by_name)::text)
ON CONFLICT (order_id) DO NOTHING;

-- name: ReleaseHold :one
DELETE FROM ops.order_holds WHERE order_id = sqlc.arg(order_id)::uuid RETURNING reason;

-- name: OrderNotes :many
-- Team notes on an order, oldest first. Never shown to the shopper.
SELECT n.body, n.created_by_name, n.created_at FROM ops.order_notes n WHERE n.order_id = sqlc.arg(order_id)::uuid ORDER BY n.created_at, n.id;

-- name: AddOrderNote :exec
INSERT INTO ops.order_notes (order_id, body, created_by, created_by_name)
VALUES (sqlc.arg(order_id)::uuid, sqlc.arg(body)::text, sqlc.narg(created_by)::uuid, sqlc.arg(created_by_name)::text);

-- name: OrderInvoiceLines :many
-- What an order's invoice is made of (13c-1): each line as bought, with its product's HSN, GST rule and unit today.
-- The price is the one paid (kept on the line); the tax rule comes from the product, as on a hand made invoice.
SELECT l.product_name, l.sku, l.size, l.colour, l.unit_price_paise, l.quantity, l.discount_paise,
       COALESCE(l.piece_nos, '{}')::int[] AS piece_nos, COALESCE(b.number, 0)::int AS batch_number,
       COALESCE(v.product_id::text, '')::text AS product_id, l.variant_id::text AS variant_id,
       p.hsn_code, p.gst_rate_bp, p.gst_over_rate_bp, p.gst_band_limit_paise, p.net_quantity_unit
FROM commerce.order_lines l
LEFT JOIN catalog.batches b ON b.id = l.batch_id
LEFT JOIN catalog.variants v ON v.id = l.variant_id
LEFT JOIN catalog.products p ON p.id = v.product_id
-- A piece sent back to the shopper on an exchange order (5b5) is theirs already: it is not supplied again.
WHERE l.order_id = sqlc.arg(order_id)::uuid AND NOT COALESCE(l.sent_back, false)
ORDER BY l.created_at, l.id;

-- name: OrderPieceLabels :many
-- What each piece's own label prints (13c-5, Legal Metrology): the line as bought, the variant's MRP today (none means
-- the label is refused, never a selling price printed as MRP) and the product's legal details, the same ones the
-- store's product page shows.
SELECT l.product_name, l.sku, l.size, l.colour, l.quantity,
       COALESCE(l.piece_nos, '{}')::int[] AS piece_nos, COALESCE(b.number, 0)::int AS batch_number,
       COALESCE(v.product_id::text, '')::text AS product_id,
       v.mrp_paise,
       p.net_quantity_count, p.net_quantity_unit, p.made_on, p.made_kind, p.maker_name, p.maker_address,
       COALESCE(p.country_of_origin, '')::text AS country_of_origin, p.care_name, p.care_phone, p.care_email,
       -- The size's barcode today (S17c), so the box label scans in Mission Control.
       COALESCE(bc.code, '')::text AS barcode
FROM commerce.order_lines l
LEFT JOIN catalog.batches b ON b.id = l.batch_id
LEFT JOIN catalog.variants v ON v.id = l.variant_id
LEFT JOIN catalog.products p ON p.id = v.product_id
LEFT JOIN catalog.barcodes bc ON bc.variant_id = l.variant_id AND bc.status = 'active'
WHERE l.order_id = sqlc.arg(order_id)::uuid
ORDER BY l.created_at, l.id;

-- name: OrderVouchers :many
-- The order's GST receipt and refund vouchers, numbered by the store (13c-4).
SELECT kind, number, amount_paise, issued_on FROM commerce.vouchers WHERE order_id = sqlc.arg(order_id)::uuid ORDER BY created_at;

-- name: OrderParcel :one
-- Where the order's parcel is, from the courier's scans the store keeps (tracking step T4).
-- Only for the order's current tracking number: a corrected number starts over.
SELECT p.step, p.expected_by, p.last_tracked_at FROM commerce.parcels p JOIN commerce.orders o ON o.id = p.order_id
WHERE p.order_id = sqlc.arg(order_id)::uuid AND lower(p.awb) = lower(o.awb);

-- name: OrderParcelEvents :many
-- The parcel's scans for the team, the courier's own words included, the newest first.
SELECT e.at, e.step, e.city, e.activity FROM commerce.parcel_events e JOIN commerce.orders o ON o.id = e.order_id
WHERE e.order_id = sqlc.arg(order_id)::uuid AND lower(e.awb) = lower(o.awb) ORDER BY e.at DESC LIMIT 50;

-- name: OrderTrackKey :one
-- The key of the order's emailed tracking link, for "See it as the shopper does".
SELECT token FROM commerce.track_links WHERE order_id = sqlc.arg(order_id)::uuid;

-- name: OrdersDeliveredByCourier :many
-- Orders still on their way whose parcel, under the order's current tracking number, the courier has delivered,
-- oldest first, with the day of that scan.
-- The day is never before the day it was dispatched in Mission Control, which the delivered step refuses.
SELECT o.id, o.version,
       greatest(coalesce((SELECT max(e.at) FROM commerce.parcel_events e WHERE e.order_id = o.id AND e.step = 'delivered'), p.updated_at),
                coalesce(o.shipped_at, '-infinity'::timestamptz))::timestamptz AS delivered_at
FROM commerce.parcels p
JOIN commerce.orders o ON o.id = p.order_id
WHERE p.step = 'delivered' AND o.status = 'shipped' AND lower(p.awb) = lower(o.awb)
ORDER BY p.updated_at
LIMIT 100;

-- name: OrdersToday :one
-- The dashboard's order tiles (S9a-4), on the IST day. Money counts real orders only: a test order is never money
-- in. The queue numbers count exactly what the Orders tabs list (test orders included, a held order out of To pack),
-- so a tile and its tab agree. Late is a To pack order whose leave-by day has passed.
WITH today AS (SELECT (now() AT TIME ZONE 'Asia/Kolkata')::date AS d),
-- Long on the road (13b-3a): the line set in Sales, Delivery, 7 if there were no settings.
road AS (SELECT COALESCE((SELECT road_days FROM ops.delivery_settings ORDER BY version DESC LIMIT 1), 7) AS road_days),
paid AS (
    SELECT o.total_paise, (o.paid_at AT TIME ZONE 'Asia/Kolkata')::date AS day
    FROM commerce.orders o
    WHERE NOT o.is_test AND o.paid_at IS NOT NULL
      -- The month's first IST midnight: truncated as a plain timestamp, then read as IST, so the database's own time
      -- zone never moves it.
      AND o.paid_at >= (date_trunc('month', (SELECT d FROM today)::timestamp) AT TIME ZONE 'Asia/Kolkata')
),
queue AS (
    SELECT o.paid_at, (SELECT max(l.dispatch_by) FROM commerce.order_lines l WHERE l.order_id = o.id) AS leave_by
    FROM commerce.orders o
    WHERE o.status = 'paid' AND NOT EXISTS (SELECT 1 FROM ops.order_holds h WHERE h.order_id = o.id)
),
refunded AS (
    SELECT r.amount_paise FROM commerce.refunds r JOIN commerce.orders o ON o.id = r.order_id
    -- Counted on the day the refund was made, so a later touch of the row never brings it back.
    WHERE r.status = 'processed' AND NOT o.is_test AND r.created_at >= now() - interval '7 days'
)
SELECT
    (SELECT count(*) FROM paid WHERE day = (SELECT d FROM today))::int AS orders_today,
    (SELECT COALESCE(sum(total_paise), 0) FROM paid WHERE day = (SELECT d FROM today))::bigint AS money_today_paise,
    (SELECT COALESCE(sum(total_paise), 0) FROM paid)::bigint AS money_month_paise,
    (SELECT count(*) FROM queue)::int AS to_pack,
    -- How many IST days the oldest To pack order has waited since it was paid; 0 when the queue is empty.
    COALESCE((SELECT (SELECT d FROM today) - min((paid_at AT TIME ZONE 'Asia/Kolkata')::date) FROM queue), 0)::int AS oldest_wait_days,
    (SELECT count(*) FROM queue WHERE leave_by < (SELECT d FROM today))::int AS late,
    (SELECT count(*) FROM commerce.orders o WHERE o.status = 'shipped'
       AND ((now() AT TIME ZONE 'Asia/Kolkata')::date - ops.road_start(o.id, o.shipped_at)) >= (SELECT road_days FROM road))::int AS on_road_long,
    (SELECT road_days FROM road)::int AS road_days,
    (SELECT count(*) FROM refunded)::int AS refunds,
    (SELECT COALESCE(sum(amount_paise), 0) FROM refunded)::bigint AS refunds_paise;

-- name: OrdersExport :many
-- The orders download for the CA (S9a-4e): every order paid in the days, oldest first, test orders only when asked.
-- The invoice is the issued one, else the one cancelled last (as InvoiceForOrder); refunded is money that reached
-- the shopper. No row limit: the range is at most a year, and a file cut short would be wrong for the CA.
-- shortcut: paid_at has no index (the store owns the table); fine for a few thousand orders a year, ask the store
-- for one if the download gets slow.
SELECT o.number, o.paid_at, o.status, o.is_test, COALESCE(o.ship_name, '')::text AS ship_name,
       COALESCE(o.ship_state_code, '')::text AS state_code,
       COALESCE((SELECT sum(l.quantity) FROM commerce.order_lines l WHERE l.order_id = o.id), 0)::int AS pieces,
       o.subtotal_paise, o.shipping_paise, o.discount_paise, o.total_paise,
       COALESCE((SELECT p.method FROM commerce.payments p WHERE p.order_id = o.id AND p.status = 'captured'
                 ORDER BY p.created_at DESC, p.id DESC LIMIT 1), '')::text AS pay_method,
       COALESCE(inv.number, '')::text AS invoice_number, COALESCE(inv.status, '')::text AS invoice_status,
       COALESCE((SELECT sum(r.amount_paise) FROM commerce.refunds r WHERE r.order_id = o.id AND r.status = 'processed'), 0)::bigint AS refunded_paise,
       o.cancelled_at
FROM commerce.orders o
LEFT JOIN LATERAL (
    SELECT i.number, i.status FROM finance.invoices i
    WHERE lower(i.reference) = lower(o.number) AND i.status IN ('issued', 'cancelled')
    ORDER BY (i.status = 'issued') DESC, i.created_at DESC LIMIT 1
) inv ON true
WHERE o.paid_at >= sqlc.arg(from_at)::timestamptz AND o.paid_at < sqlc.arg(to_at)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
ORDER BY o.paid_at, o.number;

-- Cancellation requests (S10a1-2). The store writes them; Mission Control reads them here and asks the store to
-- settle them (Cancel and refund accepts, "The shopper kept the order" withdraws).

-- name: OrderCancelRequests :many
-- Every request on one order, the newest first, with the team member who decided by name.
SELECT c.state, c.reason, c.requested_at, c.decided_at, COALESCE(c.decided_by, '')::text AS decided_by, c.note,
       COALESCE(u.full_name, '')::text AS decided_by_name
FROM commerce.cancel_requests c
LEFT JOIN admin.staff_users u ON c.decided_by = 'mc:' || u.id::text
WHERE c.order_id = sqlc.arg(order_id)::uuid
ORDER BY c.requested_at DESC;

-- name: LockOrderStep :exec
-- The store's own lock on an order's money steps (its LockOrderStep): Pack and Ship take it too, so a shopper's
-- request to cancel and a packing or dispatch never pass each other. Held until the transaction ends.
SELECT pg_advisory_xact_lock(hashtextextended('order-step:' || sqlc.arg(order_id)::uuid::text, 0));

-- name: DuePackedCancelRequests :many
-- Requests to cancel a packed order that nobody settled by the cut off. The store accepts its own (paid orders); a
-- packed one holds an invoice and numbered pieces, so Mission Control accepts it. Oldest first.
SELECT o.id::text AS id, o.number, r.reason FROM commerce.cancel_requests r JOIN commerce.orders o ON o.id = r.order_id
WHERE r.state = 'open' AND o.status = 'packed' AND r.requested_at <= sqlc.arg(before)::timestamptz
ORDER BY r.requested_at
LIMIT 20;

-- name: OrderCancelAsked :one
SELECT EXISTS (SELECT 1 FROM commerce.cancel_requests WHERE order_id = sqlc.arg(order_id)::uuid AND state = 'open')::bool AS asked;

-- name: SaveOrderBox :exec
-- The box an order went out in (13b-3b), written at packing and when corrected; the courier's charge stays.
INSERT INTO ops.order_parcels (order_id, weight_g, length_cm, width_cm, height_cm, created_by, created_by_name, box_by_name, box_at)
VALUES (sqlc.arg(order_id)::uuid, sqlc.arg(weight_g)::int, sqlc.arg(length_cm)::int, sqlc.arg(width_cm)::int, sqlc.arg(height_cm)::int,
        sqlc.narg(created_by)::uuid, sqlc.arg(by_name)::text, sqlc.arg(by_name)::text, now())
ON CONFLICT (order_id) DO UPDATE SET weight_g = EXCLUDED.weight_g, length_cm = EXCLUDED.length_cm, width_cm = EXCLUDED.width_cm,
  height_cm = EXCLUDED.height_cm, box_by_name = EXCLUDED.box_by_name, box_at = now(), updated_at = now();

-- name: OrderBox :one
SELECT weight_g::int AS weight_g, length_cm::int AS length_cm, width_cm::int AS width_cm, height_cm::int AS height_cm,
       box_by_name::text AS box_by_name, box_at::timestamptz AS box_at,
       COALESCE(photo_key, '')::text AS photo_key, COALESCE(photo_by_name, '')::text AS photo_by_name, photo_at
FROM ops.order_parcels WHERE order_id = sqlc.arg(order_id)::uuid AND weight_g IS NOT NULL;

-- name: SaveBoxPhoto :execrows
-- The packing photo (13b-3b), on a box already recorded; answers 0 when there is no box yet.
UPDATE ops.order_parcels SET photo_key = sqlc.arg(photo_key)::text, photo_by_name = sqlc.arg(by_name)::text, photo_at = now(), updated_at = now()
WHERE order_id = sqlc.arg(order_id)::uuid AND weight_g IS NOT NULL;

-- name: OpenParcelReturn :one
-- Came back to us (13b-3c): the order's open mark, if any.
SELECT id, reason, note, created_by_name, created_at FROM ops.parcel_returns
WHERE order_id = sqlc.arg(order_id)::uuid AND settled_at IS NULL;

-- name: InsertParcelReturn :one
INSERT INTO ops.parcel_returns (order_id, reason, note, created_by, created_by_name)
VALUES (sqlc.arg(order_id)::uuid, sqlc.arg(reason)::text, sqlc.arg(note)::text, sqlc.narg(created_by)::uuid, sqlc.arg(created_by_name)::text)
RETURNING id;

-- name: SettleParcelReturn :execrows
-- Settles the open mark: sent again with a new tracking number, or refunded (13b-3d).
UPDATE ops.parcel_returns SET settled_at = now(), settled_how = sqlc.arg(how)::text, settled_by_name = sqlc.arg(by_name)::text
WHERE order_id = sqlc.arg(order_id)::uuid AND settled_at IS NULL;

-- name: ReturnOrder :one
-- An order that left us and is refunded after (13b-3d): it came back, or the courier lost it. The store's rule puts
-- each Ready to ship piece back in stock.
SELECT commerce.transition_order(sqlc.arg(order_id)::uuid, 'returned', sqlc.arg(actor)::text, sqlc.arg(note)::text, NULL, NULL,
                                 sqlc.arg(expected_version)::int)::int AS version;

-- name: ReturnedLinesStock :many
-- What the store's rule leaves out when an order is returned (13b-3d), corrected in the same save: a pre-order piece
-- that came back becomes stock of its size (mode add, pre_order true), and a lost parcel's Ready to ship pieces,
-- put back by the rule, come off again (mode remove, pre_order false). Keyed on the line, so it never counts twice.
SELECT l.sku, r.stock_on_hand::int AS stock_on_hand, r.delta::int AS delta
FROM commerce.order_lines l,
     LATERAL catalog.adjust_stock(l.variant_id, sqlc.arg(mode)::text, l.quantity, 'adjustment', sqlc.arg(actor)::text,
                                  sqlc.arg(note)::text, md5('returned:' || sqlc.arg(mode)::text || ':' || l.id::text)::uuid) AS r(stock_on_hand, delta)
WHERE l.order_id = sqlc.arg(order_id)::uuid AND (l.reservation_id IS NULL) = sqlc.arg(pre_order)::bool
ORDER BY l.variant_id;

-- name: ReturnedHere :one
-- A returned order whose refund is asked for again (13b-3d): whether Refund after it left us returned it (its audit row,
-- so a return made any other way is never refunded without its credit note and stock), and whether it came back to
-- us (its mark settled as refunded) or was lost.
SELECT EXISTS (SELECT 1 FROM admin.audit_log WHERE entity = 'order' AND entity_id = sqlc.arg(order_id)::text AND action = 'order.returned')::bool AS ours,
       EXISTS (SELECT 1 FROM ops.parcel_returns WHERE order_id = sqlc.arg(order_id)::uuid AND settled_how = 'refunded')::bool AS back;

-- name: ShiprocketLines :many
-- Batch day (13b-4b): the chosen orders as Shiprocket's bulk order file needs them, one row per line, in the order
-- chosen: the address, the box from packing (NULL when none was recorded) and each line's HSN code.
SELECT o.id::text AS id, o.number, o.status, o.paid_at, o.is_test, o.discount_paise,
       COALESCE(o.ship_name, '')::text AS ship_name, COALESCE(o.ship_phone, '')::text AS ship_phone,
       COALESCE(o.ship_line1, '')::text AS ship_line1, COALESCE(o.ship_line2, '')::text AS ship_line2,
       COALESCE(o.ship_landmark, '')::text AS ship_landmark, COALESCE(o.ship_city, '')::text AS ship_city,
       COALESCE(o.ship_state_code, '')::text AS ship_state_code, COALESCE(o.ship_pincode, '')::text AS ship_pincode,
       l.sku, l.product_name, l.size, l.colour, l.quantity, l.unit_price_paise, COALESCE(p.hsn_code, '')::text AS hsn,
       b.weight_g, b.length_cm, b.width_cm, b.height_cm
FROM commerce.orders o
JOIN commerce.order_lines l ON l.order_id = o.id
LEFT JOIN catalog.variants v ON v.id = l.variant_id
LEFT JOIN catalog.products p ON p.id = v.product_id
LEFT JOIN ops.order_parcels b ON b.order_id = o.id
WHERE o.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY array_position(sqlc.arg(ids)::uuid[], o.id), l.created_at, l.id;

-- name: OrdersByNumbers :many
-- Batch day (13b-4c): the orders a Shiprocket file or pasted list names, by number, with what dispatching needs.
SELECT o.id::text AS id, o.number::text AS number, o.status, o.version, o.is_test FROM commerce.orders o
WHERE o.number = ANY(sqlc.arg(numbers)::text[]);

-- name: OrdersByTracking :many
-- Batch day (13b-4c): orders already carrying one of these tracking numbers, so a number is never used twice.
SELECT o.number::text AS number, lower(o.awb)::text AS awb FROM commerce.orders o
WHERE lower(o.awb) = ANY(sqlc.arg(awbs)::text[]);

-- name: HandoverLines :many
-- Batch day (13b-4d): the chosen dispatched orders for the courier's handover list, in the order chosen.
SELECT o.id::text AS id, o.number::text AS number, o.status, o.is_test, split_part(COALESCE(o.ship_name, ''), ' ', 1)::text AS first_name,
       COALESCE(o.ship_city, '')::text AS ship_city, COALESCE(o.ship_pincode, '')::text AS ship_pincode,
       COALESCE(o.awb, '')::text AS awb, COALESCE(o.courier, '')::text AS courier, COALESCE(b.weight_g, 0)::int AS weight_g
FROM commerce.orders o LEFT JOIN ops.order_parcels b ON b.order_id = o.id
WHERE o.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY array_position(sqlc.arg(ids)::uuid[], o.id);
