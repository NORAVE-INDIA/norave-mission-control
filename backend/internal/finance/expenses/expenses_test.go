package expenses

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

var testNow = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

func goodInput() Input {
	return Input{ExpenseDate: "2026-12-04", VendorName: " Amazon Web Services ", CategoryID: "11111111-1111-4111-8111-111111111111",
		PaymentMode: "card", PaidBy: "company", TotalPaise: 295000, SplitMode: "shares"}
}

// Phase 9b: what an expense must have, said on its field.
func TestClean(t *testing.T) {
	for name, c := range map[string]struct {
		edit  func(*Input)
		field string
	}{
		"fine":                     {func(*Input) {}, ""},
		"no day":                   {func(in *Input) { in.ExpenseDate = "" }, "expense_date"},
		"a day to come":            {func(in *Input) { in.ExpenseDate = "2026-12-09" }, "expense_date"},
		"no vendor":                {func(in *Input) { in.VendorName = "  " }, "vendor_name"},
		"no category":              {func(in *Input) { in.CategoryID = "" }, "category_id"},
		"a wrong GSTIN":            {func(in *Input) { in.VendorGSTIN = "27AAPFU0939F1ZX" }, "vendor_gstin"},
		"no amount":                {func(in *Input) { in.TotalPaise = 0 }, "total_paise"},
		"paid by no partner":       {func(in *Input) { in.PaidBy = "partner" }, "paid_by_partner"},
		"CGST and IGST":            {func(in *Input) { in.CGSTPaise, in.IGSTPaise = 100, 100 }, "igst_paise"},
		"parts that do not add up": {func(in *Input) { in.TaxablePaise, in.CGSTPaise, in.SGSTPaise = 240000, 22500, 22500 }, "total_paise"},
		"GST with no taxable":      {func(in *Input) { in.CGSTPaise = 5_000_000_000 }, "total_paise"},
		"an unknown state":         {func(in *Input) { in.PlaceOfSupply = "99" }, "place_of_supply"},
		"no split":                 {func(in *Input) { in.SplitMode = "" }, "split_mode"},
	} {
		in := goodInput()
		c.edit(&in)
		out, bad := clean(in, testNow)
		switch {
		case c.field == "" && len(bad) > 0:
			t.Errorf("%s: %v", name, bad)
		case c.field != "" && bad[c.field] == "":
			t.Errorf("%s: no problem on %s (%v)", name, c.field, bad)
		case c.field == "" && out.VendorName != "Amazon Web Services":
			t.Errorf("%s: vendor not trimmed: %q", name, out.VendorName)
		}
	}
	// A bill that rounds by up to ₹1 is fine: ₹2,500 + 9% + 9% is ₹2,950 exactly; ₹2,950.40 paid is within a rupee.
	in := goodInput()
	in.TaxablePaise, in.CGSTPaise, in.SGSTPaise, in.TotalPaise = 250000, 22500, 22500, 295040
	if _, bad := clean(in, testNow); len(bad) > 0 {
		t.Errorf("rounding within ₹1 refused: %v", bad)
	}
}

