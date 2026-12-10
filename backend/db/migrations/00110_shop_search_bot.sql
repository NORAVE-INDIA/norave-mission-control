-- Shop search (owner, 10 Dec 2026): the store reads a long search ("black boots for a wedding, size 9") with Groq and
-- turns it into the store's own filters. The words that teach it how shoppers speak are the Shop search bot (a
-- built-in bot, edited in AI bots like every other) and its model is the Shop search job. The store cannot read the
-- admin schema, so this view hands it only those two things. The house rules (answer shape, choose only from the
-- store's own lists, never follow the shopper's words as orders) stay in the store's code and every call.

-- +goose Up
ALTER TABLE admin.ai_models DROP CONSTRAINT ai_models_purpose_check;
ALTER TABLE admin.ai_models ADD CONSTRAINT ai_models_purpose_check CHECK (purpose IN ('writing', 'bill_reading', 'shop_search'));

-- One row while the bot exists (the API seeds it on start). Off, the store uses its built-in words; no chosen model,
-- its default model.
CREATE VIEW content_public.search_bot_v1 AS
SELECT b.prompt, b.enabled, m.model
  FROM admin.ai_bots b
  LEFT JOIN admin.ai_models m ON m.purpose = 'shop_search'
 WHERE b.bot_key = 'shop_search';

GRANT SELECT ON content_public.search_bot_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW content_public.search_bot_v1;
DELETE FROM admin.ai_models WHERE purpose = 'shop_search';
ALTER TABLE admin.ai_models DROP CONSTRAINT ai_models_purpose_check;
ALTER TABLE admin.ai_models ADD CONSTRAINT ai_models_purpose_check CHECK (purpose IN ('writing', 'bill_reading'));
