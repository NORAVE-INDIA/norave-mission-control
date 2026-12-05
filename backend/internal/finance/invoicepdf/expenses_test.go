package invoicepdf

import (
	"bytes"
	"fmt"
	"os"
	"testing"
	"time"
)

func sampleReport(n int) ExpenseReport {
	r := ExpenseReport{Brand: "NORAVÉ", Month: "December 2026", MadeAt: time.Date(2026, 12, 5, 7, 0, 0, 0, ist), MadeBy: "Simran Dhindsa",
		Categories: []ReportCategory{{"Stock purchase", 600000, 1}, {"Software and tools", 344900, 2}, {"Food and refreshments", 120000, 1}},
		Shares:     []ReportShare{{"Simran Dhindsa", 374966}, {"Harman Dhindsa", 374967}, {"Akashdeep Singh", 374967}}}
	for i := range n {
		row := ReportRow{Day: fmt.Sprintf("%d Dec", i%28+1), PaidTo: "Agra Leather Works", Category: "Stock purchase", PaidBy: "The company", TotalPaise: 295000}
		if i%2 == 0 {
			row.WhatFor, row.GSTPaise, row.PaidBy = "Twenty sample belts in tan and black, with a very long note that must be cut short", 45000, "Simran Dhindsa"
		}
		r.Rows = append(r.Rows, row)
		r.TotalPaise += row.TotalPaise
		r.GSTPaise += row.GSTPaise
	}
	return r
}

// A month prints on one page when short and runs on with the lockup when long; an empty month still prints, saying so.
func TestRenderExpenses(t *testing.T) {
	for _, c := range []struct {
		rows, minPages, maxPages int
	}{{6, 1, 1}, {80, 3, 5}, {0, 1, 1}} {
		out, err := RenderExpenses(sampleReport(c.rows))
		if err != nil {
			t.Fatalf("%d rows: %v", c.rows, err)
		}
		if !bytes.HasPrefix(out, []byte("%PDF")) {
			t.Fatalf("%d rows: not a PDF", c.rows)
		}
		if n := pages(out); n < c.minPages || n > c.maxPages {
			t.Errorf("%d rows: %d pages, want %d to %d", c.rows, n, c.minPages, c.maxPages)
		}
		// Local look only: NORAVE_PDF_OUT=/some/dir writes the samples to open.
		if dir := os.Getenv("NORAVE_PDF_OUT"); dir != "" {
			_ = os.WriteFile(fmt.Sprintf("%s/expenses-%d.pdf", dir, c.rows), out, 0o600)
		}
	}
}

// Figures are never shortened: a large GST or amount prints in full, smaller if it must.
func TestRenderExpensesBigFigures(t *testing.T) {
	r := sampleReport(1)
	r.Rows[0].GSTPaise, r.Rows[0].TotalPaise = 1234567_89, 99_99_99_999_99
	r.TotalPaise, r.GSTPaise = r.Rows[0].TotalPaise, r.Rows[0].GSTPaise
	out, err := RenderExpenses(r)
	if err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("NORAVE_PDF_OUT"); dir != "" {
		_ = os.WriteFile(dir+"/expenses-big.pdf", out, 0o600)
	}
	// The largest figures an expense can hold (₹100 crore, its GST at most 28% of that) fit their columns, 6pt or larger.
	p, err := reportPage(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		col  int
		font string
		size float64
		s    string
	}{{4, sans, 8, "₹28,00,00,000.00"}, {5, sans, 8, "₹1,00,00,00,000.00"}, {5, sansBold, 9, "₹1,00,00,00,000.00"}} {
		s := c.s
		size := p.figureSize(c.font, c.size, s, cellW(c.col))
		if w, _ := p.pdf.MeasureTextWidth(s); w > cellW(c.col) || size < 6 {
			t.Errorf("column %d: %s is %.1f wide at %.1f, room %.1f", c.col, s, w, size, cellW(c.col))
		}
	}
}
