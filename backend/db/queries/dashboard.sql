-- The dashboard's overview (Phase 13, step 13d): orders paid in a range of IST days, and the queue to pack now.

-- name: DashboardOrders :one
-- Orders paid in the range and their pieces (test orders only where they count), what shoppers paid for them (a test
-- order is never money, as on the order tiles), and what waits to be packed now (as the To pack tab counts it: test
-- orders in, a held order out).
SELECT
  (SELECT count(*) FROM commerce.orders o
   WHERE o.paid_at >= sqlc.arg(from_at)::timestamptz AND o.paid_at < sqlc.arg(to_at)::timestamptz
     AND (sqlc.arg(with_test)::bool OR NOT o.is_test))::int AS paid,
  (SELECT COALESCE(sum(l.quantity), 0) FROM commerce.orders o JOIN commerce.order_lines l ON l.order_id = o.id
   WHERE o.paid_at >= sqlc.arg(from_at)::timestamptz AND o.paid_at < sqlc.arg(to_at)::timestamptz
     AND (sqlc.arg(with_test)::bool OR NOT o.is_test))::int AS pieces,
  (SELECT COALESCE(sum(o.total_paise), 0) FROM commerce.orders o
   WHERE o.paid_at >= sqlc.arg(from_at)::timestamptz AND o.paid_at < sqlc.arg(to_at)::timestamptz AND NOT o.is_test)::bigint AS paid_paise,
  (SELECT count(*) FROM commerce.orders o
   WHERE o.status = 'paid' AND NOT EXISTS (SELECT 1 FROM ops.order_holds h WHERE h.order_id = o.id))::int AS to_pack;

-- name: DashboardStates :many
-- Where the range's paid orders went, by the state they ship to, the most first.
SELECT COALESCE(o.ship_state_code, '')::text AS state_code, count(*)::int AS orders
FROM commerce.orders o
WHERE o.paid_at >= sqlc.arg(from_at)::timestamptz AND o.paid_at < sqlc.arg(to_at)::timestamptz
  AND (sqlc.arg(with_test)::bool OR NOT o.is_test)
GROUP BY 1
ORDER BY 2 DESC, 1
LIMIT 8;
