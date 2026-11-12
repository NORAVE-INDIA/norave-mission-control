package gst

import (
	"strings"
	"testing"
	"time"
)

func TestParseGSTIN(t *testing.T) {
	// 27AAPFU0939F1ZV is the sample number from the GST portal's own help pages.
	g, err := ParseGSTIN(" 27aapfu0939f1zv ")
	if err != nil {
		t.Fatalf("valid number refused: %v", err)
	}
	if g.Number != "27AAPFU0939F1ZV" || g.StateCode != "27" || g.PAN != "AAPFU0939F" {
		t.Fatalf("parsed: %+v", g)
	}
	for in, want := range map[string]string{
		"27AAPFU0939F1Z":  "15 characters",
		"27AAPFU0939F1ZX": "last character",
		"99AAPFU0939F1ZV": "state code",
		"27AAPF10939F1ZV": "does not look like",
		"27AAPFU0939F0ZV": "does not look like",
		"":                "15 characters",
	} {
		_, err := ParseGSTIN(in)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want a message about %s", in, err, want)
		}
	}
}

func TestCheckCharMatchesRealNumbers(t *testing.T) {
	// Every published sample must agree with the check character worked out from its first 14 characters.
	for _, n := range []string{"27AAPFU0939F1ZV", "29AAGCB7383J1Z4"} {
		if got := checkChar(n[:14]); got != n[14] {
			t.Errorf("%s: check %c, want %c", n, got, n[14])
		}
	}
}

func TestFinancialYear(t *testing.T) {
	cases := []struct {
		at   time.Time
		want string
	}{
		// 31 March 11:30 PM IST is still the old year.
		{time.Date(2027, time.March, 31, 23, 30, 0, 0, IST), "26-27"},
		// 1 April 12:05 AM IST starts the new one, even though it is still 31 March in UTC.
		{time.Date(2027, time.March, 31, 18, 35, 0, 0, time.UTC), "27-28"},
		{time.Date(2026, time.November, 13, 9, 0, 0, 0, IST), "26-27"},
		{time.Date(2099, time.December, 1, 0, 0, 0, 0, IST), "99-00"},
	}
	for _, c := range cases {
		if got := FinancialYear(c.at); got != c.want {
			t.Errorf("%v: got %s, want %s", c.at, got, c.want)
		}
	}
}

func TestInvoiceNumber(t *testing.T) {
	n := InvoiceNumber("NRV", "26-27", 13)
	if n != "NRV/26-27/00013" {
		t.Fatalf("number: %s", n)
	}
	if long := InvoiceNumber("NORV", "26-27", 99999); len(long) > MaxInvoiceNumberLen {
		t.Fatalf("a four letter prefix makes %d characters", len(long))
	}
	for p, ok := range map[string]bool{"NRV": true, "NO": true, "NORV": true, "N": false, "NORAV": false, "nrv": false, "N1V": false} {
		if ValidPrefix(p) != ok {
			t.Errorf("prefix %q: want %v", p, ok)
		}
	}
}

func TestStates(t *testing.T) {
	all := States()
	if len(all) != 37 || all[0].Code != "01" || all[len(all)-1].Code != "97" {
		t.Fatalf("states: %d, first %v, last %v", len(all), all[0], all[len(all)-1])
	}
	if StateName("27") != "Maharashtra" || StateName("25") != "" {
		t.Fatal("names")
	}
}

// FuzzParseGSTIN: any text either fails with a message or gives back a number that passes again unchanged.
func FuzzParseGSTIN(f *testing.F) {
	for _, s := range []string{"27AAPFU0939F1ZV", "", " 29aagcb7383j1z4 ", "ZZZZZZZZZZZZZZZ", "27AAPFU0939F1Z\x00"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		g, err := ParseGSTIN(in)
		if err != nil {
			if err.Error() == "" {
				t.Fatal("empty message")
			}
			return
		}
		again, err := ParseGSTIN(g.Number)
		if err != nil || again != g || len(g.PAN) != 10 || !KnownState(g.StateCode) {
			t.Fatalf("%q gave %+v, again %+v, %v", in, g, again, err)
		}
	})
}
