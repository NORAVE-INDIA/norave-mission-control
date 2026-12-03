-- Credit notes (13b-3d): a whole invoice credited when its order is refunded after it left us.

-- name: InsertCreditNote :one
INSERT INTO finance.credit_notes (invoice_id, number, prefix, fy, seq, note_date, reason, taxable_paise, cgst_paise, sgst_paise,
  igst_paise, total_paise, amount_words, issued_by, issued_by_name)
VALUES (sqlc.arg(invoice_id)::uuid, sqlc.arg(number)::text, sqlc.arg(prefix)::text, sqlc.arg(fy)::text, sqlc.arg(seq)::int,
  sqlc.arg(note_date)::date, sqlc.arg(reason)::text, sqlc.arg(taxable_paise)::bigint, sqlc.arg(cgst_paise)::bigint,
  sqlc.arg(sgst_paise)::bigint, sqlc.arg(igst_paise)::bigint, sqlc.arg(total_paise)::bigint, sqlc.arg(amount_words)::text,
  sqlc.narg(issued_by)::uuid, sqlc.arg(issued_by_name)::text)
RETURNING id::text;

-- name: CreditNoteForInvoice :one
SELECT id::text AS id, number, note_date, reason FROM finance.credit_notes WHERE invoice_id = sqlc.arg(invoice_id)::uuid;

-- name: CreditNoteGet :one
SELECT id::text AS id, invoice_id::text AS invoice_id, number, note_date, reason, issued_at FROM finance.credit_notes WHERE id = sqlc.arg(id)::uuid;