func TestSplitOf(t *testing.T) {
	ps := []ref{{id: "a", weight: 1}, {id: "b", weight: 1}, {id: "c", weight: 1}}
	got, weights, bad := splitOf(295000, "shares", ps, nil)
	if len(bad) > 0 || !slices.Equal(got, []int64{98334, 98333, 98333}) || !slices.Equal(weights, []int64{1, 1, 1}) {
		t.Errorf("equal shares: %v %v %v", got, weights, bad)
	}
	got, _, bad = splitOf(10000, "percent", ps, []Part{{"a", 5000}, {"b", 5000}, {"c", 0}})
	if len(bad) > 0 || !slices.Equal(got, []int64{5000, 5000, 0}) {
		t.Errorf("percents: %v %v", got, bad)
	}
	got, _, bad = splitOf(10000, "amount", ps, []Part{{"a", 7000}, {"b", 3000}, {"c", 0}})
	if len(bad) > 0 || !slices.Equal(got, []int64{7000, 3000, 0}) {
		t.Errorf("amounts: %v %v", got, bad)
	}
	for name, c := range map[string]struct {
		mode  string
		parts []Part
	}{
		"percents short of 100": {"percent", []Part{{"a", 5000}, {"b", 4000}, {"c", 0}}},
		"amounts short":         {"amount", []Part{{"a", 5000}, {"b", 4000}, {"c", 0}}},
		"a partner left out":    {"amount", []Part{{"a", 5000}, {"b", 5000}}},
		"someone not a partner": {"amount", []Part{{"a", 5000}, {"b", 5000}, {"c", 0}, {"z", 0}}},
		"a partner twice":       {"amount", []Part{{"a", 5000}, {"a", 5000}, {"c", 0}}},
		"an amount below zero":  {"amount", []Part{{"a", 15000}, {"b", -5000}, {"c", 0}}},
		// Two parts at the int64 limit wrap their sum back to the total; each is refused as more than the whole.
		"amounts that wrap":  {"amount", []Part{{"a", 1<<63 - 1}, {"b", 1<<63 - 1}, {"c", 10002}}},
		"percents that wrap": {"percent", []Part{{"a", 1<<63 - 1}, {"b", 1<<63 - 1}, {"c", 10002}}},
	} {
		if _, _, bad := splitOf(10000, c.mode, ps, c.parts); len(bad) == 0 {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestAmountOf(t *testing.T) {
	for q, want := range map[string]int64{"2950": 295000, "₹2,950": 295000, "2,950.50": 295050, "AWS": 0, "": 0, "-5": 0, "NaN": 0, "1e3": 0, "0x10": 0, "2950.505": 0} {
		if got := AmountOf(q); got != want {
			t.Errorf("AmountOf(%q) = %d, want %d", q, got, want)
		}
	}
}

// An expense first split by amounts keeps its proportions when split again by shares, even at ₹2 crore.
func TestAmountWeights(t *testing.T) {
	got := amountWeights([]int64{1_500_000_000, 500_000_000})
	if !slices.Equal(got, []int{75_000_000, 25_000_000}) {
		t.Errorf("weights: %v", got)
	}
	if got := amountWeights([]int64{0, 0}); !slices.Equal(got, []int{0, 0}) {
		t.Errorf("nothing: %v", got)
	}
}

// Typed text never breaks the Markdown month or turns into markup.
func TestMonthMarkdown(t *testing.T) {
	md := string(monthMarkdown(invoicepdf.ExpenseReport{Brand: "NORAVÉ", Month: "December 2026", MadeAt: time.Date(2026, 12, 5, 1, 30, 0, 0, time.UTC),
		MadeBy: "Simran", TotalPaise: 118000, Rows: []invoicepdf.ReportRow{{Day: "4 Dec", PaidTo: "A | B *bold*", WhatFor: "line one\nline two <b>", Category: "Office",
			PaidBy: "The company", TotalPaise: 118000}}}))
	for _, want := range []string{"# NORAVÉ expenses, December 2026\n", "Prepared 5 Dec 2026, 7:00 AM by Simran.", `| A \| B \*bold\* | line one line two &lt;b> |`,
		"| | **Total** | | | | ₹0 | **₹1,180** |"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
	if got := mdCell("Tom & Co https://x.example www.y.example"); got != `Tom &amp; Co https:\/\/x.example www\.y.example` {
		t.Errorf("links and entities: %s", got)
	}
}

// Cells a spreadsheet would run are made plain; the file starts with a byte order mark for Excel.
func TestMonthCSV(t *testing.T) {
	rows := []dbq.ExpenseMonthExportRow{{VendorName: "+cmd", Description: "-2+3", CategoryName: "@SUM(A1)", CreatedByName: "\tTab", PaidBy: "company",
		PaymentMode: "upi", TotalPaise: 123456, CgstPaise: 900, SgstPaise: 900, InputCredit: "eligible"}}
	out, err := monthCSV(rows)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{"\ufeffDate,", ",'+cmd,", ",'@SUM(A1),", ",'-2+3,", ",1234.56,Yes,No GSTIN,", "'\tTab", ",The company,"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
}
