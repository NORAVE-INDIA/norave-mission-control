-- Bills on expenses (Phase 9, step 9c). A bill waits with no expense until the expense is saved; taken off, it keeps
-- its row and file.

-- name: NewBillID :one
SELECT gen_random_uuid()::text AS id;

-- name: InsertBill :one
-- No row when this upload already became a bill (a second confirm at the same time).
INSERT INTO finance.expense_bills (id, upload_token, file_key, content_type, size_bytes, sha256, file_name, uploaded_by, uploaded_by_name)
VALUES (sqlc.arg(id)::uuid, sqlc.arg(upload_token), sqlc.arg(file_key), sqlc.arg(content_type), sqlc.arg(size_bytes), sqlc.arg(sha256),
  sqlc.arg(file_name), sqlc.narg(uploaded_by)::uuid, sqlc.arg(by_name))
ON CONFLICT (upload_token) DO NOTHING
RETURNING id::text AS id;

-- name: SameFileExpense :one
-- A recorded expense that already has this very file on it.
SELECT e.id::text AS id, e.vendor_name FROM finance.expense_bills b JOIN finance.expenses e ON e.id = b.expense_id
WHERE b.sha256 = sqlc.arg(sha256)::text AND b.detached_at IS NULL AND e.status = 'recorded'
LIMIT 1;

-- name: AttachBill :one
-- Only a waiting bill, and only by the person who uploaded it.
UPDATE finance.expense_bills SET expense_id = sqlc.arg(expense_id)::uuid, attached_at = now()
WHERE id = sqlc.arg(id)::uuid AND expense_id IS NULL AND uploaded_by = sqlc.arg(uploaded_by)::uuid
  -- Well inside the day the cleanup job waits, so it never removes a file being attached.
  AND created_at > now() - interval '23 hours'
RETURNING file_name;

-- name: DetachBill :one
UPDATE finance.expense_bills SET detached_at = now(), detached_by_name = sqlc.arg(by_name)::text
WHERE id = sqlc.arg(id)::uuid AND expense_id = sqlc.arg(expense_id)::uuid AND detached_at IS NULL
RETURNING file_name;

-- name: ExpenseBills :many
SELECT id::text AS id, file_name, content_type, uploaded_by_name, attached_at FROM finance.expense_bills
WHERE expense_id = sqlc.arg(expense_id)::uuid AND detached_at IS NULL
-- In the order they were added (several attached in one save share attached_at).
ORDER BY attached_at, created_at, id;

-- name: ExpenseBillFile :one
-- An expense's bill, taken off or not (a bill is a tax record and stays readable).
SELECT file_key, content_type, file_name FROM finance.expense_bills
WHERE id = sqlc.arg(id)::uuid AND expense_id = sqlc.arg(expense_id)::uuid;

-- name: WaitingBills :many
-- Bills uploaded but never attached, oldest first, for the cleanup job.
SELECT id::text AS id, file_key FROM finance.expense_bills
WHERE expense_id IS NULL AND created_at < sqlc.arg(before)::timestamptz
ORDER BY created_at
LIMIT 200;

-- name: DropWaitingBill :exec
DELETE FROM finance.expense_bills WHERE id = sqlc.arg(id)::uuid AND expense_id IS NULL;

-- name: WaitingBillFile :one
-- Scan a bill (9e2): the person's own bill, still waiting for its expense, within the same window as AttachBill.
SELECT file_key, content_type FROM finance.expense_bills
WHERE id = sqlc.arg(id)::uuid AND uploaded_by = sqlc.arg(staff_id)::uuid AND expense_id IS NULL
  AND created_at > now() - interval '23 hours';
