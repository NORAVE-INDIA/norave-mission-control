-- Razorpay payouts (Phase 10). Razorpay's record, upserted on every read.

-- name: UpsertRazorpayRow :exec
INSERT INTO finance.razorpay_rows (mode, type, entity_id, debit_paise, credit_paise, amount_paise, fee_paise, tax_paise, settled,
  settlement_id, settlement_utr, order_id, payment_id, method, created_at, settled_at, fetched_at)
VALUES (sqlc.arg(mode), sqlc.arg(type), sqlc.arg(entity_id), sqlc.arg(debit_paise), sqlc.arg(credit_paise), sqlc.arg(amount_paise),
  sqlc.arg(fee_paise), sqlc.arg(tax_paise), sqlc.arg(settled), sqlc.narg(settlement_id), sqlc.arg(settlement_utr), sqlc.arg(order_id),
  sqlc.arg(payment_id), sqlc.arg(method), sqlc.arg(created_at), sqlc.narg(settled_at), now())
ON CONFLICT (mode, type, entity_id) DO UPDATE SET
  debit_paise = EXCLUDED.debit_paise, credit_paise = EXCLUDED.credit_paise, amount_paise = EXCLUDED.amount_paise,
  fee_paise = EXCLUDED.fee_paise, tax_paise = EXCLUDED.tax_paise, settled = EXCLUDED.settled, settlement_id = EXCLUDED.settlement_id,
  settlement_utr = EXCLUDED.settlement_utr, order_id = EXCLUDED.order_id, payment_id = EXCLUDED.payment_id, method = EXCLUDED.method,
  created_at = EXCLUDED.created_at, settled_at = EXCLUDED.settled_at, fetched_at = now();

-- name: UpsertRazorpayPayout :exec
INSERT INTO finance.razorpay_payouts (id, mode, amount_paise, status, utr, created_at, fetched_at)
VALUES (sqlc.arg(id), sqlc.arg(mode), sqlc.arg(amount_paise), sqlc.arg(status), sqlc.arg(utr), sqlc.arg(created_at), now())
ON CONFLICT (mode, id) DO UPDATE SET
  amount_paise = EXCLUDED.amount_paise, status = EXCLUDED.status, utr = EXCLUDED.utr, created_at = EXCLUDED.created_at, fetched_at = now();

-- name: RazorpaySync :one
SELECT first_live_ok_at, last_ok_at, last_try_at, last_problem FROM finance.razorpay_sync WHERE id = 1;

-- name: RazorpaySyncWorked :exec
-- A sync that worked: its time, the first one with live keys kept, and no problem.
UPDATE finance.razorpay_sync SET last_ok_at = sqlc.arg(at), last_try_at = sqlc.arg(at), last_problem = '',
  first_live_ok_at = CASE WHEN sqlc.arg(live)::bool THEN COALESCE(first_live_ok_at, sqlc.arg(at)) ELSE first_live_ok_at END,
  updated_at = now()
WHERE id = 1;

-- name: RazorpaySyncFailed :exec
UPDATE finance.razorpay_sync SET last_try_at = sqlc.arg(at), last_problem = sqlc.arg(problem)::text, updated_at = now() WHERE id = 1;

-- name: PayoutMonth :one
-- A month's money from Razorpay (IST month bounds given): paid into the bank, Razorpay's fees and the GST on them,
-- and the refunds taken back from payouts.
SELECT
  COALESCE((SELECT sum(amount_paise) FROM finance.razorpay_payouts
            WHERE mode = 'live' AND status = 'processed' AND created_at >= sqlc.arg(from_at)::timestamptz AND created_at < sqlc.arg(to_at)::timestamptz), 0)::bigint AS paid_in_paise,
  COALESCE((SELECT sum(fee_paise) FROM finance.razorpay_rows
            WHERE mode = 'live' AND settled AND settled_at >= sqlc.arg(from_at)::timestamptz AND settled_at < sqlc.arg(to_at)::timestamptz), 0)::bigint AS fee_paise,
  COALESCE((SELECT sum(tax_paise) FROM finance.razorpay_rows
            WHERE mode = 'live' AND settled AND settled_at >= sqlc.arg(from_at)::timestamptz AND settled_at < sqlc.arg(to_at)::timestamptz), 0)::bigint AS tax_paise,
  COALESCE((SELECT sum(amount_paise) FROM finance.razorpay_rows
            WHERE mode = 'live' AND settled AND type = 'refund' AND settled_at >= sqlc.arg(from_at)::timestamptz AND settled_at < sqlc.arg(to_at)::timestamptz), 0)::bigint AS refunds_paise;

-- name: RecentPayouts :many
SELECT p.id, p.amount_paise, p.status, p.utr, p.created_at,
  (SELECT count(*) FROM finance.razorpay_rows r WHERE r.mode = 'live' AND r.settlement_id = p.id AND r.type = 'payment')::int AS payments,
  (SELECT count(*) FROM finance.razorpay_rows r WHERE r.mode = 'live' AND r.settlement_id = p.id AND r.type = 'refund')::int AS refunds,
  COALESCE((SELECT sum(r.fee_paise) FROM finance.razorpay_rows r WHERE r.mode = 'live' AND r.settlement_id = p.id), 0)::bigint AS fee_paise
