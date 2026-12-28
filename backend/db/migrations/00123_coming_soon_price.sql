-- A piece on Notify me may be on the store without a price: the store says Coming soon in its place (owner, 29 Dec
-- 2026). Nothing can be sold without one, so the guard also runs when the selling state changes.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION catalog.products_active_guard() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  IF NEW.status = 'active' AND (OLD.status IS DISTINCT FROM 'active' OR OLD.sell_state IS DISTINCT FROM NEW.sell_state) THEN
    IF NOT EXISTS (SELECT 1 FROM catalog.variants v WHERE v.product_id = NEW.id AND v.status = 'active')
       OR (NEW.sell_state IS DISTINCT FROM 'notify'
           AND EXISTS (SELECT 1 FROM catalog.variants v WHERE v.product_id = NEW.id AND v.status = 'active' AND v.price_paise IS NULL)) THEN
      RAISE EXCEPTION USING ERRCODE = 'NR020', MESSAGE = 'NOT_PUBLISHABLE',
        DETAIL = 'A product needs at least one active variant, and every active variant needs a price before it is sold.';
    END IF;
  END IF;
  RETURN NEW;
END
$fn$;
-- +goose StatementEnd
DROP TRIGGER products_active_guard ON catalog.products;
CREATE TRIGGER products_active_guard BEFORE UPDATE OF status, sell_state ON catalog.products
  FOR EACH ROW EXECUTE FUNCTION catalog.products_active_guard();

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION catalog.products_active_guard() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $fn$
BEGIN
  IF NEW.status = 'active' AND OLD.status IS DISTINCT FROM 'active' THEN
    IF NOT EXISTS (SELECT 1 FROM catalog.variants v WHERE v.product_id = NEW.id AND v.status = 'active')
       OR EXISTS (SELECT 1 FROM catalog.variants v WHERE v.product_id = NEW.id AND v.status = 'active' AND v.price_paise IS NULL) THEN
      RAISE EXCEPTION USING ERRCODE = 'NR020', MESSAGE = 'NOT_PUBLISHABLE',
        DETAIL = 'A product needs at least one active variant and every active variant needs a price.';
    END IF;
  END IF;
  RETURN NEW;
END
$fn$;
-- +goose StatementEnd
DROP TRIGGER products_active_guard ON catalog.products;
CREATE TRIGGER products_active_guard BEFORE UPDATE OF status ON catalog.products
  FOR EACH ROW EXECUTE FUNCTION catalog.products_active_guard();
