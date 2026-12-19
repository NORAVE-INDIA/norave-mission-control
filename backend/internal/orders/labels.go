package orders

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// PieceLabels prints the box label of every piece in the order (13c-5, Legal Metrology), on A4 or a 4 by 6 inch
// label. Refused in plain words, naming the product and what it lacks, when a product's legal details are not filled
// in, so no box ever gets a label with a blank declaration. Printing is a read: nothing changes.
func (s *Service) PieceLabels(ctx context.Context, id, sheet string) (invoice.PDF, error) {
	if !uuidRe.MatchString(id) {
		return invoice.PDF{}, notFound()
	}
	if sheet != invoicepdf.SheetLabel {
		sheet = invoicepdf.SheetA4
	}
	labels, number, test, err := s.orderLabels(ctx, id)
	if err != nil {
		return invoice.PDF{}, err
	}
	out, err := s.renderLabels(ctx, labels, sheet, test)
	if err != nil {
		return invoice.PDF{}, err
	}
	return invoice.PDF{Number: number, FileName: "Labels-" + number + ".pdf", Bytes: out}, nil
}

// orderLabels is one label for each piece of an order, with its number and whether it is a test order; refused for
// an order not paid (or cancelled), or a product whose legal details are not filled in.
func (s *Service) orderLabels(ctx context.Context, id string) ([]invoicepdf.PieceLabel, string, bool, error) {
	o, err := s.q.OrderGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && o.Number == nil) {
		return nil, "", false, notFound()
	}
	if err != nil {
		return nil, "", false, fmt.Errorf("read order: %w", err)
	}
	if !Labelled[v(o.Status)] {
		return nil, "", false, problem(http.StatusConflict, "NOT_LABELLED", "Piece labels print for paid orders that have not been cancelled.")
	}
	rows, err := s.q.OrderPieceLabels(ctx, id)
	if err != nil {
		return nil, "", false, fmt.Errorf("read order lines: %w", err)
	}
	labels, err := pieceLabels(rows)
	for i := range labels {
		labels[i].Order, labels[i].PieceNo, labels[i].Pieces = v(o.Number), i+1, len(labels)
	}
	return labels, v(o.Number), v(o.IsTest), err
}

// renderLabels prints labels with the brand as the store shows it; test marks a test order's labels.
func (s *Service) renderLabels(ctx context.Context, labels []invoicepdf.PieceLabel, sheet string, test bool) ([]byte, error) {
	brand, err := s.brand(ctx)
	if err != nil {
		return nil, err
	}
	out, err := invoicepdf.RenderLabels(labels, sheet, brand, test)
	var lp *invoicepdf.LabelProblem
	if errors.As(err, &lp) {
		return nil, problem(http.StatusUnprocessableEntity, "LABEL_DOES_NOT_FIT", "Change it in Products first: for "+lp.Product+", "+lp.What+".")
	}
	if err != nil {
		return nil, fmt.Errorf("print piece labels: %w", err)
	}
	return out, nil
}

// Labelled are the statuses whose pieces get box labels and a gift its card, the same as the order page shows the
// buttons for (and the app's paper_link checks).
var Labelled = map[string]bool{"paid": true, "packed": true, "shipped": true, "delivered": true}

// pieceLabels is one label per piece, or what to fill in first.
func pieceLabels(rows []dbq.OrderPieceLabelsRow) ([]invoicepdf.PieceLabel, error) {
	var out []invoicepdf.PieceLabel
	var missing, gone []string
	said := map[string]bool{} // one product on several lines (two sizes) is named once
	for _, r := range rows {
		name := v(r.ProductName)
		if r.ProductID == "" {
			if !said[name] {
				gone = append(gone, name)
			}
			said[name] = true
			continue
		}
		if lack := lacking(r); len(lack) > 0 {
			if !said[name] {
				missing = append(missing, name+" needs "+joinWords(lack))
			}
			said[name] = true
			continue
		}
		l := invoicepdf.PieceLabel{
			Product: name, Size: v(r.Size), Colour: v(r.Colour), SKU: v(r.Sku), Barcode: r.Barcode, MRPPaise: *r.MrpPaise,
			Net: netQuantity(*r.NetQuantityCount, v(r.NetQuantityUnit)), MadeKind: "Manufactured",
			Made: r.MadeOn.Time.Format("Jan 2006"), Country: r.CountryOfOrigin,
			Maker: v(r.MakerName), MakerAddress: v(r.MakerAddress),
			CareName: v(r.CareName), CarePhone: v(r.CarePhone), CareEmail: v(r.CareEmail),
		}
		if v(r.MadeKind) == "import" {
			l.MadeKind = "Imported"
		}
		for i := 0; i < int(v(r.Quantity)); i++ {
			piece := l
			if i < len(r.PieceNos) {
				piece.Piece = pieceText(r.BatchNumber, r.PieceNos[i:i+1])
			}
			out = append(out, piece)
		}
	}
	var why []string
	if len(gone) > 0 {
		why = append(why, joinWords(gone)+" is no longer in the catalogue, so its label cannot be printed.")
	}
	if len(missing) > 0 {
		why = append(why, "Fill in the legal details in Products first: "+strings.Join(missing, "; ")+".")
	}
	if len(why) > 0 {
		return nil, problem(http.StatusUnprocessableEntity, "LABEL_DETAILS_MISSING", strings.Join(why, " "))
	}
	if len(out) == 0 {
		return nil, problem(http.StatusConflict, "NO_PIECES", "This order has no pieces to label.")
	}
	return out, nil
}

