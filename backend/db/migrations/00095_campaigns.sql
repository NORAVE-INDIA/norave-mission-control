-- Campaigns (Phase 15, step 15b, 8 Dec 2026). A campaign is a title, what it offers, its dates, the pieces it is
-- about, a 16:9 thumbnail from the media library, the image prompt the Campaign image bot wrote, and a code every link
-- of it carries (utm_campaign). Its state comes from the dates (IST days). Emails, import and the discount come in
-- 15c and 15d. Mission Control only: the store reads nothing here. Owners, admins and editors change them
-- (campaigns.edit). Plan: norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md section 10.7.

-- +goose Up
CREATE TABLE content.campaigns (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  title            text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 80),
  -- What we offer, a short Markdown line.
  offer            text NOT NULL DEFAULT '' CHECK (char_length(offer) <= 300),
  -- The same shape the store's campaign_emails.code accepts.
  code             text NOT NULL CHECK (code ~ '^[a-z0-9][a-z0-9-]{0,59}$'),
  starts_on        date,
  ends_on          date,
  thumb_asset_id   uuid REFERENCES catalog.media_assets (id) ON DELETE RESTRICT,
  image_prompt     text NOT NULL DEFAULT '' CHECK (char_length(image_prompt) <= 4000),
  version          integer NOT NULL DEFAULT 1,
  created_by_name  text NOT NULL,
  updated_by_name  text NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  deleted_at       timestamptz,
  CONSTRAINT campaigns_dates CHECK (ends_on IS NULL OR (starts_on IS NOT NULL AND ends_on >= starts_on))
);
-- A deleted campaign frees its code.
CREATE UNIQUE INDEX campaigns_code_key ON content.campaigns (code) WHERE deleted_at IS NULL;
CREATE INDEX campaigns_list_idx ON content.campaigns (created_at DESC, id) WHERE deleted_at IS NULL;
CREATE INDEX campaigns_thumb_idx ON content.campaigns (thumb_asset_id) WHERE thumb_asset_id IS NOT NULL;

CREATE TRIGGER campaigns_touch_updated_at BEFORE UPDATE ON content.campaigns
  FOR EACH ROW EXECUTE FUNCTION ops.touch_updated_at();

-- The pieces a campaign is about, up to 12, in order.
CREATE TABLE content.campaign_products (
  campaign_id uuid NOT NULL REFERENCES content.campaigns (id) ON DELETE CASCADE,
  product_id  uuid NOT NULL REFERENCES catalog.products (id) ON DELETE CASCADE,
  position    integer NOT NULL CHECK (position BETWEEN 0 AND 11),
  PRIMARY KEY (campaign_id, product_id)
);
CREATE INDEX campaign_products_product_idx ON content.campaign_products (product_id);

-- +goose Down
DROP TABLE content.campaign_products;
DROP TABLE content.campaigns;
