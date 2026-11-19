-- +goose Up
-- Delivery settings (S9c): how many working days a Ready to ship piece takes to leave us, and the couriers a parcel
-- can go with. Every save is a new version and old versions are never changed, so the history shows who changed
-- what. A paid order keeps its own leave-by date on its lines, so a change applies to new orders only.
CREATE TABLE ops.delivery_settings (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  version         integer NOT NULL UNIQUE CHECK (version >= 1),
  ready_min_days  integer NOT NULL CHECK (ready_min_days BETWEEN 1 AND 30),
  ready_max_days  integer NOT NULL CHECK (ready_max_days BETWEEN 1 AND 30 AND ready_max_days >= ready_min_days),
  -- [{"name": "Delhivery", "track_url": "https://...{number}"}], checked in Go; at most 20.
  couriers        jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(couriers) = 'array' AND jsonb_array_length(couriers) <= 20),
  created_by      uuid,
  created_by_name text NOT NULL CHECK (length(created_by_name) BETWEEN 1 AND 120),
  created_at      timestamptz NOT NULL DEFAULT now()
);
REVOKE UPDATE, DELETE ON ops.delivery_settings FROM mc_api;

-- +goose StatementBegin
CREATE FUNCTION ops.delivery_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'delivery settings versions cannot be changed or removed' USING ERRCODE = 'check_violation';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER delivery_settings_append_only BEFORE UPDATE OR DELETE ON ops.delivery_settings
  FOR EACH ROW EXECUTE FUNCTION ops.delivery_append_only();

-- The starting version: 2 to 4 working days, Shiprocket for booking and the couriers it compares (owner answer,
-- 19 Nov 2026). Tracking addresses are left for the owner to fill, except Shiprocket's own tracking page.
INSERT INTO ops.delivery_settings (version, ready_min_days, ready_max_days, couriers, created_by_name)
VALUES (1, 2, 4, '[
  {"name": "Shiprocket", "track_url": "https://shiprocket.co/tracking/{number}"},
  {"name": "Delhivery", "track_url": ""},
  {"name": "Xpressbees", "track_url": ""},
  {"name": "Ekart", "track_url": ""},
  {"name": "DTDC", "track_url": ""},
  {"name": "Blue Dart", "track_url": ""},
  {"name": "India Post", "track_url": ""}
]', 'NORAVE');

-- What the store sees: only the dispatch window of the newest version, never who changed it.
CREATE VIEW content_public.delivery_v1 AS
SELECT d.version, d.ready_min_days, d.ready_max_days
  FROM ops.delivery_settings d
 ORDER BY d.version DESC
 LIMIT 1;
GRANT SELECT ON content_public.delivery_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW content_public.delivery_v1;
DROP TABLE ops.delivery_settings;
DROP FUNCTION ops.delivery_append_only();
