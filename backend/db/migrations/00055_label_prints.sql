-- Barcode labels (S17c, 3 Dec 2026). Every print of size stickers is written down: which size, how many, on which
-- sheet, who printed it and when, so the Sizes table shows how many labels a size has had. A row is never changed or
-- removed by the app. The store has no rights here.

-- +goose Up
CREATE TABLE catalog.label_prints (
  id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  variant_id       uuid NOT NULL REFERENCES catalog.variants (id) ON DELETE RESTRICT,
  copies           int NOT NULL CHECK (copies BETWEEN 1 AND 1000),
  sheet            text NOT NULL CHECK (sheet IN ('a4', 'roll')),
  printed_by       uuid,
  printed_by_label text NOT NULL CHECK (length(printed_by_label) BETWEEN 1 AND 120),
  printed_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX label_prints_variant_idx ON catalog.label_prints (variant_id);
REVOKE UPDATE, DELETE, TRUNCATE ON catalog.label_prints FROM mc_api;

-- +goose Down
DROP TABLE catalog.label_prints;
