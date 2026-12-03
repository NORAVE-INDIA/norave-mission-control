package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const (
	barcodeCodeIndex   = "barcodes_code_key"
	barcodeActiveIndex = "barcodes_one_active"
	// In-house numbers come from a sequence, so a clash only happens with a typed code that took the same number.
	inHouseTries = 5
)

// BarcodeView is a size's active barcode.
type BarcodeView struct {
	Code  string    `json:"code"`
	Kind  string    `json:"kind"`
	SetAt time.Time `json:"set_at"`
}

// BarcodeLookup is who a code belongs to, for Find and for the reason a code is refused.
type BarcodeLookup struct {
	Code           string     `json:"code"`
	Kind           string     `json:"kind"`
	Status         string     `json:"status"`
	RetiredAt      *time.Time `json:"retired_at"`
	ReplacedBy     string     `json:"replaced_by,omitempty"`
	VariantID      string     `json:"variant_id"`
	SKU            string     `json:"sku"`
	Size           string     `json:"size"`
	Colour         string     `json:"colour"`
	VariantStatus  string     `json:"variant_status"`
	ProductID      string     `json:"product_id"`
	ProductName    string     `json:"product_name"`
	ProductDeleted bool       `json:"product_deleted"`
}

// BarcodeInput is a typed or scanned code, or InHouse for a number Mission Control makes.
type BarcodeInput struct {
	Code    string
	InHouse bool
}

var errNoAssign = problem(http.StatusForbidden, "FORBIDDEN", "Owners, admins, editors and operations add barcodes.")

func sizeName(size, colour string) string {
	if n := strings.TrimSpace(strings.Join([]string{size, colour}, " ")); n != "" {
		return n
	}
	return "Single variant"
}

// LookupBarcode finds the size a code belongs to. Any signed in role may look one up.
func (s *Service) LookupBarcode(ctx context.Context, raw string) (BarcodeLookup, error) {
	code, err := NormalizeBarcode(raw)
	if err != nil {
		return BarcodeLookup{}, unprocessable("BAD_BARCODE", "code", BarcodeMessage(err))
	}
	r, err := s.q.BarcodeOwner(ctx, code)
	if noRows(err) {
		return BarcodeLookup{}, problem(http.StatusNotFound, "NOT_FOUND", "No size has this barcode yet.")
	}
	if err != nil {
		return BarcodeLookup{}, err
	}
	return BarcodeLookup{Code: r.Code, Kind: r.Kind, Status: r.Status, RetiredAt: r.RetiredAt, VariantID: r.VariantID, SKU: r.Sku,
		Size: r.Size, Colour: r.Colour, VariantStatus: r.VariantStatus, ProductID: r.ProductID, ProductName: r.ProductName,
		ProductDeleted: r.ProductDeletedAt != nil, ReplacedBy: r.ReplacedByCode}, nil
}

