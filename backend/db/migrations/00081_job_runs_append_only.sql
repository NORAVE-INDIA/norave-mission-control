-- Job runs are a log (Phase 13, step 13a1 review, 6 Dec 2026): written once by the worker, read by System, removed
-- after 60 days by the daily purge, never changed.

-- +goose Up
REVOKE UPDATE, TRUNCATE ON admin.job_runs FROM mc_api;

-- +goose Down
GRANT UPDATE, TRUNCATE ON admin.job_runs TO mc_api;
