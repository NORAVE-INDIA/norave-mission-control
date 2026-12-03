package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// SizeLabel is what one size's barcode sticker prints (S17c).
type SizeLabel struct {
	Product, Size, Colour, SKU string
	Barcode                    string
	MRPPaise                   int64
}

// LabelPrinter draws stickers as a PDF with the brand as the store shows it. It is handed in from outside (the PDF
// drawing lives with the invoices, which read the catalogue), so this package never imports it.
type LabelPrinter func(ctx context.Context, labels []SizeLabel, sheet string, skip int) ([]byte, error)

// WithLabelPrinter sets how stickers are drawn. Without it a print is refused as not set up.
func (s *Service) WithLabelPrinter(p LabelPrinter) *Service {
	s.labels = p
	return s
}

// LabelCopies is one size and how many of its stickers to print.
type LabelCopies struct {
	VariantID string `json:"variant_id" validate:"required,uuid"`
	Copies    int    `json:"copies" validate:"required,min=1,max=500"`
}

// LabelRequest is one print: the sheet ("a4" or "roll"), how many stickers of a used A4 sheet to leave blank, and the
// sizes with their copies.
type LabelRequest struct {
	Sheet string        `json:"sheet" validate:"required,oneof=a4 roll"`
	Skip  int           `json:"skip" validate:"min=0,max=64"`
	Sizes []LabelCopies `json:"sizes" validate:"required,min=1,max=100,dive"`
}

// LabelsPDF is a printed set of stickers and its file name.
type LabelsPDF struct {
	FileName string
	Bytes    []byte
}

// MaxStickersPerPrint keeps one print to about 15 A4 sheets.
const MaxStickersPerPrint = 1000

var errNoPrint = problem(http.StatusForbidden, "FORBIDDEN", "Owners, admins, editors and operations print labels.")

// LabelDoesNotFit is a sticker the printer refused, in words for the team (it names the product and why).
type LabelDoesNotFit struct{ Why string }

func (e *LabelDoesNotFit) Error() string { return e.Why }

// PrintLabels prints barcode stickers for sizes of one product (S17c) and writes each size's print down, with an audit
// sentence, so the Sizes table shows how many labels each has had. Every size must be active, have a barcode and an
// MRP, or nothing prints and the answer names the size. Printing never changes a barcode, stock or a price.
func (s *Service) PrintLabels(ctx context.Context, actor Actor, productID string, req LabelRequest) (LabelsPDF, error) {
	if !auth.Can(actor.Role, auth.PermBarcodesAssign) {
		return LabelsPDF{}, errNoPrint
	}
	if s.labels == nil {
		return LabelsPDF{}, problem(http.StatusServiceUnavailable, "NOT_SET_UP", "Label printing is not set up yet.")
	}
	if req.Sheet != "a4" && req.Sheet != "roll" {
		return LabelsPDF{}, unprocessable("BAD_SHEET", "sheet", "Choose the A4 sheet or the label printer.")
	}
	ids, copies, total := make([]string, 0, len(req.Sizes)), map[string]int{}, 0
	for _, sz := range req.Sizes {
		if !auth.IsUUID(sz.VariantID) || copies[sz.VariantID] > 0 || sz.Copies < 1 || sz.Copies > 500 {
			return LabelsPDF{}, unprocessable("BAD_SIZES", "sizes", "Choose each size once, with 1 to 500 labels.")
		}
		copies[sz.VariantID] = sz.Copies
		ids = append(ids, sz.VariantID)
		total += sz.Copies
	}
	if len(ids) == 0 || total > MaxStickersPerPrint {
		return LabelsPDF{}, unprocessable("TOO_MANY", "sizes", fmt.Sprintf("Print 1 to %d labels at a time.", MaxStickersPerPrint))
	}
	var out LabelsPDF
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		prod, err := lockProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		if prod.DeletedAt != nil {
			return notFound("product")
		}
		rows, err := q.LabelSizes(ctx, dbq.LabelSizesParams{ProductID: productID, VariantIds: ids})
		if err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return notFound("variant")
		}
		var labels []SizeLabel
		for _, r := range rows {
			name := sizeName(r.Size, r.Colour)
			switch {
			case r.Status != "active":
				return problem(http.StatusConflict, "VARIANT_ARCHIVED", name+" is archived. Restore it to print its labels.")
			case r.Barcode == nil:
				return unprocessable("NO_BARCODE", "sizes", name+" has no barcode yet. Give it one first.")
			case r.MrpPaise == nil || *r.MrpPaise <= 0:
				return unprocessable("NO_MRP", "sizes", name+" has no MRP yet. Set its price first, so the label shows it.")
			}
			l := SizeLabel{Product: prod.Name, Size: r.Size, Colour: r.Colour, SKU: r.Sku, Barcode: *r.Barcode, MRPPaise: *r.MrpPaise}
			for range copies[r.ID] {
				labels = append(labels, l)
			}
		}
		pdf, err := s.labels(ctx, labels, req.Sheet, req.Skip)
		var nf *LabelDoesNotFit
		if errors.As(err, &nf) {
			return unprocessable("LABEL_DOES_NOT_FIT", "sizes", nf.Why)
		}
		if err != nil {
			return fmt.Errorf("print labels: %w", err)
		}
		var by *string
		if actor.ID != "" {
			by = &actor.ID
		}
		for _, r := range rows {
			n := copies[r.ID]
			if err := q.InsertLabelPrint(ctx, dbq.InsertLabelPrintParams{VariantID: r.ID, Copies: int32(n), Sheet: req.Sheet, PrintedBy: by, PrintedByLabel: actor.Name}); err != nil { //nolint:gosec // 1 to 500, checked above
				return err
			}
			if err := record(ctx, q, actor, audit.ActionLabelsPrinted, audit.EntityVariant, r.ID, nil, map[string]any{
				"name": prod.Name, "sku": r.Sku, "size": sizeName(r.Size, r.Colour), "barcode": *r.Barcode, "copies": n, "sheet": req.Sheet,
			}); err != nil {
				return err
			}
		}
		out = LabelsPDF{FileName: "Labels-" + strings.TrimSpace(prod.Slug) + ".pdf", Bytes: pdf}
		return nil
	})
	if err != nil {
		return LabelsPDF{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Barcode labels printed by %s, %d for %d sizes", actor.Name, total, len(ids)), "product_id", productID, "sheet", req.Sheet)
	return out, nil
}
