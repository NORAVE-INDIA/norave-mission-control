-- Phase 14a (7 Dec 2026): records the app never deletes lose the right to be deleted by the app's login, so a bug or
-- a misused session cannot wipe them: redeem codes and their batch codes (never deleted, Phase 7 decision) and the AI
-- bots. The app's queries never delete from these; tests clean up as the migrator. Plan:
-- norave-workspace/08-strategy/tech/PHASE-14-HARDENING-PLAN.md.

-- +goose Up
REVOKE DELETE, TRUNCATE ON catalog.discount_codes, catalog.discount_batch_codes, admin.ai_bots FROM mc_api;

-- +goose Down
GRANT DELETE ON catalog.discount_codes, catalog.discount_batch_codes, admin.ai_bots TO mc_api;
