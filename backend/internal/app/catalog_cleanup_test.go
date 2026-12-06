package app_test

import (
	"context"
	"strings"
)

// catalogCleanup removes the catalog rows this run made. Catalog tests name everything with the run prefix
// (products, collections and sub brands start with test-<run>-), so only this run's rows match. SKUs and
// prices go with their products. It runs through the migrator, which may delete what the app role may not.
func (e *env) catalogCleanup() {
	ctx := context.Background()
	like := e.prefix + "%"
	steps := []string{
		`DELETE FROM catalog.entity_drafts WHERE entity_id IN (SELECT id FROM catalog.products WHERE name LIKE $1 UNION SELECT id FROM catalog.collections WHERE name LIKE $1)`,
		`DELETE FROM catalog.publish_versions WHERE entity_id IN (SELECT id FROM catalog.products WHERE name LIKE $1 UNION SELECT id FROM catalog.collections WHERE name LIKE $1)`,
		`DELETE FROM ops.outbox WHERE entity_id IN (SELECT id::text FROM catalog.products WHERE name LIKE $1 UNION SELECT id::text FROM catalog.collections WHERE name LIKE $1)`,
		`DELETE FROM catalog.collection_products WHERE collection_id IN (SELECT id FROM catalog.collections WHERE name LIKE $1)
		   OR product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`,
		`DELETE FROM catalog.collection_slug_history WHERE collection_id IN (SELECT id FROM catalog.collections WHERE name LIKE $1)`,
		`DELETE FROM catalog.collections WHERE name LIKE $1`,
		`DELETE FROM catalog.stock_movements WHERE variant_id IN (SELECT v.id FROM catalog.variants v JOIN catalog.products p ON p.id = v.product_id WHERE p.name LIKE $1)`,
		`DELETE FROM catalog.batch_pieces WHERE batch_id IN (SELECT b.id FROM catalog.batches b JOIN catalog.products p ON p.id = b.product_id WHERE p.name LIKE $1)`,
		`DELETE FROM catalog.batches WHERE product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`,
		`DELETE FROM catalog.stock_reservations WHERE variant_id IN (SELECT v.id FROM catalog.variants v JOIN catalog.products p ON p.id = v.product_id WHERE p.name LIKE $1)`,
		`DELETE FROM catalog.variant_prices WHERE variant_id IN (SELECT v.id FROM catalog.variants v JOIN catalog.products p ON p.id = v.product_id WHERE p.name LIKE $1)`,
		`DELETE FROM finance.variant_costs WHERE variant_id IN (SELECT v.id FROM catalog.variants v JOIN catalog.products p ON p.id = v.product_id WHERE p.name LIKE $1)`,
		`DELETE FROM catalog.product_images WHERE product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`,
		`DELETE FROM catalog.product_looks WHERE product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`,
		`DELETE FROM catalog.product_options WHERE product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`,
		`DELETE FROM catalog.product_slug_history WHERE product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`,
		`DELETE FROM catalog.variants WHERE product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`,
		`DELETE FROM catalog.products WHERE name LIKE $1`,
		`DELETE FROM catalog.sub_brands WHERE name LIKE $1`,
	}
	for _, s := range steps {
		if _, err := e.mig.Exec(ctx, s, like); err != nil {
			e.t.Errorf("catalog cleanup failed (%s): %v", strings.Fields(s)[2], err)
		}
	}
}
