package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The Barcodes page (Phase 1): every size and its code, filled in bulk, imported from a GS1 sheet, and a code changed
// only by an owner or admin with a fresh confirmation, a reason and the last 4 digits of the old code.

// BarcodeRow is one size on the Barcodes page, or one retired code under Replaced.
type BarcodeRow struct {
	VariantID   string     `json:"variant_id"`
	ProductID   string     `json:"product_id"`
	ProductName string     `json:"product_name"`
	SKU         string     `json:"sku"`
	Size        string     `json:"size"`
	Code        string     `json:"code"`
	Kind        string     `json:"kind"`
	SetAt       *time.Time `json:"set_at"`
	SetBy       string     `json:"set_by"`
	RetiredAt   *time.Time `json:"retired_at,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	ReplacedBy  string     `json:"replaced_by,omitempty"`
}

// BarcodeCounts are the numbers on the page's tabs.
type BarcodeCounts struct {
	None     int `json:"none"`
	InHouse  int `json:"inhouse"`
	GS1      int `json:"gs1"`
	Replaced int `json:"replaced"`
}

// BarcodePage is one page of the list with the tab counts.
type BarcodePage struct {
	Items  []BarcodeRow  `json:"items"`
	Total  int           `json:"total"`
	Counts BarcodeCounts `json:"counts"`
}

// BarcodeFilter is the list's address: which tab, a search and the page.
type BarcodeFilter struct {
	Tab  string // "", none, inhouse, gs1, replaced
	Q    string
	Page int
	Size int
}

var barcodeTabs = map[string]bool{"": true, "none": true, "inhouse": true, "gs1": true, "replaced": true}

// ListBarcodes answers one page of the Barcodes page. Anyone who sees products may.
func (s *Service) ListBarcodes(ctx context.Context, f BarcodeFilter) (BarcodePage, error) {
	if !barcodeTabs[f.Tab] {
		return BarcodePage{}, unprocessable("BAD_TAB", "tab", "Choose No barcode, In-house, GS1 or Replaced.")
	}
	q := dbq.New(s.db)
	pattern := likeEscape(strings.TrimSpace(f.Q))
	lim, off := int32(f.Size), int32((f.Page-1)*f.Size) //nolint:gosec // page and size are bounded by pageParams
	out := BarcodePage{Items: []BarcodeRow{}}
	if f.Tab == "replaced" {
		rows, err := q.ListRetiredBarcodes(ctx, dbq.ListRetiredBarcodesParams{Pattern: pattern, Lim: lim, Off: off})
		if err != nil {
			return BarcodePage{}, err
		}
		for _, r := range rows {
			out.Items = append(out.Items, BarcodeRow{VariantID: r.VariantID, ProductID: r.ProductID, ProductName: r.ProductName, SKU: r.Sku,
				Size: sizeName(r.Size, r.Colour), Code: r.Code, Kind: r.Kind, RetiredAt: r.RetiredAt, Reason: r.Reason, ReplacedBy: r.ReplacedBy})
			out.Total = int(r.Total)
		}
	} else {
		rows, err := q.ListBarcodeSizes(ctx, dbq.ListBarcodeSizesParams{Kind: f.Tab, Pattern: pattern, Lim: lim, Off: off})
		if err != nil {
			return BarcodePage{}, err
		}
		for _, r := range rows {
			out.Items = append(out.Items, BarcodeRow{VariantID: r.VariantID, ProductID: r.ProductID, ProductName: r.ProductName, SKU: r.Sku,
				Size: sizeName(r.Size, r.Colour), Code: r.Code, Kind: r.Kind, SetAt: r.SetAt, SetBy: r.SetBy})
			out.Total = int(r.Total)
		}
	}
	c, err := q.BarcodeCounts(ctx)
	if err != nil {
		return BarcodePage{}, err
	}
	out.Counts = BarcodeCounts{None: int(c.None), InHouse: int(c.Inhouse), GS1: int(c.Gs1), Replaced: int(c.Retired)}
	return out, nil
}

// GiveInHouseToAll gives an in-house code to every active size that has none, product by product (each product all or
// none, as on its own page). Archived products are left out. It answers how many sizes got one.
func (s *Service) GiveInHouseToAll(ctx context.Context, actor Actor) (int, error) {
	if !auth.Can(actor.Role, auth.PermBarcodesAssign) {
		return 0, errNoAssign
	}
	ids, err := dbq.New(s.db).ProductsMissingBarcodes(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, id := range ids {
		n, err := s.GiveInHouseToMissing(ctx, actor, id)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

// ImportLine is one line of a GS1 sheet: a size's SKU and the code printed for it.
type ImportLine struct {
	SKU  string `json:"sku" validate:"max=80"`
	Code string `json:"code" validate:"max=40"`
}

// ImportCheck is what one line would do, or why it cannot.
type ImportCheck struct {
	Line        int    `json:"line"`
	SKU         string `json:"sku"`
	Code        string `json:"code"`
	ProductName string `json:"product_name"`
	Size        string `json:"size"`
	Problem     string `json:"problem"`
}

// ImportResult is every line checked, and how many were saved (0 on a check, or when any line has a problem).
type ImportResult struct {
	Lines []ImportCheck `json:"lines"`
	Saved int           `json:"saved"`
}

// maxImportLines keeps one sheet to one save the person can still read through.
const maxImportLines = 1000

// ImportBarcodes checks every line of a GS1 sheet and, when save is true and every line is good, gives all the codes in
// one save. Nothing is saved while any line has a problem, so a sheet is never half imported.
func (s *Service) ImportBarcodes(ctx context.Context, actor Actor, lines []ImportLine, save bool) (ImportResult, error) {
	if !auth.Can(actor.Role, auth.PermBarcodesAssign) {
		return ImportResult{}, errNoAssign
	}
	if len(lines) == 0 || len(lines) > maxImportLines {
		return ImportResult{}, unprocessable("BAD_SHEET", "lines", fmt.Sprintf("A sheet needs 1 to %d lines.", maxImportLines))
	}
	out := ImportResult{Lines: make([]ImportCheck, len(lines))}
	ids := make([]string, len(lines))
	q := dbq.New(s.db)
	seenSKU, seenCode := map[string]int{}, map[string]int{}
	bad := 0
	for i, l := range lines {
		c := ImportCheck{Line: i + 1, SKU: strings.TrimSpace(l.SKU)}
		c.Problem, ids[i] = checkImportLine(ctx, q, &c, l.Code, seenSKU, seenCode)
		if c.Problem != "" {
			bad++
		}
		out.Lines[i] = c
	}
	if !save || bad > 0 {
		return out, nil
	}
	err := s.inTx(ctx, func(tx *dbq.Queries) error {
		for i, l := range out.Lines {
			owner, err := tx.VariantProductID(ctx, ids[i])
			if err != nil {
				return err
			}
			prod, err := lockProduct(ctx, tx, owner)
			if err != nil {
				return err
			}
			v, err := tx.LockVariant(ctx, ids[i])
			if err != nil {
				return err
			}
			if _, err := s.giveOne(ctx, tx, actor, prod.Name, v.ID, v.Sku, v.Size, v.Colour, l.Code); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ImportResult{}, s.explain(ctx, err)
	}
	out.Saved = len(out.Lines)
	slog.InfoContext(ctx, fmt.Sprintf("GS1 barcodes imported by %s for %d sizes", actor.Name, out.Saved))
	return out, nil
}

// checkImportLine fills in what a line's SKU names and answers the line's problem ("" when it is good) with its size.
func checkImportLine(ctx context.Context, q *dbq.Queries, c *ImportCheck, raw string, seenSKU, seenCode map[string]int) (string, string) {
	if c.SKU == "" {
		return "This line has no SKU.", ""
	}
	code, err := NormalizeBarcode(raw)
	if err != nil {
		return BarcodeMessage(err), ""
	}
	c.Code = code
	if BarcodeKindOf(code) == BarcodeInHouse {
		return "Numbers starting with 2 are for use inside a business, not GS1 codes.", ""
	}
	key := strings.ToUpper(c.SKU)
	if j, ok := seenSKU[key]; ok {
		return fmt.Sprintf("This SKU is also on line %d.", j), ""
	}
	if j, ok := seenCode[code]; ok {
		return fmt.Sprintf("This barcode is also on line %d.", j), ""
	}
	seenSKU[key], seenCode[code] = c.Line, c.Line
	v, err := q.VariantBySKU(ctx, c.SKU)
	if noRows(err) {
		return "No size has this SKU.", ""
	}
	if err != nil {
		return "This line could not be checked. Please try again.", ""
	}
	c.ProductName, c.Size = v.ProductName, sizeName(v.Size, v.Colour)
	switch {
	case v.ProductDeleted:
		return "This product is in the trash.", ""
	case v.ProductStatus == "archived" || v.Status != "active":
		return "This size is archived. Restore it to give it a barcode.", ""
	case v.Code == code:
		return "This size already has this barcode.", ""
	case v.Code != "":
		return "This size already has a barcode. An owner or admin can replace it.", ""
	}
	if used, err := q.BarcodeCodeUsed(ctx, code); err != nil {
		return "This line could not be checked. Please try again.", ""
	} else if used {
		return "This barcode is already on another size, or was used before.", ""
	}
	return "", v.ID
}

// BarcodeChange replaces a size's code with a new one (Code, or InHouse), or retires it (Retire) and leaves the size
// with none. Reason is one of the listed reasons; Note is required for other. Last4 must be the old code's last 4 digits.
type BarcodeChange struct {
	Reason  string `json:"reason" validate:"required,oneof=moved_to_gs1 printed_wrong supplier other"`
	Note    string `json:"note" validate:"max=200"`
	Last4   string `json:"last4" validate:"required,len=4,numeric"`
	Code    string `json:"code" validate:"max=40"`
	InHouse bool   `json:"inhouse"`
	Retire  bool   `json:"retire"`
}

var changeReason = map[string]string{"moved_to_gs1": "Moved to GS1", "printed_wrong": "Label printed wrong", "supplier": "Supplier code", "other": "Other"}

var errNoReplace = problem(http.StatusForbidden, "FORBIDDEN", "Only owners and admins change a barcode once it is set.")

// ChangeBarcode retires a size's active code inside a confirmed change, and gives the new one in the same save. The
// route asks for a fresh confirmation (step up) first; the service checks the permission, the reason and the last 4
// digits, so a wrong row is never changed. The old code keeps scanning as "replaced" and is never given again.
func (s *Service) ChangeBarcode(ctx context.Context, actor Actor, variantID string, in BarcodeChange) (BarcodeView, error) {
	if !auth.Can(actor.Role, auth.PermBarcodesReplace) {
		return BarcodeView{}, errNoReplace
	}
	if !auth.IsUUID(variantID) {
		return BarcodeView{}, notFound("variant")
	}
	reason, err := changeReasonText(in)
	if err != nil {
		return BarcodeView{}, err
	}
	newCode := ""
	if !in.Retire && !in.InHouse {
		c, err := NormalizeBarcode(in.Code)
		if err != nil {
			return BarcodeView{}, unprocessable("BAD_BARCODE", "code", BarcodeMessage(err))
		}
		newCode = c
	}
	var by *string
	if actor.ID != "" {
		by = &actor.ID
	}
	var out BarcodeView
	var old, sku string
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		owner, err := q.VariantProductID(ctx, variantID)
		if noRows(err) {
			return notFound("variant")
		}
		if err != nil {
			return err
		}
		prod, err := lockProduct(ctx, q, owner)
		if err != nil {
			return err
		}
		v, err := q.LockVariant(ctx, variantID)
		if err != nil {
			return err
		}
		sku = v.Sku
		cur, err := q.LockActiveBarcode(ctx, variantID)
		if noRows(err) {
			return problem(http.StatusConflict, "NO_BARCODE", "This size has no barcode to change. Reload the page.")
		}
		if err != nil {
			return err
		}
		if !strings.HasSuffix(cur.Code, in.Last4) {
			return unprocessable("WRONG_DIGITS", "last4", "These are not the last 4 digits of the current barcode.")
		}
		if cur.Code == newCode {
			return unprocessable("SAME_BARCODE", "code", "This is the barcode the size has now.")
		}
		old = cur.Code
		if err := q.AllowBarcodeChange(ctx); err != nil {
			return err
		}
		var next *string
		if !in.Retire {
			id, err := q.NewBarcodeID(ctx)
			if err != nil {
				return err
			}
			next = &id
		}
		if err := q.RetireBarcode(ctx, dbq.RetireBarcodeParams{ID: cur.ID, RetiredBy: by, Reason: reason, ReplacedBy: next}); err != nil {
			return err
		}
		if next != nil {
			if out, err = s.insertReplacement(ctx, q, actor, *next, variantID, newCode); err != nil {
				return err
			}
		}
		action := audit.ActionBarcodeReplaced
		if in.Retire {
			action = audit.ActionBarcodeRetired
		}
		return record(ctx, q, actor, action, audit.EntityVariant, variantID, map[string]any{"barcode": cur.Code, "kind": cur.Kind},
			map[string]any{"name": prod.Name, "sku": v.Sku, "size": sizeName(v.Size, v.Colour), "barcode": out.Code, "kind": out.Kind, "reason": reason})
	})
	if err != nil {
		return BarcodeView{}, s.explain(ctx, err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Barcode of %s changed by %s, %s to %s", sku, actor.Name, old, orNone(out.Code)), "reason", reason)
	return out, nil
}

// changeReasonText is the reason as the audit log and the Replaced tab show it.
func changeReasonText(in BarcodeChange) (string, error) {
	reason := changeReason[in.Reason]
	note := strings.TrimSpace(in.Note)
	if reason == "" {
		return "", unprocessable("BAD_REASON", "reason", "Choose why the barcode changes.")
	}
	if in.Reason == "other" && note == "" {
		return "", unprocessable("BAD_REASON", "note", "Say why the barcode changes.")
	}
	if note != "" {
		reason += ": " + note
	}
	return reason, nil
}

// insertReplacement adds the new code with the id the old one already points at. An empty code makes an in-house one,
// skipping any number someone typed by hand.
func (s *Service) insertReplacement(ctx context.Context, q *dbq.Queries, actor Actor, id, variantID, code string) (BarcodeView, error) {
	var by *string
	if actor.ID != "" {
		by = &actor.ID
	}
	for try := 0; code == ""; try++ {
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
		used, err := q.BarcodeCodeUsed(ctx, c)
		if err != nil {
			return BarcodeView{}, err
		}
		if !used {
			code = c
		}
	}
	row, err := q.InsertBarcodeWithID(ctx, dbq.InsertBarcodeWithIDParams{ID: id, VariantID: variantID, Code: code, Kind: BarcodeKindOf(code), SetBy: by, SetByLabel: actor.Name})
	if err != nil {
		return BarcodeView{}, insertProblem(err, code)
	}
	return BarcodeView{Code: row.Code, Kind: row.Kind, SetAt: row.SetAt.UTC()}, nil
}

func orNone(code string) string {
	if code == "" {
		return "none"
	}
	return code
}

// BarcodeHistoryItem is one code a size has had.
type BarcodeHistoryItem struct {
	Code      string     `json:"code"`
	Kind      string     `json:"kind"`
	Status    string     `json:"status"`
	SetAt     time.Time  `json:"set_at"`
	SetBy     string     `json:"set_by"`
	RetiredAt *time.Time `json:"retired_at"`
	Reason    string     `json:"reason"`
}

// BarcodeHistory is every code a size has had, newest first. Anyone who sees products may read it.
func (s *Service) BarcodeHistory(ctx context.Context, variantID string) ([]BarcodeHistoryItem, error) {
	if !auth.IsUUID(variantID) {
		return nil, notFound("variant")
	}
	rows, err := dbq.New(s.db).BarcodeHistory(ctx, variantID)
	if err != nil {
		return nil, err
	}
	out := make([]BarcodeHistoryItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, BarcodeHistoryItem{Code: r.Code, Kind: r.Kind, Status: r.Status, SetAt: r.SetAt.UTC(), SetBy: r.SetByLabel, RetiredAt: r.RetiredAt, Reason: r.Reason})
	}
	return out, nil
}
