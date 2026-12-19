-- Wear it with (U4) fix, 19 Dec 2026: the picks check on catalog.products calls catalog.no_repeats, and 00114 did not
-- let mc_api run it, so every product create and save failed with "permission denied for function no_repeats". Granted
-- like catalog.ean13_ok (00054), with the search path pinned the same way.

-- +goose Up
ALTER FUNCTION catalog.no_repeats(uuid[]) SET search_path = pg_catalog;
GRANT EXECUTE ON FUNCTION catalog.no_repeats(uuid[]) TO mc_api;

-- +goose Down
REVOKE EXECUTE ON FUNCTION catalog.no_repeats(uuid[]) FROM mc_api;
ALTER FUNCTION catalog.no_repeats(uuid[]) RESET search_path;
