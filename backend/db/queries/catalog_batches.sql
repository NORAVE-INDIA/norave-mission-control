-- Pre-order batches (S8c). Mission Control plans, opens, closes, extends, calls off and receives a batch here.
-- Piece numbers are never written here: only catalog.reserve_batch_pieces (the store, at payment) gives them out.

-- name: NextBatchNumber :one
SELECT (coalesce(max(number), 0) + 1)::int FROM catalog.batches WHERE product_id = $1;

-- name: InsertBatch :one
INSERT INTO catalog.batches (product_id, number, pieces, go_ahead, opens_at, closes_at, dispatch_by, notes, created_by)
VALUES (sqlc.arg(product_id), sqlc.arg(number), sqlc.arg(pieces), sqlc.arg(go_ahead), sqlc.arg(opens_at),
        sqlc.arg(closes_at), sqlc.arg(dispatch_by), sqlc.narg(notes), sqlc.narg(created_by))
RETURNING id;

-- name: UpdatePlannedBatch :execrows
UPDATE catalog.batches
SET pieces = sqlc.arg(pieces), go_ahead = sqlc.arg(go_ahead), opens_at = sqlc.arg(opens_at), closes_at = sqlc.arg(closes_at),
    dispatch_by = sqlc.arg(dispatch_by), notes = sqlc.narg(notes), version = version + 1
WHERE id = sqlc.arg(id) AND state = 'planned' AND version = sqlc.arg(version);

-- name: LockBatch :one
SELECT b.*, p.name AS product_name, p.slug AS product_slug, p.status AS product_status,
       p.deleted_at AS product_deleted_at, p.sell_state AS product_sell_state
FROM catalog.batches b
JOIN catalog.products p ON p.id = b.product_id
WHERE b.id = $1
FOR UPDATE OF b;

-- name: OpenBatch :execrows
UPDATE catalog.batches SET state = 'open', opens_at = now(), opened_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND state = 'planned' AND version = sqlc.arg(version);

-- name: CloseBatch :execrows
UPDATE catalog.batches SET state = 'closed', closed_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND state = 'open' AND version = sqlc.arg(version);

-- name: GoAheadBatch :execrows
UPDATE catalog.batches
SET state = 'being_made', went_ahead_at = now(), closed_at = coalesce(closed_at, now()),
    maker_name = sqlc.arg(maker_name), cost_paise = sqlc.narg(cost_paise), version = version + 1
WHERE id = sqlc.arg(id) AND state IN ('open', 'closed') AND version = sqlc.arg(version);

-- name: ExtendBatch :execrows
UPDATE catalog.batches
SET first_dispatch_by = dispatch_by, dispatch_by = sqlc.arg(dispatch_by), extended_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND state IN ('open', 'closed', 'being_made') AND extended_at IS NULL
  AND version = sqlc.arg(version);

-- name: CallOffBatch :execrows
UPDATE catalog.batches SET state = 'called_off', called_off_at = now(), notes = sqlc.narg(notes), version = version + 1
WHERE id = sqlc.arg(id) AND state IN ('planned', 'open', 'closed', 'being_made') AND version = sqlc.arg(version);

-- name: ArriveBatch :execrows
UPDATE catalog.batches SET state = 'ready', arrived_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND state IN ('closed', 'being_made') AND version = sqlc.arg(version);

-- name: DispatchBatch :execrows
UPDATE catalog.batches SET state = 'dispatched', dispatched_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND state = 'ready' AND version = sqlc.arg(version);

-- name: ReceiveBatchStock :one
SELECT catalog.receive_batch_stock(sqlc.arg(batch_id)::uuid, sqlc.arg(variant_id)::uuid, sqlc.arg(quantity)::int, sqlc.arg(actor)::text)::int;

-- name: SetProductSellState :exec
UPDATE catalog.products SET sell_state = sqlc.arg(sell_state) WHERE id = sqlc.arg(id);

