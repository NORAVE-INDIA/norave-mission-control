package amazon

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// skuShape is what Seller Central allows in a SKU, the same rule as the database check.
var skuShape = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,40}$`)

// SetAmazonSKU sets the Amazon SKU of a size, or clears it ("") so ours is used. Same as ours also clears it.
func (s *Service) SetAmazonSKU(ctx context.Context, actor Actor, variantID, value string) error {
	value = strings.TrimSpace(value)
	if value != "" && !skuShape.MatchString(value) {
		return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the highlighted fields.",
			Fields: map[string]string{"amazon_sku": "Use up to 40 letters, numbers, dots, dashes, slashes or underscores."}}
	}
	if !auth.IsUUID(variantID) {
		return notFound("size")
	}
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		v, err := q.LockVariantForAmazonSKU(ctx, variantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("size")
		}
		if err != nil {
			return err
		}
		var next *string
		if value != "" && value != v.Sku {
			next = &value
		}
		if equal(v.AmazonSku, next) {
			return nil
		}
		if err := q.SetVariantAmazonSKU(ctx, dbq.SetVariantAmazonSKUParams{ID: v.ID, AmazonSku: next}); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" {
				return &httpapi.Problem{Status: http.StatusConflict, Code: "AMAZON_SKU_TAKEN", Message: "Another size already uses this Amazon SKU.",
					Fields: map[string]string{"amazon_sku": "Another size already uses this Amazon SKU."}}
			}
			return err
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionVariantAmazonSKU,
			Entity: audit.EntityVariant, EntityID: v.ID,
			Before: map[string]any{"name": v.ProductName, "sku": v.Sku, "amazon_sku": v.AmazonSku},
			After:  map[string]any{"name": v.ProductName, "sku": v.Sku, "amazon_sku": next}})
	})
}

func equal(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
