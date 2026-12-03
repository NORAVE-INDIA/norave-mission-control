package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const (
	barcodeCodeIndex   = "barcodes_code_key"
	barcodeActiveIndex = "barcodes_one_active"
	// In-house numbers come from a sequence, so a clash only happens with a typed code that took the same number.
	inHouseTries = 20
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

// errTaken says a code is already on another size. The words are built after the failed transaction has ended, so the
// look up never waits for a second connection while the first is still held.
type errTaken struct{ code string }

func (e errTaken) Error() string { return "barcode " + e.code + " is taken" }

var errArchivedProduct = problem(http.StatusConflict, "PRODUCT_ARCHIVED", "This product is archived. Unarchive it to give barcodes.")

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
		if prod.Status == "archived" {
			return errArchivedProduct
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
		return BarcodeView{}, s.explain(ctx, err)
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
		if prod.Status == "archived" {
			return errArchivedProduct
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
		return 0, s.explain(ctx, err)
	}
	if n > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("In-house barcodes given by %s to %d sizes", actor.Name, n), "product_id", productID)
	}
	return n, nil
}

// SizeBarcode is one size's code in Scan sizes in order.
type SizeBarcode struct {
	VariantID string `json:"variant_id" validate:"required,uuid"`
	Code      string `json:"code" validate:"required,max=40"`
}

// maxSizesPerSave caps one Scan sizes in order save; a product never has this many sizes.
const maxSizesPerSave = 100

// GiveBarcodes saves the codes scanned in Scan sizes in order (S17a) for sizes of one product, in one save: all of them
// or none. A size that already has a barcode, another product's size, an archived size, the same code twice or a code on
// another size refuses the whole save and names the size, so nothing is ever overwritten. It answers the saved codes in
// the order given.
func (s *Service) GiveBarcodes(ctx context.Context, actor Actor, productID string, sizes []SizeBarcode) ([]BarcodeView, error) {
	if !auth.Can(actor.Role, auth.PermBarcodesAssign) {
		return nil, errNoAssign
	}
	if len(sizes) == 0 || len(sizes) > maxSizesPerSave {
		return nil, unprocessable("BAD_SIZES", "sizes", "Scan at least one size before saving.")
	}
	codes := make([]string, len(sizes))
	seenCode, seenSize := map[string]bool{}, map[string]bool{}
	for i, sz := range sizes {
		c, err := NormalizeBarcode(sz.Code)
		if err != nil {
			return nil, unprocessable("BAD_BARCODE", "code", BarcodeMessage(err))
		}
		if !auth.IsUUID(sz.VariantID) || seenSize[sz.VariantID] {
			return nil, unprocessable("BAD_SIZES", "sizes", "Each size can be scanned once in a save.")
		}
		if seenCode[c] {
			return nil, unprocessable("BARCODE_TWICE", "code", "The same barcode was scanned for two sizes. Each size needs its own.")
		}
		seenCode[c], seenSize[sz.VariantID], codes[i] = true, true, c
	}
	out := make([]BarcodeView, 0, len(sizes))
	failed := "" // the size whose code was refused, named in the answer
	productName := ""
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		// Product first, then its sizes: the lock order every product level write uses.
		prod, err := lockProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		if prod.Status == "archived" {
			return errArchivedProduct
		}
		productName = prod.Name
		for i, sz := range sizes {
			owner, err := q.VariantProductID(ctx, sz.VariantID)
			if noRows(err) || (err == nil && owner != productID) {
				return notFound("variant")
			}
			if err != nil {
				return err
			}
			v, err := q.LockVariant(ctx, sz.VariantID)
			if err != nil {
				return err
			}
			failed = sizeName(v.Size, v.Colour)
			if v.Status != "active" {
				return problem(http.StatusConflict, "VARIANT_ARCHIVED", failed+" is archived. Restore it to give it a barcode.")
			}
			b, err := s.giveOne(ctx, q, actor, prod.Name, v.ID, v.Sku, v.Size, v.Colour, codes[i])
			if err != nil {
				return err
			}
			out = append(out, b)
		}
		return nil
	})
	if err != nil {
		var taken errTaken
		if errors.As(err, &taken) {
			return nil, s.takenProblem(ctx, taken.code, failed)
		}
		var p *httpapi.Problem
		if errors.As(err, &p) && p.Code == "HAS_BARCODE" {
			return nil, problem(http.StatusConflict, "HAS_BARCODE", failed+" already has a barcode. Reload to see it, then scan the rest.")
		}
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Barcodes given by %s to %d sizes of %s", actor.Name, len(out), productName), "product_id", productID)
	return out, nil
}

