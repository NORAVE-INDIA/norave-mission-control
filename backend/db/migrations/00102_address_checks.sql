-- +goose Up
-- The address check before dispatch (Phase 5a1): what looked wrong with a paid order's delivery address, kept per order
-- with a fingerprint of the address it checked, so a changed address is checked again and loses an earlier "It is
-- right". problems holds short codes (words come from Mission Control); empty means it looked right.
CREATE FUNCTION ops.address_key(phone text, line1 text, line2 text, landmark text, city text, state_code text, pincode text)
RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT md5(concat_ws('|', coalesce(phone, ''), coalesce(line1, ''), coalesce(line2, ''), coalesce(landmark, ''),
                        coalesce(city, ''), coalesce(state_code, ''), coalesce(pincode, '')))
$$;
GRANT EXECUTE ON FUNCTION ops.address_key(text, text, text, text, text, text, text) TO mc_api;

CREATE TABLE ops.order_address_checks (
  order_id         uuid PRIMARY KEY,
  address_key      text NOT NULL CHECK (length(address_key) = 32),
  problems         text[] NOT NULL DEFAULT '{}' CHECK (cardinality(problems) <= 10),
  -- false when Shiprocket could not be asked (not set up or not answering): the worker asks again within the hour.
  couriers_checked boolean NOT NULL DEFAULT false,
  checked_at       timestamptz NOT NULL DEFAULT now(),
  fine_by          uuid,
  fine_by_name     text CHECK (length(fine_by_name) BETWEEN 1 AND 120),
  fine_at          timestamptz,
  CONSTRAINT order_address_checks_fine_whole CHECK ((fine_at IS NULL) = (fine_by_name IS NULL))
);
REVOKE TRUNCATE ON ops.order_address_checks FROM mc_api;

-- +goose Down
DROP TABLE ops.order_address_checks;
DROP FUNCTION ops.address_key(text, text, text, text, text, text, text);
