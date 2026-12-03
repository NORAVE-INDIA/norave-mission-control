-- Product details and questions (Phase 2, step 2-2, 4 Dec 2026). The facts a shopper and an AI answer both need
-- (material, lining, sole, care, sizes...) as label and value lines, and up to eight questions with their answers.
-- They are edited in the product's working copy and published with it, like every other product field. The store
-- reads them from their own view, so products_v1 and the store's running queries are untouched.
-- Plan: norave-workspace/08-strategy/tech/SEO-AI-SEARCH-PLAN.md, part 3b.

-- +goose Up
ALTER TABLE catalog.products
  ADD COLUMN details   jsonb NOT NULL DEFAULT '[]'
    CONSTRAINT products_details_list CHECK (jsonb_typeof(details) = 'array' AND jsonb_array_length(details) <= 12),
  ADD COLUMN questions jsonb NOT NULL DEFAULT '[]'
    CONSTRAINT products_questions_list CHECK (jsonb_typeof(questions) = 'array' AND jsonb_array_length(questions) <= 8);

CREATE VIEW catalog_public.product_story_v1 AS
SELECT p.id, p.details, p.questions
  FROM catalog.products p
 WHERE p.status = 'active' AND p.deleted_at IS NULL;

GRANT SELECT ON catalog_public.product_story_v1 TO store_api, mc_api, backup_reader;

-- +goose Down
DROP VIEW catalog_public.product_story_v1;
ALTER TABLE catalog.products DROP COLUMN questions, DROP COLUMN details;
