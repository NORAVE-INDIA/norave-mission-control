-- Shared print defaults. The person's name is never stored in this template.
-- +goose Up
CREATE TABLE content.visiting_card_defaults (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    payload jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(payload) = 'object' AND NOT (payload ? 'name')),
    version integer NOT NULL DEFAULT 0 CHECK (version >= 0)
);
INSERT INTO content.visiting_card_defaults DEFAULT VALUES;

-- +goose Down
DROP TABLE content.visiting_card_defaults;
