-- +goose Up
-- Courier working days (19f3): how many working days the courier takes once a piece leaves us, lowest and highest,
-- kept with each version of the delivery settings. The store's "Arrives between" adds them to the dispatch window.
-- The versions before this one take the owner's figures given to Google Merchant Center (3 to 7, 3 Dec 2026).
ALTER TABLE ops.delivery_settings
  ADD COLUMN courier_min_days integer NOT NULL DEFAULT 3 CHECK (courier_min_days BETWEEN 1 AND 30),
  ADD COLUMN courier_max_days integer NOT NULL DEFAULT 7 CHECK (courier_max_days BETWEEN 1 AND 30),
  ADD CONSTRAINT delivery_settings_courier_order CHECK (courier_max_days >= courier_min_days);

-- The store sees the courier days beside the dispatch window; new columns go last so the view keeps its shape.
CREATE OR REPLACE VIEW content_public.delivery_v1 AS
SELECT d.version, d.ready_min_days, d.ready_max_days, d.courier_min_days, d.courier_max_days
  FROM ops.delivery_settings d
 ORDER BY d.version DESC
 LIMIT 1;

-- +goose Down
DROP VIEW content_public.delivery_v1;
CREATE VIEW content_public.delivery_v1 AS
SELECT d.version, d.ready_min_days, d.ready_max_days
  FROM ops.delivery_settings d
 ORDER BY d.version DESC
 LIMIT 1;
GRANT SELECT ON content_public.delivery_v1 TO store_api, mc_api, backup_reader;
ALTER TABLE ops.delivery_settings DROP CONSTRAINT delivery_settings_courier_order,
  DROP COLUMN courier_max_days, DROP COLUMN courier_min_days;
