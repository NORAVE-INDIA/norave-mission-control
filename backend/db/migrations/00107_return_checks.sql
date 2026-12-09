-- +goose Up
-- A returned piece is checked in (Phase 5b4): the people who pack and send scan it, or pick its line, and say it is
-- fine (back in stock) or not (worn, tags off, damaged, something else; kept out of stock, with a note and a photo).
-- One row per check of one piece or more of one return line. Never changed after: a mistake is put right with Adjust
-- stock, so the record of what came back stays as it was. request_key is the screen's key for one tap, so a second
-- tap or a retry records nothing twice.
CREATE TABLE ops.return_checks (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  order_id        uuid NOT NULL,
  request_id      uuid NOT NULL,
  return_line_id  uuid NOT NULL,
  variant_id      uuid NOT NULL,
  quantity        integer NOT NULL CHECK (quantity BETWEEN 1 AND 10),
  fine            boolean NOT NULL,
  why             text CHECK (why IN ('worn', 'tags_off', 'damaged', 'other')),
  note            text NOT NULL DEFAULT '' CHECK (length(note) <= 300),
  -- The photo of a piece that is not fine, in the private bucket (it may show the shopper's label).
  photo_key       text CHECK (length(photo_key) BETWEEN 1 AND 300),
  request_key     uuid NOT NULL UNIQUE,
  checked_by      uuid,
  checked_by_name text NOT NULL CHECK (length(checked_by_name) BETWEEN 1 AND 120),
  created_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT return_checks_why CHECK (fine = (why IS NULL)),
  CONSTRAINT return_checks_photo CHECK (NOT fine OR photo_key IS NULL)
);
-- The order page reads an order's checks; a check counts what is already checked on its line; the Blinking Dot asks
-- whether a request has any check.
CREATE INDEX return_checks_order ON ops.return_checks (order_id);
CREATE INDEX return_checks_line ON ops.return_checks (return_line_id);
CREATE INDEX return_checks_request ON ops.return_checks (request_id);
REVOKE UPDATE, DELETE, TRUNCATE ON ops.return_checks FROM mc_api;

-- A fine piece goes back on the shelf: stock up by the pieces, a "return" movement naming the order, kept once per
-- retry key (the check's), so a retry never counts it twice. A retired size or archived product takes it back too:
-- the piece is on the shelf either way. Owned by stock_owner like the other stock functions; only Mission Control.
-- +goose StatementBegin
CREATE FUNCTION catalog.return_to_stock(
  p_variant_id uuid, p_quantity integer, p_order_id uuid, p_actor text, p_note text, p_request_key uuid
) RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
  v_on_hand integer;
BEGIN
  IF p_variant_id IS NULL OR p_quantity IS NULL OR p_order_id IS NULL OR p_actor IS NULL OR p_request_key IS NULL
     OR p_quantity NOT BETWEEN 1 AND 10
     OR pg_catalog.length(p_actor) NOT BETWEEN 1 AND 100
     OR (p_note IS NOT NULL AND pg_catalog.length(p_note) > 200) THEN
    RAISE EXCEPTION USING ERRCODE = '22023', MESSAGE = 'INVALID_ARGUMENT',
      DETAIL = 'Variant, quantity 1 to 10, order, actor and key are required; the note takes 200 letters.';
  END IF;

  SELECT v.stock_on_hand INTO v_on_hand FROM catalog.variants v WHERE v.id = p_variant_id FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION USING ERRCODE = 'NR003', MESSAGE = 'VARIANT_UNAVAILABLE', DETAIL = 'The variant does not exist.';
  END IF;

  -- A retry with the same key changes nothing.
  PERFORM 1 FROM catalog.stock_movements m WHERE m.variant_id = p_variant_id AND m.request_key = p_request_key;
  IF FOUND THEN
    RETURN v_on_hand;
  END IF;

  IF v_on_hand + p_quantity > 100000 THEN
    RAISE EXCEPTION USING ERRCODE = 'NR013', MESSAGE = 'STOCK_TOO_HIGH', DETAIL = 'The stock cannot go above 1,00,000 for one size.';
  END IF;
  UPDATE catalog.variants AS v SET stock_on_hand = v_on_hand + p_quantity WHERE v.id = p_variant_id;
  INSERT INTO catalog.stock_movements (variant_id, delta, reason, order_id, actor, note, request_key)
  VALUES (p_variant_id, p_quantity, 'return', p_order_id, p_actor, NULLIF(pg_catalog.btrim(coalesce(p_note, '')), ''), p_request_key);
  RETURN v_on_hand + p_quantity;
END
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION catalog.return_to_stock(uuid, integer, uuid, text, text, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.return_to_stock(uuid, integer, uuid, text, text, uuid) TO mc_api;
ALTER FUNCTION catalog.return_to_stock(uuid, integer, uuid, text, text, uuid) OWNER TO stock_owner;

-- +goose Down
-- Only a function's owner may drop it, and mc_migrator does not inherit stock_owner's rights.
SET ROLE stock_owner;
DROP FUNCTION catalog.return_to_stock(uuid, integer, uuid, text, text, uuid);
RESET ROLE;
DROP TABLE ops.return_checks;