FROM finance.razorpay_payouts p
WHERE p.mode = 'live' AND p.created_at >= sqlc.arg(from_at)::timestamptz AND p.created_at < sqlc.arg(to_at)::timestamptz
ORDER BY p.created_at DESC
LIMIT 100;

-- name: RazorpayPayout :one
SELECT id, amount_paise, status, utr, created_at FROM finance.razorpay_payouts WHERE mode = 'live' AND id = sqlc.arg(id);

-- name: MatchedRows :many
-- Razorpay's rows with the store's payment or refund they are: by id, or for a refund whose id the store never got
-- back (a timed out call), the refund of the same store payment for the same amount. With a payout, its rows; without,
-- the live payment and refund rows that match nothing or differ in amount.
SELECT * FROM (
  SELECT r.type, r.entity_id, r.amount_paise, r.debit_paise, r.credit_paise, r.fee_paise, r.tax_paise, r.settled, r.created_at, r.settled_at,
         r.method, r.reviewed_at,
         COALESCE(p.amount_paise, rf.amount_paise, rf2.amount_paise) AS store_amount_paise,
         COALESCE(o.id::text, '')::text AS order_id, COALESCE(o.number::text, '')::text AS order_number
  FROM finance.razorpay_rows r
  LEFT JOIN commerce.payments p ON r.type = 'payment' AND p.provider_payment_id = r.entity_id AND p.engine = 'razorpay' AND p.mode = 'live'
  LEFT JOIN commerce.refunds rf ON r.type = 'refund' AND rf.provider_refund_id = r.entity_id
  LEFT JOIN LATERAL (
    SELECT f.amount_paise, f.order_id FROM commerce.refunds f JOIN commerce.payments fp ON fp.id = f.payment_id
    WHERE r.type = 'refund' AND rf.id IS NULL AND r.payment_id <> '' AND fp.provider_payment_id = r.payment_id
      AND f.amount_paise = r.amount_paise AND f.provider_refund_id IS NULL AND f.status <> 'failed'
    ORDER BY (f.status = 'processed') DESC, f.created_at
    LIMIT 1) rf2 ON true
  LEFT JOIN commerce.orders o ON o.id = COALESCE(p.order_id, rf.order_id, rf2.order_id)
  WHERE r.mode = 'live' AND (sqlc.arg(settlement_id)::text = '' OR r.settlement_id = sqlc.arg(settlement_id)::text)
) m
WHERE sqlc.arg(settlement_id)::text <> ''
   OR (m.type IN ('payment', 'refund') AND m.reviewed_at IS NULL AND (m.store_amount_paise IS NULL OR m.store_amount_paise <> m.amount_paise))
-- Payments first, then refunds, then Razorpay's own adjustments and transfers, each oldest first.
ORDER BY CASE m.type WHEN 'payment' THEN 0 WHEN 'refund' THEN 1 ELSE 2 END, m.created_at
LIMIT 500;

-- name: PaymentsNotPaidOut :many
-- Live store payments captured in the window with no settled Razorpay row, and not refunded (a refund before payout
-- takes the money back first).
SELECT p.id::text AS id, p.provider_payment_id, p.amount_paise, p.captured_at, o.id::text AS order_id, o.number::text AS order_number
FROM commerce.payments p
JOIN commerce.orders o ON o.id = p.order_id
WHERE p.engine = 'razorpay' AND p.mode = 'live' AND p.status = 'captured' AND p.provider_payment_id IS NOT NULL
  AND p.captured_at >= sqlc.arg(after_at)::timestamptz AND p.captured_at < sqlc.arg(before_at)::timestamptz
  AND NOT EXISTS (SELECT 1 FROM finance.razorpay_rows r
                  WHERE r.mode = 'live' AND r.type = 'payment' AND r.entity_id = p.provider_payment_id AND r.settled)
  AND NOT EXISTS (SELECT 1 FROM commerce.refunds f WHERE f.payment_id = p.id AND f.status IN ('pending', 'processed'))
ORDER BY p.captured_at
LIMIT 100;

-- name: FailedPayouts :many
SELECT id, amount_paise, created_at FROM finance.razorpay_payouts WHERE mode = 'live' AND status = 'failed' ORDER BY created_at DESC LIMIT 50;

-- name: AdjustmentsToReview :many
SELECT entity_id, amount_paise, debit_paise, credit_paise, created_at FROM finance.razorpay_rows
WHERE mode = 'live' AND type = 'adjustment' AND reviewed_at IS NULL
ORDER BY created_at DESC
LIMIT 100;

-- name: MarkRowReviewed :one
-- An adjustment, or a payment or refund that needs a look (not the store's, or another amount), looked at and marked
-- reviewed for everyone.
UPDATE finance.razorpay_rows SET reviewed_by_name = sqlc.arg(by_name)::text, reviewed_at = now()
WHERE mode = 'live' AND type = sqlc.arg(type)::text AND entity_id = sqlc.arg(entity_id) AND reviewed_at IS NULL
  AND type IN ('adjustment', 'payment', 'refund')
RETURNING amount_paise;

-- name: RazorpaySyncClear :exec
-- No live keys any more: a problem from before is not one now.
UPDATE finance.razorpay_sync SET last_problem = '', updated_at = now() WHERE id = 1 AND last_problem <> '';
