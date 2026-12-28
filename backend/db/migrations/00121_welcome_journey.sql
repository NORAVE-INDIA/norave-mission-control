-- The welcome email (G5, 27 Dec 2026), on from the start: a person who makes an account and says yes to offers gets one
-- email an hour later. It starts with accounts made from now on. Its email is kept in content.journey_emails like the
-- others. Plan: norave-workspace/08-strategy/tech/SHOPPER-GAPS-PLAN.md.

-- +goose Up
ALTER TABLE content.journeys DROP CONSTRAINT journeys_kind_check;
ALTER TABLE content.journeys ADD CONSTRAINT journeys_kind_check
  CHECK (kind IN ('batch_opening', 'back_in_size', 'back_in_stock', 'saved_less', 'birthday', 'welcome', 'checkout_left', 'win_back', 'review_request'));
INSERT INTO content.journeys (kind, is_on, on_since, wait_hours) VALUES ('welcome', true, now(), 1);

-- +goose Down
DELETE FROM content.journey_emails WHERE kind = 'welcome';
DELETE FROM content.journeys WHERE kind = 'welcome';
ALTER TABLE content.journeys DROP CONSTRAINT journeys_kind_check;
ALTER TABLE content.journeys ADD CONSTRAINT journeys_kind_check
  CHECK (kind IN ('batch_opening', 'back_in_size', 'back_in_stock', 'saved_less', 'birthday', 'checkout_left', 'win_back', 'review_request'));
