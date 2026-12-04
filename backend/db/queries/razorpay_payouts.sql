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
