-- More kinds of size chart (Phase 4, step 4a1, 4 Dec 2026, owner request): caps, full sleeve (jackets and shirts share
-- one chart), half sleeve (jackets, shirts, t-shirts), vests and lowers, beside hats, boots and belts. A shopper keeps
-- one size per kind in Your sizes (4b), and the store draws the kind's measuring figure.

-- +goose Up
ALTER TABLE catalog.size_charts DROP CONSTRAINT size_charts_kind_check;
ALTER TABLE catalog.size_charts ADD CONSTRAINT size_charts_kind_check
  CHECK (kind IN ('hats', 'caps', 'boots', 'belts', 'full_sleeve', 'half_sleeve', 'vests', 'lowers', 'other'));

-- +goose Down
UPDATE catalog.size_charts SET kind = 'other' WHERE kind NOT IN ('hats', 'boots', 'belts', 'other');
ALTER TABLE catalog.size_charts DROP CONSTRAINT size_charts_kind_check;
ALTER TABLE catalog.size_charts ADD CONSTRAINT size_charts_kind_check CHECK (kind IN ('hats', 'boots', 'belts', 'other'));
