package catalog

import (
	"context"
	"fmt"
	"slices"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// ProductCategory is one category as the product page shows it (E2b): whether the product is in it in the list the
// team sees now, whether it is in it on the store, and so whether that change waits for the category to be published.
type ProductCategory struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`   // draft, active or archived
	In      bool   `json:"in"`       // in the category's list as the team sees it now
	OnStore bool   `json:"on_store"` // in the category on the live store
	Waiting bool   `json:"waiting"`  // in and on_store differ: publishing the category makes it so
}

// ProductCategories lists every category with this product's place in it, in the store's order.
func (s *Service) ProductCategories(ctx context.Context, productID string) ([]ProductCategory, error) {
	if !auth.IsUUID(productID) {
		return nil, notFound("product")
	}
	rows, err := s.q.ProductCategories(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("read product categories: %w", err)
	}
	return productCategories(rows), nil
}

func productCategories(rows []dbq.ProductCategoriesRow) []ProductCategory {
	out := make([]ProductCategory, 0, len(rows))
	for _, r := range rows {
		onStore := r.LiveIn && r.Status == publish.Active
		// A draft category is not on the store at all, so its list waits for its first publish too.
		out = append(out, ProductCategory{ID: r.ID, Name: r.Name, Status: r.Status, In: r.ShownIn, OnStore: onStore, Waiting: r.ShownIn != onStore && r.Status != publish.Archived})
	}
	return out
}

// SetProductCategory puts a product in a category (at the end) or takes it out, from the product's side. It is the
// category's own member change, under the category's lock: a live category keeps it in its working copy until
// someone publishes the category, a draft one takes it at once. Deleted products still listed are left out, as the
// category page does when it saves. Nothing to change records nothing.
func (s *Service) SetProductCategory(ctx context.Context, actor Actor, productID, collectionID string, in bool) ([]ProductCategory, error) {
	if !auth.IsUUID(productID) {
		return nil, notFound("product")
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		col, err := lockEditableCollection(ctx, q, collectionID)
		if err != nil {
			return err
		}
		shown, err := s.shownMembers(ctx, q, col.ID)
		if err != nil {
			return err
		}
		if slices.Contains(shown, productID) == in {
			return nil
		}
		ids := slices.DeleteFunc(slices.Clone(shown), func(id string) bool { return id == productID })
		if in {
			ids = append(ids, productID)
		}
		usable, err := q.UsableProductIDs(ctx, ids)
		if err != nil {
			return err
		}
		// The product itself stays, so setMembers refuses it plainly when it is the one deleted.
		ids = slices.DeleteFunc(ids, func(id string) bool { return id != productID && !slices.Contains(usable, id) })
		if len(ids) > maxCollectionSize {
			return fieldProblem("collection_id", fmt.Sprintf("A category holds at most %d products.", maxCollectionSize))
		}
		return s.setMembers(ctx, q, actor, col, ids)
	})
	if err != nil {
		return nil, err
	}
	return s.ProductCategories(ctx, productID)
}

// shownMembers is a category's member list as the team sees it: the unpublished list when there is one, else the
// one on the store.
func (s *Service) shownMembers(ctx context.Context, q *dbq.Queries, collectionID string) ([]string, error) {
	wc, has, err := s.with(q).loadWorkCopy(ctx, entityCollection, collectionID)
	if err != nil {
		return nil, err
	}
	if ids, ok := wc.strings(keyProductIDs); has && ok {
		return ids, nil
	}
	return q.CollectionProductIDs(ctx, collectionID)
}
