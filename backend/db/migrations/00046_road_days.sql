-- +goose Up
-- Long on the road (13b-3a): after how many days a parcel on its way without a delivery needs a look. Kept with each
-- version of the delivery settings; the versions before this one take the old fixed 7.
ALTER TABLE ops.delivery_settings ADD COLUMN road_days integer NOT NULL DEFAULT 7 CHECK (road_days BETWEEN 3 AND 30);

-- +goose Down
ALTER TABLE ops.delivery_settings DROP COLUMN road_days;
