-- +goose Up
-- Came back to us (13b-3c): a parcel on its way that returned to us (refused, nobody at home, a wrong address), with
-- the reason. While it is back with us the order offers Send again (a new tracking number) or, in 13b-3d, a refund;
-- either settles the mark. At most one open mark per order. Mission Control's own: the store never shows it.
CREATE TABLE ops.parcel_returns (
  id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  order_id        uuid NOT NULL,
  reason          text NOT NULL CHECK (reason IN ('refused', 'not_at_home', 'wrong_address', 'other')),
  note            text NOT NULL DEFAULT '' CHECK (length(note) <= 300),
  created_by      uuid,
  created_by_name text NOT NULL CHECK (length(created_by_name) BETWEEN 1 AND 120),
  created_at      timestamptz NOT NULL DEFAULT now(),
  settled_at      timestamptz,
  settled_how     text CHECK (settled_how IN ('sent_again', 'refunded')),
  settled_by_name text CHECK (length(settled_by_name) BETWEEN 1 AND 120),
  CONSTRAINT parcel_returns_settled_whole CHECK ((settled_at IS NULL) = (settled_how IS NULL) AND (settled_at IS NULL) = (settled_by_name IS NULL))
);
CREATE UNIQUE INDEX parcel_returns_open ON ops.parcel_returns (order_id) WHERE settled_at IS NULL;
CREATE INDEX parcel_returns_order_idx ON ops.parcel_returns (order_id, settled_at);
REVOKE DELETE ON ops.parcel_returns FROM mc_api;

-- Long on the road (13b-3a) in one place: the IST day a parcel's time on the road started, the dispatch or the last
-- Send again, or NULL while it is back with us (an open mark), so a returned parcel is never "long on the road".
-- +goose StatementBegin
CREATE FUNCTION ops.road_start(p_order_id uuid, p_shipped_at timestamptz) RETURNS date
LANGUAGE sql STABLE AS $fn$
  SELECT CASE
    WHEN EXISTS (SELECT 1 FROM ops.parcel_returns r WHERE r.order_id = p_order_id AND r.settled_at IS NULL) THEN NULL
    ELSE (GREATEST(p_shipped_at, (SELECT max(r.settled_at) FROM ops.parcel_returns r
                                  WHERE r.order_id = p_order_id AND r.settled_how = 'sent_again')) AT TIME ZONE 'Asia/Kolkata')::date
  END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION ops.road_start(uuid, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ops.road_start(uuid, timestamptz) TO mc_api;

-- +goose Down
DROP FUNCTION ops.road_start(uuid, timestamptz);
DROP TABLE ops.parcel_returns;