-- name: ListBatches :many
-- One page of batches, the ones still moving first, then the newest. Held numbers are counted live. show narrows it
-- to what a tile above the list counts (catalog.BatchTotals): open, moving (not dispatched or called off) or due
-- (moving, not planned, its dispatch day red_days or fewer IST days from today, as catalog.DispatchClock says).
SELECT b.id, b.product_id, p.name AS product_name, p.slug AS product_slug, b.number, b.pieces, b.go_ahead,
       b.opens_at, b.closes_at, b.dispatch_by, b.first_dispatch_by, b.state, b.version, b.created_at,
       (SELECT count(*) FROM catalog.batch_pieces x WHERE x.batch_id = b.id AND x.state = 'held')::int AS held,
       count(*) OVER ()::bigint AS total_rows
FROM catalog.batches b
JOIN catalog.products p ON p.id = b.product_id
WHERE (sqlc.narg(product_id)::uuid IS NULL OR b.product_id = sqlc.narg(product_id)::uuid)
  AND CASE sqlc.arg(show)::text
        WHEN 'open' THEN b.state = 'open'
        WHEN 'moving' THEN b.state NOT IN ('dispatched', 'called_off')
        WHEN 'due' THEN b.state NOT IN ('planned', 'dispatched', 'called_off')
                        AND b.dispatch_by - sqlc.arg(red_days)::int <= sqlc.arg(today)::date
        ELSE true
      END
ORDER BY (b.state IN ('dispatched', 'called_off')), b.created_at DESC, b.id
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: MovingBatches :many
-- The batches not yet dispatched or called off, for the totals over the list. There are only ever a few.
SELECT b.state, b.opens_at, b.closes_at, b.dispatch_by, b.first_dispatch_by,
       (SELECT count(*) FROM catalog.batch_pieces x WHERE x.batch_id = b.id AND x.state = 'held')::int AS held
FROM catalog.batches b
WHERE b.state NOT IN ('dispatched', 'called_off');

-- name: GetBatch :one
SELECT b.*, p.name AS product_name, p.slug AS product_slug,
       (SELECT count(*) FROM catalog.batch_pieces x WHERE x.batch_id = b.id AND x.state = 'held')::int AS held
FROM catalog.batches b
JOIN catalog.products p ON p.id = b.product_id
WHERE b.id = $1;

-- name: BatchSizes :many
-- The product's sizes with how many numbers each holds in this batch, for the arrival form: every size on sale,
-- and any size taken off sale that still holds numbers, so no reserved piece is ever left out.
SELECT v.id, v.size, v.colour, v.sku,
       (SELECT count(*) FROM catalog.batch_pieces x
         WHERE x.batch_id = sqlc.arg(batch_id) AND x.variant_id = v.id AND x.state = 'held')::int AS held
FROM catalog.variants v
WHERE v.product_id = sqlc.arg(product_id)
  AND (v.status = 'active' OR EXISTS (SELECT 1 FROM catalog.batch_pieces x
                                       WHERE x.batch_id = sqlc.arg(batch_id) AND x.variant_id = v.id AND x.state = 'held'))
ORDER BY v.position, v.size;

-- name: BatchHeldCount :one
SELECT count(*)::int FROM catalog.batch_pieces WHERE batch_id = $1 AND state = 'held';

-- name: OtherOpenBatch :one
-- Whether another batch of the product is open, so calling an older one off leaves the product Pre-order.
SELECT EXISTS (SELECT 1 FROM catalog.batches WHERE product_id = sqlc.arg(product_id) AND state = 'open' AND id <> sqlc.arg(id))::boolean;

-- name: BatchPieceList :many
SELECT x.piece_no, x.variant_id, v.size, v.colour, x.order_id, x.state, x.held_at, x.freed_at
FROM catalog.batch_pieces x
JOIN catalog.variants v ON v.id = x.variant_id
WHERE x.batch_id = $1
ORDER BY x.state, x.piece_no;

-- name: ProductListCount :one
-- Who waits for the product: its Notify me list and its sold out sizes (G3), each person once; everyone, and those not
-- told yet.
SELECT count(DISTINCT customer_id)::int AS people, count(DISTINCT customer_id) FILTER (WHERE told_at IS NULL)::int AS untold
FROM commerce.list_joins
WHERE (list_kind = 'product' AND list_id = sqlc.arg(product_id)::uuid)
   OR (list_kind = 'variant' AND list_id IN (SELECT id FROM catalog.variants WHERE product_id = sqlc.arg(product_id)::uuid));
