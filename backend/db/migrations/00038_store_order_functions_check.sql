-- +goose Up
-- Mission Control moves orders through the store's own order functions (13b-1 dispatch, delivered and tracking,
-- 13b-2 address change and a batch's new date). They come from the store's migrations, so the store is released
-- first. This stops a release that runs in the other order before the new Mission Control goes live, with a plain
-- message, instead of buttons that fail for the team. It reads only the system catalog and changes nothing.
-- +goose StatementBegin
DO $$
DECLARE
    v_missing text;
BEGIN
    SELECT string_agg(f, ', ') INTO v_missing
    FROM unnest(ARRAY['mc_ship_order', 'mc_deliver_order', 'mc_correct_tracking', 'mc_change_address', 'mc_batch_new_date']) AS f
    WHERE NOT EXISTS (SELECT 1 FROM pg_catalog.pg_proc p JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
                      WHERE n.nspname = 'commerce' AND p.proname = f);
    IF v_missing IS NOT NULL THEN
        RAISE EXCEPTION 'The store database is missing %. Release norave-store first, then Mission Control.', v_missing;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
SELECT 1;