// lacking names the legal details a label needs that the product does not have yet.
func lacking(r dbq.OrderPieceLabelsRow) []string {
	blank := func(p *string) bool { return strings.TrimSpace(v(p)) == "" }
	var out []string
	if blank(r.Sku) {
		out = append(out, "a SKU")
	}
	if r.MrpPaise == nil {
		out = append(out, "an MRP")
	}
	if r.NetQuantityCount == nil || blank(r.NetQuantityUnit) {
		out = append(out, "the net quantity")
	}
	if !r.MadeOn.Valid || blank(r.MadeKind) {
		out = append(out, "the month of making")
	}
	if blank(r.MakerName) || blank(r.MakerAddress) {
		out = append(out, "the maker's name and address")
	}
	if blank(r.CareName) || (blank(r.CarePhone) && blank(r.CareEmail)) {
		out = append(out, "consumer care details")
	}
	return out
}

// netQuantity is the declared quantity in words: "1 pair", "2 pieces".
func netQuantity(n int32, unit string) string {
	word := map[string]string{"pair": "pair", "set": "set"}[unit]
	if word == "" {
		word = "piece"
	}
	if n != 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

// joinWords is "a, b and c".
func joinWords(w []string) string {
	if len(w) < 2 {
		return strings.Join(w, "")
	}
	return strings.Join(w[:len(w)-1], ", ") + " and " + w[len(w)-1]
}

// brand is the brand as the store shows it (NORAVÉ), for printed papers; the starter's name when nothing is published yet.
func (s *Service) brand(ctx context.Context) (string, error) {
	published, err := s.q.GetPublishedSite(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("read the brand name: %w", err)
	}
	return site.BrandName(published.Payload), nil
}

// GiftCard prints the card for a gift's box (U7): the brand as the store shows it and the shopper's note, no prices
// and no order number. Refused for an order that is not a gift, has no note, is not paid, or whose note holds a sign
// the card's typeface cannot print (an emoji, or a script such as Punjabi or Japanese), so the card is never printed with an empty box. Printing is a read.
func (s *Service) GiftCard(ctx context.Context, id string) (invoice.PDF, error) {
	if !uuidRe.MatchString(id) {
		return invoice.PDF{}, notFound()
	}
	o, err := s.q.OrderGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && o.Number == nil) {
		return invoice.PDF{}, notFound()
	}
	if err != nil {
		return invoice.PDF{}, fmt.Errorf("read order: %w", err)
	}
	if err := giftCardCan(o.Gift, o.GiftNote, v(o.Status)); err != nil {
		return invoice.PDF{}, err
	}
	brand, err := s.brand(ctx)
	if err != nil {
		return invoice.PDF{}, err
	}
	out, err := invoicepdf.RenderGiftCard(invoicepdf.GiftCard{Brand: brand, Note: o.GiftNote})
	if err != nil {
		return invoice.PDF{}, fmt.Errorf("print gift card: %w", err)
	}
	return invoice.PDF{Number: v(o.Number), FileName: "Gift-card-" + v(o.Number) + ".pdf", Bytes: out}, nil
}

// giftCardCan says why a gift card cannot print, or nil when it can.
func giftCardCan(gift bool, note, status string) error {
	switch {
	case !gift:
		return problem(http.StatusConflict, "NOT_A_GIFT", "This order is not a gift, so it has no card.")
	case strings.TrimSpace(note) == "":
		return problem(http.StatusConflict, "NO_GIFT_NOTE", "This gift came without a note, so there is no card to print.")
	case !Labelled[status]:
		return problem(http.StatusConflict, "NOT_LABELLED", "Gift cards print for paid orders that have not been cancelled.")
	case !notePrintable(note):
		return problem(http.StatusUnprocessableEntity, "NOTE_CANNOT_PRINT", "The card prints English letters and their accents only. This note has an emoji or another script, such as Punjabi. Write this card by hand.")
	}
	return nil
}

// notePrintable says every sign of a gift note is in the card's typeface, so the card never prints an empty box.
func notePrintable(note string) bool {
	return strings.TrimSpace(note) != "" && invoicepdf.CardCanPrint(strings.ReplaceAll(note, "\n", " "), true)
}
