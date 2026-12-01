-- +goose Up
-- The seller as the store prints it on a receipt or refund voucher (13c-4, CGST Rules 50 and 51): the newest Seller
-- details version, names, GSTIN, address and signatory only. The same details are on every invoice a shopper gets,
-- so nothing here is private; the logo, signature, phone and email stay in Mission Control.
CREATE VIEW content_public.seller_v1 AS
SELECT s.version, s.legal_name, s.trade_name, s.gstin, s.state_code, s.address_line1, s.address_line2, s.city,
       s.pincode, s.signatory_name, s.signatory_title
  FROM finance.seller_profiles s
 ORDER BY s.version DESC
 LIMIT 1;
GRANT SELECT ON content_public.seller_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW content_public.seller_v1;
