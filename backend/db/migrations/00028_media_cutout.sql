-- +goose Up
-- What the pixels of a picture say about it as a cut-out, read when an upload is confirmed, so a lookbook look can
-- be refused when its photo is not the model cut out on a see-through background. NULL means the picture was
-- uploaded before these columns existed and has not been read.
--   clear_corners: all four corners are see-through (the background was removed).
--   subject_box:   the box around everything solid (the model), as {left, top, right, bottom} in pixels.
ALTER TABLE catalog.media_assets ADD COLUMN clear_corners boolean;
ALTER TABLE catalog.media_assets ADD COLUMN subject_box integer[];

-- +goose Down
ALTER TABLE catalog.media_assets DROP COLUMN subject_box;
ALTER TABLE catalog.media_assets DROP COLUMN clear_corners;
