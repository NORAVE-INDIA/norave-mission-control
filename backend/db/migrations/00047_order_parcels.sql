-- +goose Up
-- Proof for a claim (13b-3b): the box an order went out in, its weight and size, recorded at packing on the parcel's
-- row (made at packing now, or at dispatch with the courier's charge before). Couriers and Shiprocket settle weight and
-- damage disputes on these, and batch day's bulk file uses the weight. Empty for parcels packed before this step.
ALTER TABLE ops.order_parcels
  ADD COLUMN weight_g    integer CHECK (weight_g BETWEEN 1 AND 50000),
  ADD COLUMN length_cm   integer CHECK (length_cm BETWEEN 1 AND 200),
  ADD COLUMN width_cm    integer CHECK (width_cm BETWEEN 1 AND 200),
  ADD COLUMN height_cm   integer CHECK (height_cm BETWEEN 1 AND 200),
  ADD COLUMN box_by_name text CHECK (length(box_by_name) BETWEEN 1 AND 120),
  ADD COLUMN box_at      timestamptz,
  ADD CONSTRAINT order_parcels_box_whole CHECK (
    (weight_g IS NULL) = (length_cm IS NULL) AND (weight_g IS NULL) = (width_cm IS NULL)
    AND (weight_g IS NULL) = (height_cm IS NULL) AND (weight_g IS NULL) = (box_at IS NULL));

-- +goose Down
ALTER TABLE ops.order_parcels DROP CONSTRAINT order_parcels_box_whole,
  DROP COLUMN box_at, DROP COLUMN box_by_name, DROP COLUMN height_cm, DROP COLUMN width_cm, DROP COLUMN length_cm, DROP COLUMN weight_g;
