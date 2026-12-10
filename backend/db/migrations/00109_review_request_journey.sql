-- Asks for a review (Phase 8, step 8d, 10 Dec 2026): a journey that emails a buyer some days after their order is
-- delivered (10 by default, 3 to 30), once per order that has a piece left to review, never while a return is open.
-- It goes on the store's channel reviews (the buyer's reviews_ok yes, store migration 00049). Off until an owner or
-- admin switches it on. Its emails are kept in content.journey_emails by order, like Checkout left behind.
-- Plan: norave-workspace/08-strategy/tech/PHASE-8-REVIEWS-PLAN.md.

-- +goose Up
ALTER TABLE content.journeys DROP CONSTRAINT journeys_kind_check;
ALTER TABLE content.journeys ADD CONSTRAINT journeys_kind_check
  CHECK (kind IN ('batch_opening', 'back_in_size', 'checkout_left', 'win_back', 'review_request'));
INSERT INTO content.journeys (kind, is_on, on_since, wait_hours) VALUES ('review_request', false, NULL, 240);

-- +goose Down
DELETE FROM content.journey_emails WHERE kind = 'review_request';
DELETE FROM content.journeys WHERE kind = 'review_request';
ALTER TABLE content.journeys DROP CONSTRAINT journeys_kind_check;
ALTER TABLE content.journeys ADD CONSTRAINT journeys_kind_check
  CHECK (kind IN ('batch_opening', 'back_in_size', 'checkout_left', 'win_back'));
