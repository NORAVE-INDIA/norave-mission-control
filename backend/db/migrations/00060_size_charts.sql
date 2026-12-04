-- Size charts and fit notes (Phase 4, step 4a, 4 Dec 2026). A chart (hats by head size, boots by UK size and foot
-- length, belts by waist) is built once and linked to many products; its change goes live when saved, audited, and
-- refreshes the products using it. Each product also gets a short fit note ("Runs half a size small"). The chart link
-- and the fit note are product fields: edited in the working copy and published with the product. The store reads
-- them from their own view, so products_v1 and the store's running queries are untouched.
-- Plan: norave-workspace/08-strategy/tech/PHASE-4-SIZE-HELP-PLAN.md.

-- +goose Up
CREATE TABLE catalog.size_charts (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name             text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
  -- One size per kind is what a shopper keeps in Your sizes (4b).
  kind             text NOT NULL CHECK (kind IN ('hats', 'boots', 'belts', 'other')),
  columns          jsonb NOT NULL CONSTRAINT size_charts_columns_list
                     CHECK (jsonb_typeof(columns) = 'array' AND jsonb_array_length(columns) BETWEEN 1 AND 12),
  rows             jsonb NOT NULL DEFAULT '[]' CONSTRAINT size_charts_rows_list
                     CHECK (jsonb_typeof(rows) = 'array' AND jsonb_array_length(rows) <= 30),
  note             text NOT NULL DEFAULT '' CHECK (char_length(note) <= 400),
  version          integer NOT NULL DEFAULT 1,
  created_by_name  text NOT NULL,
  updated_by_name  text NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX size_charts_name_key ON catalog.size_charts (lower(name));

CREATE TRIGGER size_charts_touch_updated_at BEFORE UPDATE ON catalog.size_charts
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

ALTER TABLE catalog.products
  ADD COLUMN size_chart_id uuid REFERENCES catalog.size_charts (id) ON DELETE RESTRICT,
  ADD COLUMN fit_note      text NOT NULL DEFAULT '' CHECK (char_length(fit_note) <= 200);
CREATE INDEX products_size_chart_idx ON catalog.products (size_chart_id) WHERE size_chart_id IS NOT NULL;

-- A live product's fit note and its chart, only when it has one or the other.
CREATE VIEW catalog_public.product_fit_v1 AS
SELECT p.id, p.fit_note, c.kind AS chart_kind, c.columns AS chart_columns, c.rows AS chart_rows,
       COALESCE(c.note, '') AS chart_note
  FROM catalog.products p
  LEFT JOIN catalog.size_charts c ON c.id = p.size_chart_id
 WHERE p.status = 'active' AND p.deleted_at IS NULL AND (p.fit_note <> '' OR c.id IS NOT NULL);

GRANT SELECT ON catalog_public.product_fit_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.product_fit_v1;
ALTER TABLE catalog.products DROP COLUMN fit_note, DROP COLUMN size_chart_id;
DROP TABLE catalog.size_charts;