// GiveBarcode gives a size with none its barcode: one typed or scanned, or a new in-house one. It works on a live
// product too, because a barcode lives outside the published versions. The permission is checked here as well as on
// the route, so every caller (screen or agent) meets the same rule.
func (s *Service) GiveBarcode(ctx context.Context, actor Actor, variantID string, in BarcodeInput) (BarcodeView, error) {
	if !auth.Can(actor.Role, auth.PermBarcodesAssign) {
		return BarcodeView{}, errNoAssign
	}
	if !auth.IsUUID(variantID) {
		return BarcodeView{}, notFound("variant")
	}
	code := ""
	if !in.InHouse {
		c, err := NormalizeBarcode(in.Code)
		if err != nil {
			return BarcodeView{}, unprocessable("BAD_BARCODE", "code", BarcodeMessage(err))
		}
		code = c
	}
	var out BarcodeView
	var sku string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		owner, err := q.VariantProductID(ctx, variantID)
		if noRows(err) {
			return notFound("variant")
		}
		if err != nil {
			return err
		}
		// Product first, then the size: the lock order every product level write uses.
		prod, err := lockProduct(ctx, q, owner)
		if err != nil {
			return err
		}
		v, err := q.LockVariant(ctx, variantID)
		if err != nil {
			return err
		}
		if v.Status != "active" {
			return problem(http.StatusConflict, "VARIANT_ARCHIVED", "This size is archived. Restore it to give it a barcode.")
		}
		sku = v.Sku
		out, err = s.giveOne(ctx, q, actor, prod.Name, v.ID, v.Sku, v.Size, v.Colour, code)
		return err
	})
	if err != nil {
		return BarcodeView{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Barcode given by %s, %s for %s", actor.Name, out.Code, sku), "kind", out.Kind)
	return out, nil
}

// GiveInHouseToMissing gives a new in-house barcode to every active size of a product that has none, in one save.
// It answers how many it gave.
func (s *Service) GiveInHouseToMissing(ctx context.Context, actor Actor, productID string) (int, error) {
	if !auth.Can(actor.Role, auth.PermBarcodesAssign) {
		return 0, errNoAssign
	}
	n := 0
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		prod, err := lockProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		missing, err := q.VariantsWithoutBarcode(ctx, productID)
		if err != nil {
			return err
		}
		for _, m := range missing {
			v, err := q.LockVariant(ctx, m.ID)
			if err != nil {
				return err
			}
			if _, err := s.giveOne(ctx, q, actor, prod.Name, v.ID, v.Sku, v.Size, v.Colour, ""); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if n > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("In-house barcodes given by %s to %d sizes", actor.Name, n), "product_id", productID)
	}
	return n, nil
}

// giveOne saves one barcode inside the caller's transaction, with its audit row. An empty code makes an in-house one.
func (s *Service) giveOne(ctx context.Context, q *dbq.Queries, actor Actor, product, variantID, sku, size, colour, code string) (BarcodeView, error) {
	var by *string
	if actor.ID != "" {
		by = &actor.ID
	}
	for try := 0; ; try++ {
		c := code
		if c == "" {
			seq, err := q.NextInhouseBarcode(ctx)
			if err != nil {
				return BarcodeView{}, err
			}
			if c, err = InHouseBarcode(seq); err != nil {
				return BarcodeView{}, err
			}
		}
		row, err := q.InsertBarcode(ctx, dbq.InsertBarcodeParams{VariantID: variantID, Code: c, Kind: BarcodeKindOf(c), SetBy: by, SetByLabel: actor.Name})
		switch {
		case err == nil:
			out := BarcodeView{Code: row.Code, Kind: row.Kind, SetAt: row.SetAt.UTC()}
			return out, record(ctx, q, actor, audit.ActionBarcodeGiven, audit.EntityVariant, variantID, nil,
				map[string]any{"name": product, "sku": sku, "size": sizeName(size, colour), "barcode": out.Code, "kind": out.Kind})
		case uniqueOn(err, barcodeActiveIndex):
			return BarcodeView{}, problem(http.StatusConflict, "HAS_BARCODE", "This size just got a barcode. Reload to see it.")
		case uniqueOn(err, barcodeCodeIndex) && code == "" && try < inHouseTries:
			continue // the sequence reached a number someone typed; take the next one
		case uniqueOn(err, barcodeCodeIndex):
			return BarcodeView{}, s.takenProblem(ctx, c)
		default:
			return BarcodeView{}, err
		}
	}
}

// takenProblem says which size already holds a code. It reads outside the failed transaction.
func (s *Service) takenProblem(ctx context.Context, code string) error {
	msg := "This barcode is already on another size. Each size needs its own."
	if o, err := s.LookupBarcode(ctx, code); err == nil {
		msg = fmt.Sprintf("This barcode is already on %s, %s. Each size needs its own.", o.ProductName, sizeName(o.Size, o.Colour))
		if o.Status == "retired" {
			msg = fmt.Sprintf("This barcode was used before, on %s, %s. A barcode is never given twice.", o.ProductName, sizeName(o.Size, o.Colour))
		}
	} else if !errors.Is(err, context.Canceled) {
		slog.WarnContext(ctx, "Could not say which size holds a barcode", "error", err)
	}
	return unprocessable("BARCODE_TAKEN", "code", msg)
}
