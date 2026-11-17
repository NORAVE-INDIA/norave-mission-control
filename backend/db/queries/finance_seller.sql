-- Seller details for invoices (S6c).

-- name: LockSellerProfiles :exec
-- Serialises saves, so two people saving at once get versions in order.
SELECT pg_advisory_xact_lock(hashtext('finance.seller_profiles'));

-- name: CurrentSellerProfile :one
-- The newest version, with its signature's size and the logo's picture keys.
SELECT p.*, s.width AS signature_width, s.height AS signature_height, s.method AS signature_method,
       a.variants AS logo_variants, a.alt_text AS logo_alt
  FROM finance.seller_profiles p
  LEFT JOIN finance.seller_signatures s ON s.id = p.signature_id
  LEFT JOIN catalog.media_assets a ON a.id = p.logo_asset_id
 ORDER BY p.version DESC
 LIMIT 1;

-- name: InsertSellerProfile :one
INSERT INTO finance.seller_profiles (
  version, legal_name, trade_name, gstin, address_line1, address_line2, city, pincode, email, phone, logo_asset_id,
  signature_id, signatory_name, signatory_title, series_prefix, terms, footer, created_by, created_by_name)
VALUES (
  (SELECT coalesce(max(version), 0) + 1 FROM finance.seller_profiles),
  sqlc.arg(legal_name), sqlc.arg(trade_name), sqlc.arg(gstin), sqlc.arg(address_line1), sqlc.arg(address_line2),
  sqlc.arg(city), sqlc.arg(pincode), sqlc.arg(email), sqlc.arg(phone), sqlc.narg(logo_asset_id), sqlc.narg(signature_id),
  sqlc.arg(signatory_name), sqlc.arg(signatory_title), sqlc.arg(series_prefix), sqlc.arg(terms), sqlc.arg(footer),
  sqlc.narg(created_by), sqlc.arg(created_by_name))
RETURNING id, version, created_at;

-- name: ListSellerVersions :many
-- The latest versions, newest first, for the history under the form.
SELECT id, version, trade_name, gstin, series_prefix, signature_id, created_by_name, created_at
  FROM finance.seller_profiles
 ORDER BY version DESC
 LIMIT 20;

-- name: InsertSellerSignature :one
INSERT INTO finance.seller_signatures (png, sha256, width, height, method, created_by, created_by_name)
VALUES (sqlc.arg(png), sqlc.arg(sha256), sqlc.arg(width), sqlc.arg(height), sqlc.arg(method), sqlc.narg(created_by), sqlc.arg(created_by_name))
RETURNING id, width, height, method, created_at;

-- name: GetSellerSignature :one
SELECT png, sha256 FROM finance.seller_signatures WHERE id = $1;

-- name: SellerSignatureExists :one
SELECT EXISTS (SELECT 1 FROM finance.seller_signatures WHERE id = $1);

-- name: InvoiceCounter :one
-- The next number of a series in a financial year. No row means the series has not started (it starts at 1).
SELECT next_number FROM finance.invoice_counters WHERE prefix = $1 AND fy = $2;
