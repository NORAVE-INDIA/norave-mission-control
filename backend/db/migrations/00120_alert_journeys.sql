-- Three journeys that keep a promise the store made (G3, 27 Dec 2026), on from the start: Back in stock (people waiting
-- for a sold out size, or on a product's Notify me list, once it can be bought), A saved piece costs less (people who
-- said yes to offers) and Birthday note (people who gave their birthday for it). Each starts with what happens from now
-- on. Their emails are kept in content.journey_emails like the others.
-- Plan: norave-workspace/08-strategy/tech/SHOPPER-GAPS-PLAN.md.

-- +goose Up
ALTER TABLE content.journeys DROP CONSTRAINT journeys_kind_check;
ALTER TABLE content.journeys ADD CONSTRAINT journeys_kind_check
  CHECK (kind IN ('batch_opening', 'back_in_size', 'back_in_stock', 'saved_less', 'birthday', 'checkout_left', 'win_back', 'review_request'));
INSERT INTO content.journeys (kind, is_on, on_since, wait_hours) VALUES
  ('back_in_stock', true, now(), 0),
  ('saved_less', true, now(), 0),
  ('birthday', true, now(), 0);

-- +goose Down
DELETE FROM content.journey_emails WHERE kind IN ('back_in_stock', 'saved_less', 'birthday');
DELETE FROM content.journeys WHERE kind IN ('back_in_stock', 'saved_less', 'birthday');
ALTER TABLE content.journeys DROP CONSTRAINT journeys_kind_check;
ALTER TABLE content.journeys ADD CONSTRAINT journeys_kind_check
  CHECK (kind IN ('batch_opening', 'back_in_size', 'checkout_left', 'win_back', 'review_request'));
