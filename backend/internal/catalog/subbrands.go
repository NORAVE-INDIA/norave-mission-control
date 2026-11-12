package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const subBrandIndex = "sub_brands_name_live_key"

// ListSubBrands returns every sub brand with the number of live products that use it.
func (s *Service) ListSubBrands(ctx context.Context) ([]SubBrand, error) {
	rows, err := s.q.ListSubBrands(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sub brands: %w", err)
	}
	out := make([]SubBrand, 0, len(rows))
	for _, r := range rows {
		out = append(out, SubBrand{ID: r.ID, Name: r.Name, DisplayName: displayName(r.Name), ProductCount: int(r.ProductCount)})
	}
	return out, nil
}

func cleanSubBrandName(raw string) (string, error) {
	name, ok := CleanText(raw, false)
	if !ok || tooLong(name, 40) || len([]rune(name)) < 2 {
		return "", fieldProblem("name", "Enter a name of 2 to 40 characters.")
	}
	return name, nil
}

// CreateSubBrand adds a sub brand such as Wallets, shown as "Wallets by NORAVE".
func (s *Service) CreateSubBrand(ctx context.Context, actor Actor, rawName string) (SubBrand, error) {
	name, err := cleanSubBrandName(rawName)
	if err != nil {
		return SubBrand{}, err
	}
	var out SubBrand
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := q.InsertSubBrand(ctx, name)
		if uniqueOn(err, subBrandIndex) {
			return problem(http.StatusConflict, "NAME_TAKEN", "A sub brand with that name already exists.")
		}
		if err != nil {
			return fmt.Errorf("create sub brand: %w", err)
		}
		out = SubBrand{ID: row.ID, Name: row.Name, DisplayName: displayName(row.Name)}
		return record(ctx, q, actor, audit.ActionSubBrandCreated, audit.EntitySubBrand, row.ID, nil, map[string]any{"name": name})
	})
	if err == nil {
		slog.InfoContext(ctx, fmt.Sprintf("Sub brand added by %s: %s", actor.Name, name))
	}
	return out, err
}

// RenameSubBrand changes a sub brand's name.
func (s *Service) RenameSubBrand(ctx context.Context, actor Actor, id, rawName string) (SubBrand, error) {
	name, err := cleanSubBrandName(rawName)
	if err != nil {
		return SubBrand{}, err
	}
	if !auth.IsUUID(id) {
		return SubBrand{}, notFound("sub brand")
	}
	var out SubBrand
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		cur, err := q.LockSubBrand(ctx, id)
		if noRows(err) {
			return notFound("sub brand")
		}
		if err != nil {
			return err
		}
		err = q.RenameSubBrand(ctx, dbq.RenameSubBrandParams{ID: id, Name: name})
		if uniqueOn(err, subBrandIndex) {
			return problem(http.StatusConflict, "NAME_TAKEN", "A sub brand with that name already exists.")
		}
		if err != nil {
			return err
		}
		out = SubBrand{ID: id, Name: name, DisplayName: displayName(name)}
		return record(ctx, q, actor, audit.ActionSubBrandUpdated, audit.EntitySubBrand, id, map[string]any{"name": cur.Name}, map[string]any{"name": name})
	})
	return out, err
}

// DeleteSubBrand removes a sub brand that no live product uses.
func (s *Service) DeleteSubBrand(ctx context.Context, actor Actor, id string) error {
	if !auth.IsUUID(id) {
		return notFound("sub brand")
	}
	return s.inTx(ctx, func(q *dbq.Queries) error {
		cur, err := q.LockSubBrand(ctx, id)
		if noRows(err) {
			return notFound("sub brand")
		}
		if err != nil {
			return err
		}
		n, err := q.CountProductsUsingSubBrand(ctx, &id)
		if err != nil {
			return err
		}
		if n > 0 {
			return problem(http.StatusConflict, "IN_USE", fmt.Sprintf("%d products use this sub brand.", n))
		}
		if err := q.SoftDeleteSubBrand(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionSubBrandDeleted, audit.EntitySubBrand, id, map[string]any{"name": cur.Name}, nil)
	})
}
