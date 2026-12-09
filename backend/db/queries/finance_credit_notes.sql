-- Credit notes: a whole invoice credited when its order is refunded after it left us (13b-3d), or some of its lines
-- when a return settles some pieces (5b5).

-- name: InsertCreditNote :one
INSERT INTO finance.credit_notes (invoice_id, number, prefix, fy, seq, note_date, reason, taxable_paise, cgst_paise, sgst_paise,
  igst_paise, total_paise, amount_words, issued_by, issued_by_name, return_number)
VALUES (sqlc.arg(invoice_id)::uuid, sqlc.arg(number)::text, sqlc.arg(prefix)::text, sqlc.arg(fy)::text, sqlc.arg(seq)::int,
  sqlc.arg(note_date)::date, sqlc.arg(reason)::text, sqlc.arg(taxable_paise)::bigint, sqlc.arg(cgst_paise)::bigint,
  sqlc.arg(sgst_paise)::bigint, sqlc.arg(igst_paise)::bigint, sqlc.arg(total_paise)::bigint, sqlc.arg(amount_words)::text,
  sqlc.narg(issued_by)::uuid, sqlc.arg(issued_by_name)::text, sqlc.narg(return_number)::text)
RETURNING id::text;

-- name: CreditNoteForInvoice :one
-- An invoice's first credit note: any note means the invoice can no longer be cancelled.
SELECT id::text AS id, number, note_date, reason, (return_number IS NULL)::bool AS whole
FROM finance.credit_notes WHERE invoice_id = sqlc.arg(invoice_id)::uuid
ORDER BY prefix, fy, seq LIMIT 1;

-- name: CreditNotesForInvoice :many
-- Every credit note of an invoice, in series order, for the order's page.
SELECT id::text AS id, number, note_date, reason, COALESCE(return_number, '')::text AS return_number, total_paise
FROM finance.credit_notes WHERE invoice_id = sqlc.arg(invoice_id)::uuid
ORDER BY prefix, fy, seq;

-- name: CreditNoteForReturn :one
-- A return's credit note (5b5): asked again, the same note is answered.
SELECT number FROM finance.credit_notes WHERE return_number = sqlc.arg(return_number)::text;

-- name: CreditNoteGet :one
SELECT id::text AS id, invoice_id::text AS invoice_id, number, note_date, reason, issued_at, (return_number IS NULL)::bool AS whole,
       taxable_paise, cgst_paise, sgst_paise, igst_paise, total_paise, amount_words
FROM finance.credit_notes WHERE id = sqlc.arg(id)::uuid;

-- name: InsertCreditNoteLine :exec
INSERT INTO finance.credit_note_lines (credit_note_id, invoice_line_id, quantity, taxable_paise, cgst_paise, sgst_paise, igst_paise, total_paise)
VALUES (sqlc.arg(credit_note_id)::uuid, sqlc.arg(invoice_line_id)::uuid, sqlc.arg(quantity)::int, sqlc.arg(taxable_paise)::bigint,
  sqlc.arg(cgst_paise)::bigint, sqlc.arg(sgst_paise)::bigint, sqlc.arg(igst_paise)::bigint, sqlc.arg(total_paise)::bigint);

-- name: CreditedOfInvoiceLine :one
-- What earlier notes credited of one invoice line: the next note's last pieces take what is left.
SELECT COALESCE(sum(quantity), 0)::int AS quantity, COALESCE(sum(taxable_paise), 0)::bigint AS taxable_paise,
       COALESCE(sum(cgst_paise), 0)::bigint AS cgst_paise, COALESCE(sum(sgst_paise), 0)::bigint AS sgst_paise,
       COALESCE(sum(igst_paise), 0)::bigint AS igst_paise, COALESCE(sum(total_paise), 0)::bigint AS total_paise
FROM finance.credit_note_lines WHERE invoice_line_id = sqlc.arg(invoice_line_id)::uuid;

-- name: CreditNoteLines :many
-- A note's own lines (5b5) with what its invoice line says of the piece, for printing.
SELECT l.*, cl.quantity AS credit_quantity, cl.taxable_paise AS credit_taxable, cl.cgst_paise AS credit_cgst,
       cl.sgst_paise AS credit_sgst, cl.igst_paise AS credit_igst, cl.total_paise AS credit_total
FROM finance.credit_note_lines cl JOIN finance.invoice_lines l ON l.id = cl.invoice_line_id
WHERE cl.credit_note_id = sqlc.arg(credit_note_id)::uuid
ORDER BY l.position;
