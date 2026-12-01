package returns

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"io"
	"testing"
	"time"
)

var day = time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

// line is a 5% line of ₹1,050 (₹1,000 taxable), inside or outside the seller's state.
func line(number, pos, gstin string, inter bool, invoice int64) Line {
	l := Line{Number: number, Date: day, Buyer: "Buyer " + number, GSTIN: gstin, POS: pos, Interstate: inter, InvoicePaise: invoice,
		HSN: "6505", Description: "Hats", Unit: "NOS", Quantity: 1, RateBP: 500, TaxablePaise: 100000, TotalPaise: 105000}
	if inter {
		l.IGSTPaise = 5000
	} else {
		l.CGSTPaise, l.SGSTPaise = 2500, 2500
	}
	return l
}

func TestBuild(t *testing.T) {
	big := line("NRV-4", "27", "", true, 100_000_01) // over ₹1,00,000 to another state: B2C large
	big.TaxablePaise, big.IGSTPaise = 95238096, 4761905
	edge := line("NRV-5", "27", "", true, 100_000_00) // exactly ₹1,00,000 stays in B2C small
	nilLine := line("NRV-6", "03", "", false, 50000)
	nilLine.RateBP, nilLine.CGSTPaise, nilLine.SGSTPaise, nilLine.TaxablePaise = 0, 0, 0, 50000
	lines := []Line{
		line("NRV-1", "03", "", false, 210000), line("NRV-1", "03", "", false, 210000), // two lines, one invoice, one rate
		line("NRV-2", "07", "", true, 105000),
		line("NRV-3", "07", "07AAAAA0000A1Z5", true, 105000),
		big, edge, nilLine,
	}
	series := []Series{{Kind: "invoice", First: "NRV-1", Last: "NRV-7", Total: 7, Cancelled: 1}, {Kind: "receipt", First: "RCT-26-27-00001", Last: "RCT-26-27-00009", Total: 9}}
	r := Build("2026-12", lines, series)

	if r.Invoices != 6 {
		t.Errorf("invoices %d, want 6", r.Invoices)
	}
	if len(r.B2B) != 1 || r.B2B[0].GSTIN != "07AAAAA0000A1Z5" || r.B2B[0].Buyer != "Buyer NRV-3" || r.B2B[0].IGSTPaise != 5000 {
		t.Errorf("b2b %+v", r.B2B)
	}
	if len(r.B2CL) != 1 || r.B2CL[0].Number != "NRV-4" || r.B2CL[0].GSTIN != "" {
		t.Errorf("b2c large is only the invoice over ₹1,00,000: %+v", r.B2CL)
	}
	want := map[string]int64{"03": 200000, "07": 100000, "27": 100000}
	if len(r.B2CS) != 3 {
		t.Fatalf("b2c small %+v", r.B2CS)
	}
	for _, s := range r.B2CS {
		if s.TaxablePaise != want[s.POS] || s.RateBP != 500 {
			t.Errorf("b2c small %s: %+v", s.POS, s)
		}
	}
	if len(r.Nil) != 1 || r.Nil[0].Kind != NilIntraUnregistered || r.Nil[0].Paise != 50000 || r.GSTR3B.NilPaise != 50000 {
		t.Errorf("nil rated %+v %d", r.Nil, r.GSTR3B.NilPaise)
	}
	if len(r.HSNB2B) != 1 || r.HSNB2B[0].Quantity != 1 {
		t.Errorf("hsn b2b %+v", r.HSNB2B)
	}
	if len(r.HSNB2C) != 2 || r.HSNB2C[0].RateBP != 0 || r.HSNB2C[1].Quantity != 5 {
		t.Errorf("hsn b2c, nil rated on its own row: %+v", r.HSNB2C)
	}
	if got := r.GSTR3B.Taxable.TaxablePaise; got != 100000*5+95238096 {
		t.Errorf("3.1(a) taxable %d", got)
	}
	if len(r.GSTR3B.Interstate) != 2 || r.GSTR3B.Interstate[0].POS != "07" || r.GSTR3B.Interstate[0].TaxablePaise != 100000 ||
		r.GSTR3B.Interstate[1].POS != "27" || r.GSTR3B.Interstate[1].TaxablePaise != 100000+95238096 {
		t.Errorf("3.2 counts unregistered buyers in other states only: %+v", r.GSTR3B.Interstate)
	}
	if len(r.Docs) != 2 || r.Docs[0].Nature != "Invoices for outward supply" || r.Docs[0].Cancelled != 1 || r.Docs[1].Nature != "Receipt voucher" {
		t.Errorf("docs %+v", r.Docs)
	}
}

func TestHSNKeepsUnitsApart(t *testing.T) {
	pairs := line("NRV-1", "03", "", false, 105000)
	pairs.Unit, pairs.Quantity = "PRS", 2
	pieces := line("NRV-2", "03", "", false, 105000)
	pieces.Quantity = 3
	r := Build("2026-12", []Line{pairs, pieces}, nil)
	if len(r.HSNB2C) != 2 || r.HSNB2C[0].Unit != "NOS" || r.HSNB2C[0].Quantity != 3 || r.HSNB2C[1].Unit != "PRS" || r.HSNB2C[1].Quantity != 2 {
		t.Errorf("pairs and pieces of one HSN code stay apart: %+v", r.HSNB2C)
	}
}

func TestEmptyMonth(t *testing.T) {
	r := Build("2026-11", nil, nil)
	if r.Invoices != 0 || r.B2B == nil || r.B2CS == nil || r.Docs == nil || r.GSTR3B.Interstate == nil {
		t.Errorf("an empty month answers empty lists, never null: %+v", r)
	}
}

func TestToolFormats(t *testing.T) {
	for _, c := range [][2]string{{Rupees(12345), "123.45"}, {Rupees(5), "0.05"}, {Rupees(0), "0.00"}, {Rate(500), "5"}, {Rate(1800), "18"},
		{text("=HYPERLINK(1)"), "'=HYPERLINK(1)"}, {text("-x"), "'-x"}, {text("Asha"), "Asha"}, {text(""), ""},
		{Place("03"), "03-Punjab"}, {Place("35"), "35-Andaman & Nicobar Islands"}, {toolDate("2026-12-02"), "02-Dec-2026"}} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
}

func TestZip(t *testing.T) {
	r := Build("2026-12", []Line{line("NRV-3", "07", "07AAAAA0000A1Z5", true, 105000)}, nil)
	body, err := Zip(r)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string][][]string{}
	for _, f := range z.File {
		rc, _ := f.Open()
		raw, _ := io.ReadAll(rc)
		_ = rc.Close()
		rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		names[f.Name] = rows
	}
	for _, n := range []string{"b2b.csv", "b2cl.csv", "b2cs.csv", "exemp.csv", "hsn(b2b).csv", "hsn(b2c).csv", "docs.csv"} {
		if len(names[n]) == 0 {
			t.Errorf("%s missing or without its header", n)
		}
	}
	b2b := names["b2b.csv"]
	if len(b2b) != 2 || b2b[1][0] != "07AAAAA0000A1Z5" || b2b[1][3] != "02-Dec-2026" || b2b[1][4] != "1050.00" || b2b[1][5] != "07-Delhi" || b2b[1][10] != "5" || b2b[1][11] != "1000.00" {
		t.Errorf("b2b rows %q", b2b)
	}
	if h := names["hsn(b2b).csv"]; len(h) != 2 || h[1][2] != "NOS-NUMBERS" || h[1][7] != "50.00" {
		t.Errorf("hsn rows %q", h)
	}
}
