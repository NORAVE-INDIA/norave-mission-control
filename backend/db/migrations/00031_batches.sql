-- +goose Up
-- Pre-order batches (S8c). A batch belongs to one product: how many pieces, when reservations close, the go
-- ahead number and the dispatch date. Piece numbers are held only through catalog.reserve_batch_pieces, which
-- the store calls when a payment is confirmed (S9a): it locks the batch row, so two shoppers never share a
-- number and the last piece is never given twice. Lock order everywhere: the batch row first, then its pieces.

CREATE TABLE catalog.batches (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  product_id        uuid NOT NULL REFERENCES catalog.products (id) ON DELETE RESTRICT,
  number            integer NOT NULL CHECK (number BETWEEN 1 AND 99),
  pieces            integer NOT NULL CHECK (pieces BETWEEN 1 AND 500),
  go_ahead          integer NOT NULL CHECK (go_ahead BETWEEN 1 AND 500),
  opens_at          timestamptz NOT NULL,
  closes_at         timestamptz NOT NULL,
  dispatch_by       date NOT NULL,
  -- The first promise, kept when the batch is extended (once).
  first_dispatch_by date,
  state             text NOT NULL DEFAULT 'planned' CHECK (state IN
    ('planned', 'open', 'closed', 'being_made', 'ready', 'dispatched', 'called_off')),
  maker_name        text CHECK (length(maker_name) <= 120),
  cost_paise        bigint CHECK (cost_paise BETWEEN 0 AND 100000000000),
  notes             text CHECK (length(notes) <= 1000),
  opened_at         timestamptz,
  closed_at         timestamptz,
  went_ahead_at     timestamptz,
  extended_at       timestamptz,
  arrived_at        timestamptz,
  dispatched_at     timestamptz,
  called_off_at     timestamptz,
  version           integer NOT NULL DEFAULT 1,
  created_by        uuid,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT batches_number_key UNIQUE (product_id, number),
  CONSTRAINT batches_go_ahead_within CHECK (go_ahead <= pieces),
  CONSTRAINT batches_dates CHECK (closes_at > opens_at),
  CONSTRAINT batches_extended_once CHECK ((first_dispatch_by IS NULL) = (extended_at IS NULL)),
  CONSTRAINT batches_extended_later CHECK (first_dispatch_by IS NULL OR dispatch_by > first_dispatch_by)
);
-- One batch open per product at a time.
CREATE UNIQUE INDEX batches_one_open ON catalog.batches (product_id) WHERE state = 'open';
CREATE INDEX batches_product_idx ON catalog.batches (product_id, number DESC);
CREATE TRIGGER batches_touch_updated_at BEFORE UPDATE ON catalog.batches
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

CREATE TABLE catalog.batch_pieces (
  id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  batch_id   uuid NOT NULL REFERENCES catalog.batches (id) ON DELETE RESTRICT,
  piece_no   integer NOT NULL CHECK (piece_no BETWEEN 1 AND 500),
  variant_id uuid NOT NULL REFERENCES catalog.variants (id) ON DELETE RESTRICT,
  -- A commerce order. No foreign key, because the store owns that table.
  order_id   uuid NOT NULL,
  state      text NOT NULL DEFAULT 'held' CHECK (state IN ('held', 'freed')),
  held_at    timestamptz NOT NULL DEFAULT now(),
  freed_at   timestamptz,
  CONSTRAINT batch_pieces_freed CHECK ((state = 'freed') = (freed_at IS NOT NULL))
);
-- A number is held by one order at a time; a freed number can be held again.
CREATE UNIQUE INDEX batch_pieces_held_key ON catalog.batch_pieces (batch_id, piece_no) WHERE state = 'held';
CREATE INDEX batch_pieces_order_idx ON catalog.batch_pieces (order_id);
CREATE INDEX batch_pieces_batch_idx ON catalog.batch_pieces (batch_id, state);
-- Numbers are only ever given out and freed by the functions below: Mission Control only reads them.
REVOKE INSERT, UPDATE, DELETE ON catalog.batch_pieces FROM mc_api;

-- Leftover pieces entering stock name their batch: one movement per size per batch.
ALTER TABLE catalog.stock_movements ADD COLUMN batch_id uuid REFERENCES catalog.batches (id);
CREATE UNIQUE INDEX stock_movements_batch_once ON catalog.stock_movements (batch_id, variant_id) WHERE batch_id IS NOT NULL;

GRANT SELECT, UPDATE ON catalog.batches TO stock_owner;
GRANT SELECT, INSERT, UPDATE ON catalog.batch_pieces TO stock_owner;

-- Hold the lowest free numbers of an open batch for one order and size, and return them. A repeat for the same
-- order and size returns the same numbers. Not enough left raises BATCH_FULL and holds nothing.
-- +goose StatementBegin
CREATE FUNCTION catalog.reserve_batch_pieces(
  p_order_id uuid, p_batch_id uuid, p_variant_id uuid, p_quantity integer
) RETURNS integer[]
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_batch    catalog.batches%ROWTYPE;
  v_existing integer[];
  v_free     integer[];