// giveOne saves one barcode inside the caller's transaction, with its audit row. An empty code makes an in-house one.
func (s *Service) giveOne(ctx context.Context, q *dbq.Queries, actor Actor, product, variantID, sku, size, colour, code string) (BarcodeView, error) {
	var by *string
	if actor.ID != "" {
		by = &actor.ID
	}
	var out BarcodeView
	if code != "" {
		row, err := q.InsertBarcode(ctx, dbq.InsertBarcodeParams{VariantID: variantID, Code: code, Kind: BarcodeKindOf(code), SetBy: by, SetByLabel: actor.Name})
		if err != nil {
			return BarcodeView{}, insertProblem(err, code)
		}
		out = BarcodeView{Code: row.Code, Kind: row.Kind, SetAt: row.SetAt.UTC()}
	} else {
		// The sequence never repeats, but a number someone typed by hand may already hold it: that one is skipped.
		for try := 0; out.Code == ""; try++ {
			if try == inHouseTries {
				return BarcodeView{}, problem(http.StatusConflict, "INHOUSE_BUSY", "No free in-house number was found. Please try again.")
			}
			seq, err := q.NextInhouseBarcode(ctx)
			if isPgCode(err, "2200H") {
				return BarcodeView{}, errInHouseUsedUp
			}
			if err != nil {
				return BarcodeView{}, err
			}
			c, err := InHouseBarcode(seq)
			if err != nil {
				return BarcodeView{}, errInHouseUsedUp
			}
			rows, err := q.InsertInhouseBarcode(ctx, dbq.InsertInhouseBarcodeParams{VariantID: variantID, Code: c, SetBy: by, SetByLabel: actor.Name})
			if err != nil {
				return BarcodeView{}, insertProblem(err, c)
			}
			if len(rows) == 1 {
				out = BarcodeView{Code: rows[0].Code, Kind: rows[0].Kind, SetAt: rows[0].SetAt.UTC()}
			}
		}
	}
	return out, record(ctx, q, actor, audit.ActionBarcodeGiven, audit.EntityVariant, variantID, nil,
		map[string]any{"name": product, "sku": sku, "size": sizeName(size, colour), "barcode": out.Code, "kind": out.Kind})
}

var errInHouseUsedUp = problem(http.StatusConflict, "INHOUSE_USED_UP", "Every in-house number has been given. Add GS1 barcodes instead.")

// insertProblem turns a refused insert into what the person is told.
func insertProblem(err error, code string) error {
	switch {
	case uniqueOn(err, barcodeActiveIndex):
		return problem(http.StatusConflict, "HAS_BARCODE", "This size just got a barcode. Reload to see it.")
	case uniqueOn(err, barcodeCodeIndex):
		return errTaken{code: code}
	default:
		return err
	}
}

func isPgCode(err error, code string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == code
}

// explain gives a taken code its words, once the transaction that found it has ended.
func (s *Service) explain(ctx context.Context, err error) error {
	var taken errTaken
	if errors.As(err, &taken) {
		return s.takenProblem(ctx, taken.code, "")
	}
	return err
}

// takenProblem says which size already holds a code; forSize names the size it was scanned for, when there were many.
// Called only after the failed transaction has ended.
func (s *Service) takenProblem(ctx context.Context, code, forSize string) error {
	msg := "This barcode is already on another size. Each size needs its own."
	if o, err := s.LookupBarcode(ctx, code); err == nil {
		msg = fmt.Sprintf("This barcode is already on %s, %s. Each size needs its own.", o.ProductName, sizeName(o.Size, o.Colour))
		if o.Status == "retired" {
			msg = fmt.Sprintf("This barcode was used before, on %s, %s. A barcode is never given twice.", o.ProductName, sizeName(o.Size, o.Colour))
		}
	} else if !errors.Is(err, context.Canceled) {
		slog.WarnContext(ctx, "Could not say which size holds a barcode", "error", err)
	}
	if forSize != "" {
		msg = forSize + ": " + msg
	}
	return unprocessable("BARCODE_TAKEN", "code", msg)
}
