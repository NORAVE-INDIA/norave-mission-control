package catalog

import (
	"context"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// slugSpace is where a kind of web address lives (products or collections): the live rows and the history
// of old addresses. A slug is free when no live row has it and no other row kept it as an old address.
type slugSpace struct {
	lockKey string
	live    func(ctx context.Context, slug string) (string, error)
	history func(ctx context.Context, slug string) (string, error)
}

func productSlugs(q *dbq.Queries) slugSpace {
	return slugSpace{lockKey: "catalog.slug.products", live: q.ProductSlugLive, history: q.ProductSlugHistoryOwner}
}

func collectionSlugs(q *dbq.Queries) slugSpace {
	return slugSpace{lockKey: "catalog.slug.collections", live: q.CollectionSlugLive, history: q.CollectionSlugHistoryOwner}
}

// lock serialises every transaction that creates or changes a slug of this kind, so the checks below cannot
// race. It is held until the transaction ends.
func (sp slugSpace) lock(ctx context.Context, q *dbq.Queries) error {
	return q.LockSlugs(ctx, sp.lockKey)
}

// free reports whether slug can be used by the row self ("" for a new row).
func (sp slugSpace) free(ctx context.Context, slug, self string) (bool, error) {
	id, err := sp.live(ctx, slug)
	if err == nil && id != self {
		return false, nil
	}
	if err != nil && !noRows(err) {
		return false, err
	}
	owner, err := sp.history(ctx, slug)
	if err == nil && owner != self {
		return false, nil
	}
	if err != nil && !noRows(err) {
		return false, err
	}
	return true, nil
}

// unique returns base, or base-2, base-3 and so on, the first one that is free for a new row.
func (sp slugSpace) unique(ctx context.Context, base string) (string, error) {
	for n := 1; n < 10000; n++ {
		candidate := withSuffix(base, n)
		ok, err := sp.free(ctx, candidate, "")
		if err != nil {
			return "", err
		}
		if ok {
			return candidate, nil
		}
	}
	return "", slugTaken()
}
