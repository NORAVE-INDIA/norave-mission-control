-- +goose Up
-- The one free size exchange (Phase 5b1): the new size a shopper asks for is held while the old piece comes back,
-- which takes days, while reserve_stock holds for at most 30 minutes. The hold is a stock reservation like any other,
-- so every count of available stock already leaves it out; it is keyed by the id the exchange order will have, so
-- 5b5 commits it with commit_stock and a refused or called off request lets it go with release_stock.
-- Only order_owner may hold, as with release and commit (00052): the store's return request step, owned by
-- order_owner, checks the order is the shopper's, delivered and inside the window before it holds. The store's own
-- role never may, so nobody can hold stock for weeks by calling it straight.

-- +goose StatementBegin
CREATE FUNCTION catalog.hold_for_exchange(p_order_id uuid, p_variant_id uuid, p_quantity integer, p_days integer)
RETURNS uuid
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_on_hand  integer;
  v_reserved bigint;
  v_existing catalog.stock_reservations%ROWTYPE;
  v_id       uuid;
BEGIN
  IF p_order_id IS NULL OR p_variant_id IS NULL OR p_quantity IS NULL OR p_days IS NULL
     OR p_quantity NOT BETWEEN 1 AND 10 OR p_days NOT BETWEEN 1 AND 21 THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT',
      DETAIL = 'Every argument is required, quantity must be 1 to 10 and days 1 to 21.';
  END IF;

  -- The variant first, then reservations: the lock order of every stock function.
  SELECT v.stock_on_hand INTO v_on_hand
    FROM catalog.variants v
    JOIN catalog.products p ON p.id = v.product_id
   WHERE v.id = p_variant_id AND v.status = 'active' AND p.status = 'active' AND p.deleted_at IS NULL
     FOR UPDATE OF v;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR003', MESSAGE = 'VARIANT_UNAVAILABLE',
      DETAIL = 'The variant does not exist or is not on sale.';
  END IF;

  -- Holding again (a retry, or a hold that ran out before the send) keeps one live hold per exchange and size.
  SELECT * INTO v_existing
    FROM catalog.stock_reservations
   WHERE order_id = p_order_id AND variant_id = p_variant_id AND status IN ('active', 'committed')
     FOR UPDATE;
  IF FOUND AND v_existing.status = 'committed' THEN
    RETURN v_existing.id;
  END IF;
  IF FOUND AND v_existing.quantity = p_quantity AND v_existing.expires_at > pg_catalog.now() THEN
    UPDATE catalog.stock_reservations
       SET expires_at = greatest(expires_at, pg_catalog.now() + pg_catalog.make_interval(days => p_days)),
           updated_at = pg_catalog.now()
     WHERE id = v_existing.id;
    RETURN v_existing.id;
  END IF;
  IF FOUND THEN
    UPDATE catalog.stock_reservations SET status = 'released', released_at = pg_catalog.now() WHERE id = v_existing.id;
  END IF;

  SELECT coalesce(pg_catalog.sum(quantity), 0) INTO v_reserved
    FROM catalog.stock_reservations
   WHERE variant_id = p_variant_id AND status = 'active' AND expires_at > pg_catalog.now();
  IF v_on_hand - v_reserved < p_quantity THEN
    RAISE EXCEPTION USING ERRCODE = 'NR001', MESSAGE = 'OUT_OF_STOCK',
      DETAIL = 'Not enough stock is available for this variant.';
  END IF;

  INSERT INTO catalog.stock_reservations (variant_id, order_id, session_key, quantity, expires_at)
  VALUES (p_variant_id, p_order_id, 'exchange', p_quantity, pg_catalog.now() + pg_catalog.make_interval(days => p_days))
  RETURNING id INTO v_id;
  RETURN v_id;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.hold_for_exchange(uuid, uuid, integer, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.hold_for_exchange(uuid, uuid, integer, integer) TO order_owner;
ALTER FUNCTION catalog.hold_for_exchange(uuid, uuid, integer, integer) OWNER TO stock_owner;
-- The store's return step checks the new size is the same piece in the same colour, as the store sees it.
GRANT USAGE ON SCHEMA catalog_public TO order_owner;
GRANT SELECT ON catalog_public.variants_v1 TO order_owner;

-- +goose Down
REVOKE SELECT ON catalog_public.variants_v1 FROM order_owner;
REVOKE USAGE ON SCHEMA catalog_public FROM order_owner;
DROP FUNCTION catalog.hold_for_exchange(uuid, uuid, integer, integer);
