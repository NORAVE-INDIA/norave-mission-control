package catalog

import "testing"

func TestFormatRupees(t *testing.T) {
	tests := []struct {
		paise int64
		want  string
	}{
		{0, "₹0"}, {49900, "₹499"}, {129950, "₹1,299.50"}, {129905, "₹1,299.05"}, {100, "₹1"}, {5, "₹0.05"},
		{100000000, "₹10,00,000"}, {26250000, "₹2,62,500"}, {-49900, "-₹499"},
	}
	for _, tt := range tests {
		if got := FormatRupees(tt.paise); got != tt.want {
			t.Errorf("FormatRupees(%d) = %q, want %q", tt.paise, got, tt.want)
		}
	}
}

func TestParseRupees(t *testing.T) {
	good := []struct {
		in    string
		paise int64
	}{
		{"499", 49900}, {"₹499", 49900}, {"₹ 1,299.50", 129950}, {"₹499", 49900}, {"₹1,299.50", 129950}, {"1299.5", 129950}, {"0.05", 5}, {".5", 50}, {" 10,00,000 ", 100000000},
	}
	for _, tt := range good {
		if got, ok := ParseRupees(tt.in); !ok || got != tt.paise {
			t.Errorf("ParseRupees(%q) = %d, %v; want %d", tt.in, got, ok, tt.paise)
		}
	}
	for _, in := range []string{"", "abc", "1.234", "1.", "-5", "1e3", "Rs", "₹", "10,00,001", "1 000"} {
		if got, ok := ParseRupees(in); ok {
			t.Errorf("ParseRupees(%q) = %d, should be refused", in, got)
		}
	}
}
