package pnl

import (
	"strings"
	"testing"
	"time"
)

func TestYearAndSpan(t *testing.T) {
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, ist) }
	if Year(at(2027, time.March, 31)) != 2026 || Year(at(2026, time.April, 1)) != 2026 {
		t.Error("the year runs April to March")
	}
	// IST: 31 March, 8 PM UTC is already 1 April in IST.
	if Year(time.Date(2027, time.March, 31, 20, 0, 0, 0, time.UTC)) != 2027 {
		t.Error("the year turns on IST's clock")
	}
	from, to := span(2026, at(2026, time.December, 6))
	if from.Format(time.DateOnly) != "2026-04-01" || to.Format(time.DateOnly) != "2026-12-06" {
		t.Errorf("this year so far: %s to %s", from.Format(time.DateOnly), to.Format(time.DateOnly))
	}
	if _, to := span(2025, at(2026, time.December, 6)); to.Format(time.DateOnly) != "2026-03-31" {
		t.Errorf("last year ends in March: %s", to.Format(time.DateOnly))
	}
}

// A month adds up: sales less credit notes less the pieces is gross; less fees and running costs is profit. A Razorpay
// bill typed as an expense is only a worry when Razorpay's own fees are in that month too.
func TestMonthFinish(t *testing.T) {
	m := Month{SalesPaise: 100000, CreditPaise: 10000, CostPaise: 30000, FeesPaise: 2000, RazorpayBill: true,
		Expenses: []Category{{ID: "a", Name: "Packaging", CostPaise: 5000}, {ID: "b", Name: "Software", CostPaise: 3000}}}
	m.finish()
	if m.NetPaise != 90000 || m.GrossPaise != 60000 || m.RunPaise != 8000 || m.ProfitPaise != 50000 || !m.RazorpayBill {
		t.Errorf("month: %+v", m)
	}
	quiet := Month{RazorpayBill: true}
	quiet.finish()
	if quiet.RazorpayBill {
		t.Error("no Razorpay fees that month: a Razorpay bill counts once")
	}

	var y Month
	y.add(m)
	y.add(Month{Expenses: []Category{{ID: "b", Name: "Software", CostPaise: 9000}}})
	y.finish()
	if len(y.Expenses) != 2 || y.Expenses[0].ID != "b" || y.Expenses[0].CostPaise != 12000 || y.ProfitPaise != 41000 {
		t.Errorf("year: %+v", y)
	}
}

func TestSheet(t *testing.T) {
	r := Report{Year: 2026, Months: []Month{{Month: "2026-04", SalesPaise: 150050, Expenses: []Category{{ID: "a", Name: "=cmd|calc", CostPaise: 100}}}}}
	r.Months[0].finish()
	r.Total = r.Months[0]
	body, err := sheet(r)
	if err != nil {
		t.Fatal(err)
	}
	s := string(body)
	if !strings.Contains(s, "Sales,1500.50,1500.50") || !strings.Contains(s, "Profit,1499.50,1499.50") {
		t.Errorf("rupees with two decimals, the year at the end: %s", s)
	}
	if strings.Contains(s, "\n=cmd") {
		t.Errorf("a category name must never read as a spreadsheet formula: %s", s)
	}
	if rupees(-5) != "-0.05" {
		t.Errorf("small costs: %s", rupees(-5))
	}
}
