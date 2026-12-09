-- A campaign's discount (Phase 15, step 15h, 9 Dec 2026): one redeem code picked from Discounts, never made here. Its
-- emails' buttons and its links carry it (?code=), so a tap puts the code in the shopper's bag; a code switched off or
-- ended stays named on the campaign and its emails then go without it. Codes are never deleted, so the link holds.
-- Plan: norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.13.

-- +goose Up
ALTER TABLE content.campaigns ADD COLUMN discount_id uuid REFERENCES catalog.discount_codes (id) ON DELETE RESTRICT;

-- +goose Down
ALTER TABLE content.campaigns DROP COLUMN discount_id;
