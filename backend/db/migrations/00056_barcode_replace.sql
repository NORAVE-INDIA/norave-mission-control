-- Replacing a barcode (Phase 1, 3 Dec 2026). The old code is retired and points at the code that replaced it, in the
-- same confirmed change that adds the new one. A size may hold one active code, so the old one retires before the new
-- one is added; its "replaced by" therefore names a row that exists only a moment later, at the end of the same
-- transaction. The link is checked then (deferred), never left half made: a transaction that does not add the new
-- code fails at commit. The guard trigger from 00054 still refuses any later change to a retired code, and its delete
-- guard still refuses every delete, so NO ACTION (checked at commit) protects a code as RESTRICT did.

-- +goose Up
ALTER TABLE catalog.barcodes
  DROP CONSTRAINT barcodes_replaced_by_fkey,
  ADD CONSTRAINT barcodes_replaced_by_fkey FOREIGN KEY (replaced_by) REFERENCES catalog.barcodes (id)
    ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED;

-- +goose Down
ALTER TABLE catalog.barcodes
  DROP CONSTRAINT barcodes_replaced_by_fkey,
  ADD CONSTRAINT barcodes_replaced_by_fkey FOREIGN KEY (replaced_by) REFERENCES catalog.barcodes (id)
    ON DELETE RESTRICT;
