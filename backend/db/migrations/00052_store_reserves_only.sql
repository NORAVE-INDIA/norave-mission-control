-- Opening check 2 (S14b, 3 Dec 2026): the store reserves stock and nothing more. Committing a sale, releasing a
-- reservation and freeing a batch's pieces happen only inside the order steps, which run as order_owner, so the
-- store's own role no longer may run them (granted in 00003 and 00031 ahead of checkout, never used by the store).
-- Taken back as their owner, who gave the right: a REVOKE by anyone else would change nothing.

-- +goose Up
SET ROLE stock_owner;
REVOKE EXECUTE ON FUNCTION catalog.commit_stock(uuid, uuid) FROM store_api;
REVOKE EXECUTE ON FUNCTION catalog.release_stock(uuid, uuid) FROM store_api;
REVOKE EXECUTE ON FUNCTION catalog.free_batch_pieces(uuid) FROM store_api;
RESET ROLE;

-- +goose Down
SET ROLE stock_owner;
GRANT EXECUTE ON FUNCTION catalog.commit_stock(uuid, uuid) TO store_api;
GRANT EXECUTE ON FUNCTION catalog.release_stock(uuid, uuid) TO store_api;
GRANT EXECUTE ON FUNCTION catalog.free_batch_pieces(uuid) TO store_api;
RESET ROLE;
