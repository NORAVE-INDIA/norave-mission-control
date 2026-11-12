-- +goose Up
-- Stock functions, owned by stock_owner and run with its rights, so the store
-- can reserve and commit stock without any table access in catalog.
-- Available stock = stock_on_hand minus active, unexpired reservations (expiry
-- is lazy, there is no sweeper). Lock order everywhere: the variant row first,
-- then reservation rows, never a reservation and then its variant.

-- +goose StatementBegin
CREATE FUNCTION catalog.reserve_stock(
  p_order_id uuid, p_variant_id uuid, p_quantity integer, p_session_key text, p_ttl_minutes integer DEFAULT 15
) RETURNS uuid
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_on_hand  integer;
  v_reserved bigint;
  v_held     integer;
  v_existing catalog.stock_reservations%ROWTYPE;
  v_id       uuid;
BEGIN
  IF p_order_id IS NULL OR p_variant_id IS NULL OR p_quantity IS NULL OR p_session_key IS NULL OR p_ttl_minutes IS NULL
     OR p_quantity NOT BETWEEN 1 AND 10
     OR p_ttl_minutes NOT BETWEEN 1 AND 30
     OR pg_catalog.length(p_session_key) NOT BETWEEN 1 AND 128 THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT',
      DETAIL = 'Every argument is required, quantity must be 1 to 10, ttl 1 to 30 minutes and session key 1 to 128 characters.';
  END IF;

  SELECT v.stock_on_hand INTO v_on_hand
    FROM catalog.variants v
    JOIN catalog.products p ON p.id = v.product_id
   WHERE v.id = p_variant_id
     AND v.status = 'active'
     AND p.status = 'active'
     AND p.deleted_at IS NULL
     FOR UPDATE OF v;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR003', MESSAGE = 'VARIANT_UNAVAILABLE',
      DETAIL = 'The variant does not exist or is not on sale.';
  END IF;

  -- One live reservation per order and variant (the partial unique index).
  SELECT * INTO v_existing
    FROM catalog.stock_reservations
   WHERE order_id = p_order_id AND variant_id = p_variant_id AND status IN ('active', 'committed')
     FOR UPDATE;
  IF FOUND AND v_existing.status = 'committed' THEN
    IF v_existing.quantity = p_quantity THEN
      RETURN v_existing.id;
    END IF;
    RAISE EXCEPTION USING ERRCODE = 'NR005', MESSAGE = 'INVALID_TRANSITION',
      DETAIL = 'This order already bought this variant in a different quantity.';
  END IF;
  IF FOUND THEN
    IF v_existing.expires_at > pg_catalog.now() AND v_existing.quantity = p_quantity THEN
      RETURN v_existing.id;
    END IF;
    UPDATE catalog.stock_reservations
       SET status = 'released', released_at = pg_catalog.now()
     WHERE id = v_existing.id;
  END IF;

  SELECT pg_catalog.count(*) INTO v_held
    FROM catalog.stock_reservations
   WHERE session_key = p_session_key AND status = 'active' AND expires_at > pg_catalog.now();
  IF v_held >= 20 THEN
    RAISE EXCEPTION USING ERRCODE = 'NR002', MESSAGE = 'TOO_MANY_RESERVATIONS',
      DETAIL = 'This session already holds 20 active reservations.';
  END IF;

  SELECT coalesce(pg_catalog.sum(quantity), 0) INTO v_reserved
    FROM catalog.stock_reservations
   WHERE variant_id = p_variant_id AND status = 'active' AND expires_at > pg_catalog.now();
  IF v_on_hand - v_reserved < p_quantity THEN
    RAISE EXCEPTION USING ERRCODE = 'NR001', MESSAGE = 'OUT_OF_STOCK',
      DETAIL = 'Not enough stock is available for this variant.';
  END IF;

  INSERT INTO catalog.stock_reservations (variant_id, order_id, session_key, quantity, expires_at)
  VALUES (p_variant_id, p_order_id, p_session_key, p_quantity,
          pg_catalog.now() + pg_catalog.make_interval(mins => p_ttl_minutes))
  RETURNING id INTO v_id;
  RETURN v_id;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.reserve_stock(uuid, uuid, integer, text, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.reserve_stock(uuid, uuid, integer, text, integer) TO store_api;
ALTER FUNCTION catalog.reserve_stock(uuid, uuid, integer, text, integer) OWNER TO stock_owner;

-- +goose StatementBegin
CREATE FUNCTION catalog.release_stock(p_reservation_id uuid, p_order_id uuid) RETURNS boolean
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_status text;
BEGIN
  IF p_reservation_id IS NULL OR p_order_id IS NULL THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT',
      DETAIL = 'Reservation and order are required.';
  END IF;

  SELECT status INTO v_status
    FROM catalog.stock_reservations
   WHERE id = p_reservation_id AND order_id = p_order_id
     FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR004', MESSAGE = 'RESERVATION_NOT_FOUND',
      DETAIL = 'No reservation matches this id and order.';
  END IF;
  IF v_status <> 'active' THEN
    RETURN false;
  END IF;

  UPDATE catalog.stock_reservations
     SET status = 'released', released_at = pg_catalog.now()
   WHERE id = p_reservation_id;
  RETURN true;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.release_stock(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.release_stock(uuid, uuid) TO store_api, order_owner;
ALTER FUNCTION catalog.release_stock(uuid, uuid) OWNER TO stock_owner;

-- +goose StatementBegin
CREATE FUNCTION catalog.commit_stock(p_reservation_id uuid, p_order_id uuid) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_variant_id uuid;
  v_on_hand    integer;
  v_other      bigint;
  v_res        catalog.stock_reservations%ROWTYPE;
BEGIN
  IF p_reservation_id IS NULL OR p_order_id IS NULL THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT',
      DETAIL = 'Reservation and order are required.';
  END IF;

  -- Find the variant without a lock, lock it, then lock the reservation.
  SELECT variant_id INTO v_variant_id
    FROM catalog.stock_reservations
   WHERE id = p_reservation_id AND order_id = p_order_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR004', MESSAGE = 'RESERVATION_NOT_FOUND',
      DETAIL = 'No reservation matches this id and order.';
  END IF;

  SELECT stock_on_hand INTO v_on_hand
    FROM catalog.variants
   WHERE id = v_variant_id
     FOR UPDATE;

  SELECT * INTO v_res
    FROM catalog.stock_reservations
   WHERE id = p_reservation_id AND order_id = p_order_id
     FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR004', MESSAGE = 'RESERVATION_NOT_FOUND',
      DETAIL = 'No reservation matches this id and order.';
  END IF;

  IF v_res.status = 'committed' THEN
    RETURN;
  ELSIF v_res.status = 'restocked' THEN
    RAISE EXCEPTION USING ERRCODE = 'NR005', MESSAGE = 'INVALID_TRANSITION',
      DETAIL = 'A restocked reservation cannot be committed.';
  END IF;

  IF v_res.status = 'released' OR v_res.expires_at <= pg_catalog.now() THEN
    -- A newer hold for the same order and variant replaced this one; commit
    -- that one instead (the order line must point at the latest reservation).
    PERFORM 1 FROM catalog.stock_reservations
     WHERE order_id = v_res.order_id AND variant_id = v_res.variant_id
       AND status IN ('active', 'committed') AND id <> v_res.id;
    IF FOUND THEN
      RAISE EXCEPTION USING ERRCODE = 'NR005', MESSAGE = 'INVALID_TRANSITION',
        DETAIL = 'A newer reservation exists for this order and variant.';
    END IF;
    -- The hold lapsed, so the stock may have gone to someone else.
    SELECT coalesce(pg_catalog.sum(quantity), 0) INTO v_other
      FROM catalog.stock_reservations
     WHERE variant_id = v_res.variant_id AND status = 'active' AND expires_at > pg_catalog.now()
       AND id <> v_res.id;
    IF v_on_hand - v_other < v_res.quantity THEN
      RAISE EXCEPTION USING ERRCODE = 'NR001', MESSAGE = 'OUT_OF_STOCK',
        DETAIL = 'The hold lapsed and the stock is no longer available.';
    END IF;
  END IF;

  IF v_on_hand < v_res.quantity THEN
    RAISE EXCEPTION USING ERRCODE = 'NR001', MESSAGE = 'OUT_OF_STOCK',
      DETAIL = 'Not enough stock on hand.';
  END IF;

  UPDATE catalog.variants SET stock_on_hand = stock_on_hand - v_res.quantity WHERE id = v_res.variant_id;
  UPDATE catalog.stock_reservations
     SET status = 'committed', committed_at = pg_catalog.now()
   WHERE id = v_res.id;
  INSERT INTO catalog.stock_movements (variant_id, delta, reason, reservation_id, order_id, actor)
  VALUES (v_res.variant_id, -v_res.quantity, 'sale', v_res.id, v_res.order_id, 'store');
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.commit_stock(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.commit_stock(uuid, uuid) TO store_api, order_owner;
ALTER FUNCTION catalog.commit_stock(uuid, uuid) OWNER TO stock_owner;

-- +goose StatementBegin
CREATE FUNCTION catalog.restock_reservation(p_reservation_id uuid, p_order_id uuid, p_reason text) RETURNS boolean
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_variant_id uuid;
  v_res        catalog.stock_reservations%ROWTYPE;
BEGIN
  IF p_reservation_id IS NULL OR p_order_id IS NULL OR p_reason IS NULL OR p_reason NOT IN ('restock', 'return') THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT',
      DETAIL = 'Reservation and order are required and the reason must be restock or return.';
  END IF;

  SELECT variant_id INTO v_variant_id
    FROM catalog.stock_reservations
   WHERE id = p_reservation_id AND order_id = p_order_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR004', MESSAGE = 'RESERVATION_NOT_FOUND',
      DETAIL = 'No reservation matches this id and order.';
  END IF;

  PERFORM 1 FROM catalog.variants WHERE id = v_variant_id FOR UPDATE;

  SELECT * INTO v_res
    FROM catalog.stock_reservations
   WHERE id = p_reservation_id AND order_id = p_order_id
     FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR004', MESSAGE = 'RESERVATION_NOT_FOUND',
      DETAIL = 'No reservation matches this id and order.';
  END IF;

  IF v_res.status = 'restocked' THEN
    RETURN false;
  ELSIF v_res.status <> 'committed' THEN
    RAISE EXCEPTION USING ERRCODE = 'NR005', MESSAGE = 'INVALID_TRANSITION',
      DETAIL = 'Only a committed reservation can be restocked.';
  END IF;

  UPDATE catalog.variants SET stock_on_hand = stock_on_hand + v_res.quantity WHERE id = v_res.variant_id;
  UPDATE catalog.stock_reservations
     SET status = 'restocked', restocked_at = pg_catalog.now()
   WHERE id = v_res.id;
  INSERT INTO catalog.stock_movements (variant_id, delta, reason, reservation_id, order_id, actor)
  VALUES (v_res.variant_id, v_res.quantity, p_reason, v_res.id, v_res.order_id, 'system');
  RETURN true;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.restock_reservation(uuid, uuid, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.restock_reservation(uuid, uuid, text) TO order_owner;
ALTER FUNCTION catalog.restock_reservation(uuid, uuid, text) OWNER TO stock_owner;

-- +goose Down
-- Only a function's owner may drop it, and mc_migrator does not inherit
-- stock_owner's rights, so act as stock_owner for the drops.
SET ROLE stock_owner;
DROP FUNCTION catalog.restock_reservation(uuid, uuid, text);
DROP FUNCTION catalog.commit_stock(uuid, uuid);
DROP FUNCTION catalog.release_stock(uuid, uuid);
DROP FUNCTION catalog.reserve_stock(uuid, uuid, integer, text, integer);
RESET ROLE;
