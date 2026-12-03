// Package returns turns a month's GST papers into what GSTR-1 and GSTR-3B ask for (13c-6), so the return is copied
// from Mission Control, not worked out by hand. It only reads: issued invoices by their invoice date, and the receipt
// and refund vouchers the store numbered (13c-4). Test orders never take a number, so they never appear.
//
// Sources for the rules (checked 2 Dec 2026): GSTR-1 Table 5 B2C large is another state and an invoice over
// ₹1,00,000 since 1 Aug 2024 (Notification 12/2024-CT); Table 12 HSN is split into B2B and B2C since the May 2025
// period; Table 13 counts invoices, receipt vouchers and refund vouchers by series. Advances for goods carry no GST
// (Notification 66/2017-CT), so Table 11 stays empty.
//
// Credit notes (13b-3d) count in the month of the note, not of its invoice: Table 9B lists each one against a
// registered buyer (CDNR) or against a B2C large invoice (CDNUR); one against a B2C small invoice is netted in Table 7,
// and Tables 8 and 12 and GSTR-3B 3.1 and 3.2 are reported net of them.
package returns

import (
	"sort"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// B2CLLimitPaise is the invoice value above which a sale to an unregistered buyer in another state is reported
// invoice by invoice (Table 5), ₹1,00,000.
const B2CLLimitPaise int64 = 100_000_00

// Line is one line of an issued invoice, with its invoice.
type Line struct {
	Number       string
	Date         time.Time
	Buyer        string
	GSTIN        string
	POS          string // place of supply, the state code
	Interstate   bool
	InvoicePaise int64
	HSN          string
	Description  string
	Unit         string
	Quantity     int
	RateBP       int
	TaxablePaise int64
	CGSTPaise    int64
	SGSTPaise    int64
	IGSTPaise    int64
	TotalPaise   int64
	// A credit note's line: the note's number, date and value. Empty on an invoice's line.
	Note      string
	NoteDate  time.Time
	NotePaise int64
}

// Series is one numbered series used in the month, for Table 13.
type Series struct {
	Kind      string // invoice, receipt, refund or credit
	First     string
	Last      string
	Total     int
	Cancelled int
}

// Tax is a taxable value with its tax.
type Tax struct {
	TaxablePaise int64 `json:"taxable_paise"`
	IGSTPaise    int64 `json:"igst_paise"`
	CGSTPaise    int64 `json:"cgst_paise"`
	SGSTPaise    int64 `json:"sgst_paise"`
}

// add counts a line in: sign 1 for an invoice's line, -1 for a credit note's.
func (t *Tax) add(l Line, sign int64) {
	t.TaxablePaise += sign * l.TaxablePaise
	t.IGSTPaise += sign * l.IGSTPaise
	t.CGSTPaise += sign * l.CGSTPaise
	t.SGSTPaise += sign * l.SGSTPaise
}

// InvoiceRate is one invoice at one rate: a row of Table 4A (B2B) or Table 5 (B2C large).
type InvoiceRate struct {
	GSTIN        string `json:"gstin,omitempty"`
	Buyer        string `json:"buyer,omitempty"`
	Number       string `json:"number"`
	Date         string `json:"date"`
	InvoicePaise int64  `json:"invoice_paise"`
	POS          string `json:"place_of_supply"`
	PlaceName    string `json:"place_name"`
	RateBP       int    `json:"rate_bp"`
	Tax
}

// NoteRate is one credit note at one rate: a row of Table 9B, CDNR (registered buyer) or CDNUR (B2C large).
type NoteRate struct {
	GSTIN       string `json:"gstin,omitempty"`
	Buyer       string `json:"buyer,omitempty"`
	Number      string `json:"number"`
	Date        string `json:"date"`
	Invoice     string `json:"invoice"`
	InvoiceDate string `json:"invoice_date"`
	NotePaise   int64  `json:"note_paise"`
	POS         string `json:"place_of_supply"`
	PlaceName   string `json:"place_name"`
	RateBP      int    `json:"rate_bp"`
	Tax
}

// StateRate is a total for one place of supply and rate: Table 7 (B2C small).
type StateRate struct {
	POS       string `json:"place_of_supply"`
	PlaceName string `json:"place_name"`
	RateBP    int    `json:"rate_bp"`
	Tax
}

// HSNRow is one row of Table 12.
type HSNRow struct {
	HSN         string `json:"hsn"`
	Description string `json:"description"`
	Unit        string `json:"unit"`
	Quantity    int    `json:"quantity"`
	RateBP      int    `json:"rate_bp"`
	TotalPaise  int64  `json:"total_paise"`
	Tax
}

// NilRow is a Table 8 total of nil rated sales, by where they went and to whom.
type NilRow struct {
	Kind  string `json:"kind"`
	Paise int64  `json:"paise"`
}

// DocRow is one row of Table 13.
type DocRow struct {
	Nature    string `json:"nature"`
	From      string `json:"from"`
	To        string `json:"to"`
	Total     int    `json:"total"`
	Cancelled int    `json:"cancelled"`
}

// StateTax is a GSTR-3B Table 3.2 row: sales to unregistered buyers in one other state.
type StateTax struct {
	POS          string `json:"place_of_supply"`
	PlaceName    string `json:"place_name"`
	TaxablePaise int64  `json:"taxable_paise"`
	IGSTPaise    int64  `json:"igst_paise"`
}

// Summary3B is what GSTR-3B asks for from sales.
type Summary3B struct {
	Taxable    Tax        `json:"taxable"`      // 3.1(a) outward taxable supplies
	NilPaise   int64      `json:"nil_paise"`    // 3.1(c) nil rated
	Interstate []StateTax `json:"unregistered"` // 3.2 to unregistered buyers in other states
}

// Report is one month's return.
type Report struct {
	Month    string        `json:"month"`
	Invoices int           `json:"invoices"`
	Total    Tax           `json:"total"`
	Notes    int           `json:"credit_notes"`
	Credited Tax           `json:"credited"`
	B2B      []InvoiceRate `json:"b2b"`
	B2CL     []InvoiceRate `json:"b2cl"`
	CDNR     []NoteRate    `json:"cdnr"`
	CDNUR    []NoteRate    `json:"cdnur"`
	B2CS     []StateRate   `json:"b2cs"`
	Nil      []NilRow      `json:"nil"`
	HSNB2B   []HSNRow      `json:"hsn_b2b"`
	HSNB2C   []HSNRow      `json:"hsn_b2c"`
	Docs     []DocRow      `json:"docs"`
	GSTR3B   Summary3B     `json:"gstr3b"`
}

// Nil rated kinds, as Table 8 names them.
const (
	NilInterRegistered   = "Inter-State supplies to registered persons"
	NilIntraRegistered   = "Intra-State supplies to registered persons"
	NilInterUnregistered = "Inter-State supplies to unregistered persons"
	NilIntraUnregistered = "Intra-State supplies to unregistered persons"
)

// Natures of document, as Table 13 names them.
var natures = map[string]string{"invoice": "Invoices for outward supply", "receipt": "Receipt voucher", "refund": "Refund voucher",
	"credit": "Credit Note"}

// Build sorts the month's lines, credit note lines and series into the tables. lines are in series order, one
// invoice's lines together; credits are the lines of the invoices credited by the month's notes, Note set.
func Build(month string, lines, credits []Line, series []Series) Report {
	r := Report{Month: month, B2B: []InvoiceRate{}, B2CL: []InvoiceRate{}, CDNR: []NoteRate{}, CDNUR: []NoteRate{}, B2CS: []StateRate{}, Nil: []NilRow{},
		HSNB2B: []HSNRow{}, HSNB2C: []HSNRow{}, Docs: []DocRow{}, GSTR3B: Summary3B{Interstate: []StateTax{}}}

	type invRate struct {
		number string
		rate   int
	}
	type posRate struct {
		pos  string
		rate int
	}
	// One row per HSN code, rate and unit: the portal takes a row per unit, and pairs and pieces never add up.
	type hsnRate struct {
		hsn  string
		rate int
		unit string
	}
	b2b, b2cl := map[invRate]*InvoiceRate{}, map[invRate]*InvoiceRate{}
	b2cs := map[posRate]*StateRate{}
	hsnB2B, hsnB2C := map[hsnRate]*HSNRow{}, map[hsnRate]*HSNRow{}
	nils := map[string]int64{}
	states := map[string]*StateTax{}
	seen := map[string]bool{}

	invoiceRow := func(m map[invRate]*InvoiceRate, l Line, withBuyer bool) {
		k := invRate{l.Number, l.RateBP}
		row := m[k]
		if row == nil {
			row = &InvoiceRate{Number: l.Number, Date: l.Date.Format(time.DateOnly), InvoicePaise: l.InvoicePaise, POS: l.POS,
				PlaceName: gst.StateName(l.POS), RateBP: l.RateBP}
			if withBuyer {
				row.GSTIN, row.Buyer = l.GSTIN, l.Buyer
			}
			m[k] = row
		}
		row.add(l, 1)
	}
	// A credit note's row shows the note's own value as positive figures; the netting happens in the other tables.
	noteRow := func(m map[invRate]*NoteRate, l Line, withBuyer bool) {
		k := invRate{l.Note, l.RateBP}
		row := m[k]
		if row == nil {
			row = &NoteRate{Number: l.Note, Date: l.NoteDate.Format(time.DateOnly), Invoice: l.Number, InvoiceDate: l.Date.Format(time.DateOnly),
				NotePaise: l.NotePaise, POS: l.POS, PlaceName: gst.StateName(l.POS), RateBP: l.RateBP}
			if withBuyer {
				row.GSTIN, row.Buyer = l.GSTIN, l.Buyer
			}
			m[k] = row
		}
		row.add(l, 1)
	}

	notes := map[string]bool{}
	cdnr, cdnur := map[invRate]*NoteRate{}, map[invRate]*NoteRate{}
	// take counts a line into every table: sign 1 for an invoice's line, -1 for a credit note's.
	take := func(l Line, sign int64) {
		registered := l.GSTIN != ""

		// Table 12 counts every line, nil rated too, under the tab for its buyer, net of credit notes.
		hm := hsnB2C
		if registered {
			hm = hsnB2B
		}
		hk := hsnRate{l.HSN, l.RateBP, l.Unit}
		h := hm[hk]
		if h == nil {
			h = &HSNRow{HSN: l.HSN, Description: l.Description, Unit: l.Unit, RateBP: l.RateBP}
			hm[hk] = h
		}
		h.Quantity += int(sign) * l.Quantity
		h.TotalPaise += sign * l.TotalPaise
		h.add(l, sign)

		if l.RateBP == 0 {
			kind := map[[2]bool]string{{true, true}: NilInterRegistered, {false, true}: NilIntraRegistered,
				{true, false}: NilInterUnregistered, {false, false}: NilIntraUnregistered}[[2]bool{l.Interstate, registered}]
			nils[kind] += sign * l.TaxablePaise
			r.GSTR3B.NilPaise += sign * l.TaxablePaise
			return
		}
		r.GSTR3B.Taxable.add(l, sign)
		switch {
		case registered && sign > 0:
			invoiceRow(b2b, l, true)
		case registered:
			noteRow(cdnr, l, true)
		case l.Interstate && l.InvoicePaise > B2CLLimitPaise && sign > 0:
			invoiceRow(b2cl, l, false)
		case l.Interstate && l.InvoicePaise > B2CLLimitPaise:
			noteRow(cdnur, l, false)
		default:
			k := posRate{l.POS, l.RateBP}
			row := b2cs[k]
			if row == nil {
				row = &StateRate{POS: l.POS, PlaceName: gst.StateName(l.POS), RateBP: l.RateBP}
				b2cs[k] = row
			}
			row.add(l, sign)
		}
		if !registered && l.Interstate {
			st := states[l.POS]
			if st == nil {
				st = &StateTax{POS: l.POS, PlaceName: gst.StateName(l.POS)}
				states[l.POS] = st
			}
			st.TaxablePaise += sign * l.TaxablePaise
			st.IGSTPaise += sign * l.IGSTPaise
		}
	}

	for _, l := range lines {
		if !seen[l.Number] {
			seen[l.Number] = true
			r.Invoices++
		}
		r.Total.add(l, 1)
		take(l, 1)
	}
	for _, l := range credits {
		if !notes[l.Note] {
			notes[l.Note] = true
			r.Notes++
		}
		r.Credited.add(l, 1)
		take(l, -1)
	}

	r.B2B, r.B2CL = invoiceRows(b2b), invoiceRows(b2cl)
	r.CDNR, r.CDNUR = noteRows(cdnr), noteRows(cdnur)
	// A row a credit note nets to nothing (its invoice was in the same month) is left out: the portal takes no empty row.
	for _, v := range b2cs {
		if v.Tax != (Tax{}) {
			r.B2CS = append(r.B2CS, *v)
		}
	}
	sort.Slice(r.B2CS, func(i, j int) bool {
		if r.B2CS[i].POS != r.B2CS[j].POS {
			return r.B2CS[i].POS < r.B2CS[j].POS
		}
		return r.B2CS[i].RateBP < r.B2CS[j].RateBP
	})
	r.HSNB2B, r.HSNB2C = hsnRows(hsnB2B), hsnRows(hsnB2C)
	for _, k := range []string{NilInterRegistered, NilIntraRegistered, NilInterUnregistered, NilIntraUnregistered} {
		if nils[k] != 0 {
			r.Nil = append(r.Nil, NilRow{Kind: k, Paise: nils[k]})
		}
	}
	for _, s := range states {
		if s.TaxablePaise != 0 || s.IGSTPaise != 0 {
			r.GSTR3B.Interstate = append(r.GSTR3B.Interstate, *s)
		}
	}
	sort.Slice(r.GSTR3B.Interstate, func(i, j int) bool { return r.GSTR3B.Interstate[i].POS < r.GSTR3B.Interstate[j].POS })
	for _, s := range series {
		r.Docs = append(r.Docs, DocRow{Nature: natures[s.Kind], From: s.First, To: s.Last, Total: s.Total, Cancelled: s.Cancelled})
	}
	return r
}

func invoiceRows[K comparable](m map[K]*InvoiceRate) []InvoiceRate {
	out := make([]InvoiceRate, 0, len(m))
	for _, v := range m {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Number != out[j].Number {
			return out[i].Number < out[j].Number
		}
		return out[i].RateBP < out[j].RateBP
	})
	return out
}

func noteRows[K comparable](m map[K]*NoteRate) []NoteRate {
	out := make([]NoteRate, 0, len(m))
	for _, v := range m {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Number != out[j].Number {
			return out[i].Number < out[j].Number
		}
		return out[i].RateBP < out[j].RateBP
	})
	return out
}

func hsnRows[K comparable](m map[K]*HSNRow) []HSNRow {
	out := make([]HSNRow, 0, len(m))
	for _, v := range m {
		if v.Quantity != 0 || v.TotalPaise != 0 || v.Tax != (Tax{}) {
			out = append(out, *v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].HSN != out[j].HSN {
			return out[i].HSN < out[j].HSN
		}
		if out[i].RateBP != out[j].RateBP {
			return out[i].RateBP < out[j].RateBP
		}
		return out[i].Unit < out[j].Unit
	})
	return out
}
