package catalog

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCodeMailVals(t *testing.T) {
	now := time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)
	later := now.AddDate(0, 1, 3)
	end := now.AddDate(0, 2, 0)
	tests := []struct {
		name  string
		c     DiscountCode
		who   string
		offer string
		dates string
		first string
	}{
		{"percent, no dates", DiscountCode{Code: "HK10", Kind: "percent", Value: 10}, "Harpreet Kaur", "10% off", "", "Harpreet"},
		{"rupees on a bag", DiscountCode{Code: "HK500", Kind: "amount", Value: 500, MinOrderRupees: 2000}, "Harpreet", "₹500 off a bag of ₹2,000 or more", "", "Harpreet"},
		{"first order", DiscountCode{Code: "HK", Kind: "percent", Value: 5, FirstOrderOnly: true}, "", "5% off on your first order", "", "there"},
		{"ends", DiscountCode{Code: "HK", Kind: "percent", Value: 5, EndsAt: &end}, "  A  ", "5% off", "It works until 9 Feb 2027.", "A"},
		{"starts later", DiscountCode{Code: "HK", Kind: "percent", Value: 5, StartsAt: &later}, "A", "5% off", "It works from 12 Jan 2027.", "A"},
		{"starts later and ends", DiscountCode{Code: "HK", Kind: "percent", Value: 5, StartsAt: &later, EndsAt: &end}, "A", "5% off", "It works from 12 Jan 2027 until 9 Feb 2027.", "A"},
		{"started already", DiscountCode{Code: "HK", Kind: "percent", Value: 5, StartsAt: &now}, "A", "5% off", "", "A"},
		{"its own saving on each", DiscountCode{Code: "HK", Kind: "flat", Value: 300, AppliesTo: "each", Targets: []CodeTarget{
			{ProductName: "Hat", Kind: "flat", Value: 300}, {ProductName: "Belt", Kind: "percent", Value: 10}}}, "A", "₹300 off each Hat and 10% off Belt", "", "A"},
		{"a saving on many", DiscountCode{Code: "HK", AppliesTo: "each", Targets: []CodeTarget{
			{ProductName: "Hat", Kind: "percent", Value: 5}, {ProductName: "Belt", Kind: "percent", Value: 5}, {ProductName: "Boots", Kind: "percent", Value: 5},
			{ProductName: "Wallet", Kind: "percent", Value: 5}, {ProductName: "Jacket", Kind: "percent", Value: 5}}}, "A",
			"5% off Hat, 5% off Belt, 5% off Boots and 5% off Wallet, and a saving on 1 more", "", "A"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := codeMailVals(tt.c, tt.who, now)
			if v["offer"] != tt.offer || v["dates_line"] != tt.dates || v["customer_name"] != tt.first || v["code"] != tt.c.Code {
				t.Errorf("got %v", v)
			}
		})
	}
}

// mailKeptCode tells only a shopper new to a switched on code, and says on the code when the email did not go. The
// sent case writes the audit log, so the database test covers it.
func TestMailKeptCodeSkipsAndFails(t *testing.T) {
	kept := func() DiscountCode {
		return DiscountCode{Code: "HK10", Kind: "percent", Value: 10, Active: true, ForPerson: &CodePerson{ID: "p1", Name: "Harpreet", Email: "harpreet@example.com"}}
	}
	var sent int
	s := &Service{now: time.Now}
	s.WithCodeMailer(func(context.Context, string, map[string]string) error { sent++; return nil })
	for name, c := range map[string]func() DiscountCode{
		"already theirs": kept,
		"switched off":   func() DiscountCode { c := kept(); c.Active = false; return c },
		"gone":           func() DiscountCode { c := kept(); c.ForPerson.Gone = true; return c },
		"for everyone":   func() DiscountCode { c := kept(); c.ForPerson = nil; return c },
	} {
		got := c()
		was := ""
		if name == "already theirs" {
			was = "p1"
		}
		s.mailKeptCode(context.Background(), Actor{Name: "Owner"}, &got, was)
		if got.EmailedTo != "" || got.EmailProblem != "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if sent != 0 {
		t.Errorf("sent %d emails that should not go", sent)
	}
	s.WithCodeMailer(func(context.Context, string, map[string]string) error { return errors.New("down") })
	got := kept()
	s.mailKeptCode(context.Background(), Actor{Name: "Owner"}, &got, "")
	if got.EmailProblem != codeEmailMissed || got.EmailedTo != "" {
		t.Errorf("a failed send = %+v", got)
	}
	none := &Service{now: time.Now}
	got = kept()
	none.mailKeptCode(context.Background(), Actor{Name: "Owner"}, &got, "")
	if got.EmailedTo != "" || got.EmailProblem != "" {
		t.Errorf("no mailer = %+v", got)
	}
}