BEGIN
  IF p_order_id IS NULL OR p_batch_id IS NULL OR p_variant_id IS NULL OR p_quantity IS NULL
     OR p_quantity NOT BETWEEN 1 AND 10 THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT',
      DETAIL = 'Order, batch, size and a quantity of 1 to 10 are all required.';
  END IF;

  SELECT * INTO v_batch FROM catalog.batches WHERE id = p_batch_id FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR040', MESSAGE = 'BATCH_NOT_FOUND', DETAIL = 'No batch with that id.';
  END IF;

  -- A repeat (a retried payment confirmation) answers with what it already holds, even after the batch closed.
  SELECT pg_catalog.array_agg(piece_no ORDER BY piece_no) INTO v_existing
    FROM catalog.batch_pieces
   WHERE batch_id = p_batch_id AND order_id = p_order_id AND variant_id = p_variant_id AND state = 'held';
  IF v_existing IS NOT NULL THEN
    IF pg_catalog.cardinality(v_existing) = p_quantity THEN
      RETURN v_existing;
    END IF;
    RAISE EXCEPTION USING ERRCODE = 'NR005', MESSAGE = 'INVALID_TRANSITION',
      DETAIL = 'This order already holds a different number of pieces of this size.';
  END IF;

  IF v_batch.state <> 'open' OR pg_catalog.now() >= v_batch.closes_at THEN
    RAISE EXCEPTION USING ERRCODE = 'NR041', MESSAGE = 'BATCH_CLOSED', DETAIL = 'The batch is not taking reservations.';
  END IF;

  -- A product taken off the store (archived or in the trash) gives out no numbers, even with its batch open.
  PERFORM 1 FROM catalog.products p WHERE p.id = v_batch.product_id AND p.status = 'active' AND p.deleted_at IS NULL;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR003', MESSAGE = 'VARIANT_UNAVAILABLE', DETAIL = 'The product is not on sale.';
  END IF;

  PERFORM 1 FROM catalog.variants v
   WHERE v.id = p_variant_id AND v.product_id = v_batch.product_id AND v.status = 'active';
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR003', MESSAGE = 'VARIANT_UNAVAILABLE',
      DETAIL = 'The size is not part of this batch''s product or is not on sale.';
  END IF;

  SELECT pg_catalog.array_agg(n ORDER BY n) INTO v_free
    FROM (SELECT n FROM pg_catalog.generate_series(1, v_batch.pieces) AS n
           WHERE NOT EXISTS (SELECT 1 FROM catalog.batch_pieces p
                              WHERE p.batch_id = p_batch_id AND p.piece_no = n AND p.state = 'held')
           ORDER BY n
           LIMIT p_quantity) AS f;
  IF v_free IS NULL OR pg_catalog.cardinality(v_free) < p_quantity THEN
    RAISE EXCEPTION USING ERRCODE = 'NR042', MESSAGE = 'BATCH_FULL',
      DETAIL = coalesce(pg_catalog.cardinality(v_free), 0)::text;
  END IF;

  INSERT INTO catalog.batch_pieces (batch_id, piece_no, variant_id, order_id)
  SELECT p_batch_id, n, p_variant_id, p_order_id FROM pg_catalog.unnest(v_free) AS n;
  RETURN v_free;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.reserve_batch_pieces(uuid, uuid, uuid, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.reserve_batch_pieces(uuid, uuid, uuid, integer) TO store_api;
ALTER FUNCTION catalog.reserve_batch_pieces(uuid, uuid, uuid, integer) OWNER TO stock_owner;

-- Free every number an order holds (cancel and refund), so the next shopper can have it. Returns how many.
-- +goose StatementBegin
CREATE FUNCTION catalog.free_batch_pieces(p_order_id uuid) RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_count integer;
BEGIN
  IF p_order_id IS NULL THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT', DETAIL = 'The order is required.';
  END IF;
  -- The batch rows first, in one order, as reserve_batch_pieces does.
  PERFORM 1 FROM catalog.batches b
   WHERE b.id IN (SELECT p.batch_id FROM catalog.batch_pieces p WHERE p.order_id = p_order_id AND p.state = 'held')
   ORDER BY b.id
     FOR UPDATE;
  UPDATE catalog.batch_pieces SET state = 'freed', freed_at = pg_catalog.now()
   WHERE order_id = p_order_id AND state = 'held';
  GET DIAGNOSTICS v_count = ROW_COUNT;
  RETURN v_count;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.free_batch_pieces(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.free_batch_pieces(uuid) TO store_api, order_owner;
ALTER FUNCTION catalog.free_batch_pieces(uuid) OWNER TO stock_owner;

-- Put a batch's good pieces of one size that no order holds into stock, in one movement naming the batch.
-- Mission Control calls it when a batch arrives, before it marks the batch ready, in the same transaction.
-- +goose StatementBegin
CREATE FUNCTION catalog.receive_batch_stock(p_batch_id uuid, p_variant_id uuid, p_quantity integer, p_actor text)
RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_batch catalog.batches%ROWTYPE;
  v_new   integer;
BEGIN
  IF p_batch_id IS NULL OR p_variant_id IS NULL OR p_quantity IS NULL OR p_actor IS NULL
     OR p_quantity NOT BETWEEN 1 AND 100000 OR pg_catalog.length(p_actor) NOT BETWEEN 1 AND 100 THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT',
      DETAIL = 'Batch, size, a quantity of 1 to 1,00,000 and the actor are all required.';
  END IF;
  SELECT * INTO v_batch FROM catalog.batches WHERE id = p_batch_id FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR040', MESSAGE = 'BATCH_NOT_FOUND', DETAIL = 'No batch with that id.';
  END IF;
  IF v_batch.state NOT IN ('closed', 'being_made') THEN
    RAISE EXCEPTION USING ERRCODE = 'NR044', MESSAGE = 'BATCH_WRONG_STATE',
      DETAIL = 'Only a closed batch or one being made can arrive.';
  END IF;
  UPDATE catalog.variants v SET stock_on_hand = v.stock_on_hand + p_quantity
   WHERE v.id = p_variant_id AND v.product_id = v_batch.product_id
  RETURNING v.stock_on_hand INTO v_new;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR003', MESSAGE = 'VARIANT_UNAVAILABLE',
      DETAIL = 'The size is not part of this batch''s product.';
  END IF;
  IF v_new > 100000 THEN
    RAISE EXCEPTION USING ERRCODE = 'NR013', MESSAGE = 'STOCK_TOO_HIGH', DETAIL = 'The stock cannot go above 1,00,000 for one size.';
  END IF;
  INSERT INTO catalog.stock_movements (variant_id, delta, reason, actor, note, batch_id)
  VALUES (p_variant_id, p_quantity, 'restock', p_actor, 'Batch ' || pg_catalog.lpad(v_batch.number::text, 2, '0') || ' arrived', p_batch_id);
  RETURN v_new;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.receive_batch_stock(uuid, uuid, integer, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.receive_batch_stock(uuid, uuid, integer, text) TO mc_api;
ALTER FUNCTION catalog.receive_batch_stock(uuid, uuid, integer, text) OWNER TO stock_owner;

-- While a batch is open its product stays Pre-order: a publish or a restore cannot move it off.
-- +goose StatementBegin
CREATE FUNCTION catalog.products_batch_guard() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  IF NEW.sell_state <> 'preorder'
     AND EXISTS (SELECT 1 FROM catalog.batches b WHERE b.product_id = NEW.id AND b.state = 'open') THEN
    RAISE EXCEPTION USING ERRCODE = 'NR043', MESSAGE = 'BATCH_OPEN',
      DETAIL = 'A batch is open, so the product stays Pre-order until it closes.';
  END IF;
  RETURN NEW;
END
$fn$;
-- +goose StatementEnd
CREATE TRIGGER products_batch_guard BEFORE UPDATE OF sell_state ON catalog.products
  FOR EACH ROW WHEN (OLD.sell_state IS DISTINCT FROM NEW.sell_state)
  EXECUTE FUNCTION catalog.products_batch_guard();

-- What the store sees: per live product, its open batch, or else the latest one that has opened and was not called
-- off. Never the maker, the cost or the notes. taking is true while it takes reservations: open, before it closes,
-- a number free.
CREATE VIEW catalog_public.batches_v1 AS
SELECT DISTINCT ON (b.product_id)
       b.id, b.product_id, b.number, b.pieces, b.go_ahead, b.closes_at, b.dispatch_by,
       (b.first_dispatch_by IS NOT NULL) AS extended,
       coalesce(h.held, 0)::integer AS held,
       (b.state = 'open' AND now() < b.closes_at AND coalesce(h.held, 0) < b.pieces) AS taking
  FROM catalog.batches b
  JOIN catalog.products p ON p.id = b.product_id AND p.status = 'active' AND p.deleted_at IS NULL
  LEFT JOIN LATERAL (SELECT count(*) AS held FROM catalog.batch_pieces x
                      WHERE x.batch_id = b.id AND x.state = 'held') h ON true
 WHERE b.state NOT IN ('planned', 'called_off')
 ORDER BY b.product_id, (b.state = 'open') DESC, b.number DESC;
GRANT SELECT ON catalog_public.batches_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.batches_v1;
DROP TRIGGER products_batch_guard ON catalog.products;
DROP FUNCTION catalog.products_batch_guard();
DROP FUNCTION catalog.receive_batch_stock(uuid, uuid, integer, text);
DROP FUNCTION catalog.free_batch_pieces(uuid);
DROP FUNCTION catalog.reserve_batch_pieces(uuid, uuid, uuid, integer);
DROP INDEX catalog.stock_movements_batch_once;
ALTER TABLE catalog.stock_movements DROP COLUMN batch_id;
DROP TABLE catalog.batch_pieces;
DROP TABLE catalog.batches;
