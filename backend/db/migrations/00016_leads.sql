-- +goose Up
-- Leads: shops and makers found through Google Places or imported from a CSV, with the follow up
-- state of each. Business data for sourcing trips, so it lives with the other operations tables.
CREATE TABLE ops.leads (
  id              uuid PRIMARY KEY DEFAULT uuidv7(),
  kind            text NOT NULL DEFAULT 'supplier' CHECK (kind IN ('supplier', 'shop', 'other')),
  name            text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
  category        text CHECK (length(category) <= 120),
  phone           text CHECK (length(phone) <= 40),
  -- Digits only, for finding the same business twice.
  phone_digits    text GENERATED ALWAYS AS (NULLIF(regexp_replace(COALESCE(phone, ''), '[^0-9]', '', 'g'), '')) STORED,
  website         text CHECK (length(website) <= 500),
  address         text CHECK (length(address) <= 500),
  city            text CHECK (length(city) <= 120),
  maps_url        text CHECK (length(maps_url) <= 500),
  place_id        text CHECK (length(place_id) <= 300),
  rating          numeric(2, 1) CHECK (rating BETWEEN 0 AND 5),
  reviews         integer CHECK (reviews >= 0),
  source          text NOT NULL CHECK (source IN ('places', 'csv', 'manual')),
  status          text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'contacted', 'replied', 'visiting', 'partner', 'not_interested')),
  notes           text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
  next_follow_up  date,
  created_by      uuid,
  created_by_name text NOT NULL DEFAULT '',
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX leads_place_id_key ON ops.leads (place_id) WHERE place_id IS NOT NULL;
CREATE INDEX leads_phone_digits_idx ON ops.leads (phone_digits) WHERE phone_digits IS NOT NULL;
CREATE INDEX leads_status_created_idx ON ops.leads (status, created_at DESC);
CREATE INDEX leads_search_trgm_idx ON ops.leads
  USING gin ((name || ' ' || COALESCE(category, '') || ' ' || COALESCE(address, '') || ' ' || COALESCE(city, '')) public.gin_trgm_ops);
CREATE TRIGGER leads_touch_updated_at BEFORE UPDATE ON ops.leads
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

-- +goose Down
DROP TABLE ops.leads;
