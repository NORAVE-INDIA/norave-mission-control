-- The people a campaign may reach (Phase 15, step 15c, 8 Dec 2026), imported by owners and admins (people.manage).
-- A NORAVÉ person (from our lists, or a file line whose email or number is already theirs) is kept only as a link to
-- commerce.customers, never a copy of their details, so a shopper forgotten on the store drops out on their own. A
-- person from a file who is not a NORAVÉ person keeps the email, number and name the file gave. No foreign key to the
-- store's table: Mission Control never ties its schema to the store's. Emails go only to people with a recorded yes
-- (15d); numbers are for WhatsApp by hand. Plan: norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.2.

-- +goose Up
CREATE TABLE content.campaign_people (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  campaign_id   uuid NOT NULL REFERENCES content.campaigns (id) ON DELETE CASCADE,
  customer_id   uuid,
  email         public.citext CHECK (email IS NULL OR char_length(email::text) BETWEEN 3 AND 254),
  phone         text CHECK (phone IS NULL OR phone ~ '^\+[0-9]{8,15}$'),
  full_name     text CHECK (full_name IS NULL OR char_length(full_name) BETWEEN 1 AND 120),
  -- Where they came from: a list of ours, another campaign, or a file. source_ref is the product, collection or
  -- campaign id, or the file's name; source_label is the name shown.
  source        text NOT NULL CHECK (source IN ('batch', 'offers', 'product', 'collection', 'buyers', 'campaign', 'file')),
  source_ref    text NOT NULL DEFAULT '' CHECK (char_length(source_ref) <= 200),
  source_label  text NOT NULL CHECK (char_length(source_label) BETWEEN 1 AND 200),
  added_by_name text NOT NULL,
  added_at      timestamptz NOT NULL DEFAULT now(),
  -- A NORAVÉ person carries only the link; anyone else carries an email or a number.
  CONSTRAINT campaign_people_who CHECK (
    (customer_id IS NOT NULL AND email IS NULL AND phone IS NULL AND full_name IS NULL)
    OR (customer_id IS NULL AND (email IS NOT NULL OR phone IS NOT NULL)))
);
-- One row a person on a campaign, however they came.
CREATE UNIQUE INDEX campaign_people_customer_key ON content.campaign_people (campaign_id, customer_id) WHERE customer_id IS NOT NULL;
CREATE UNIQUE INDEX campaign_people_email_key ON content.campaign_people (campaign_id, email) WHERE email IS NOT NULL;
CREATE UNIQUE INDEX campaign_people_phone_key ON content.campaign_people (campaign_id, phone) WHERE phone IS NOT NULL;
-- The list on the campaign, newest first, and removing a person from every campaign.
CREATE INDEX campaign_people_list_idx ON content.campaign_people (campaign_id, added_at DESC, id);
CREATE INDEX campaign_people_customer_idx ON content.campaign_people (customer_id) WHERE customer_id IS NOT NULL;

-- +goose Down
DROP TABLE content.campaign_people;
