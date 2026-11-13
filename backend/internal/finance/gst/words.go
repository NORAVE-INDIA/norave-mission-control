package gst

import "strings"

var ones = []string{"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve",
	"Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"}
var tens = []string{"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"}

// below100 writes 1 to 99.
func below100(n int64) string {
	if n < 20 {
		return ones[n]
	}
	if n%10 == 0 {
		return tens[n/10]
	}
	return tens[n/10] + " " + ones[n%10]
}

// below1000 writes 1 to 999.
func below1000(n int64) string {
	var parts []string
	if n >= 100 {
		parts = append(parts, ones[n/100]+" Hundred")
		n %= 100
	}
	if n > 0 {
		parts = append(parts, below100(n))
	}
	return strings.Join(parts, " ")
}

// indianWords writes a whole number the Indian way: crores, lakhs, thousands and hundreds.
func indianWords(n int64) string {
	if n == 0 {
		return "Zero"
	}
	var parts []string
	if c := n / 10_000_000; c > 0 {
		parts = append(parts, indianWords(c)+" Crore")
		n %= 10_000_000
	}
	if l := n / 100_000; l > 0 {
		parts = append(parts, below100(l)+" Lakh")
		n %= 100_000
	}
	if t := n / 1000; t > 0 {
		parts = append(parts, below100(t)+" Thousand")
		n %= 1000
	}
	if n > 0 {
		parts = append(parts, below1000(n))
	}
	return strings.Join(parts, " ")
}

// AmountInWords writes an amount the way invoices print it: "Rupees Two Thousand Four Hundred Ninety Nine Only",
// with "and Fifty Paise" when there are paise. Negative amounts are written as their size.
func AmountInWords(paise int64) string {
	if paise < 0 {
		paise = -paise
	}
	out := "Rupees " + indianWords(paise/100)
	if p := paise % 100; p > 0 {
		out += " and " + below100(p) + " Paise"
	}
	return out + " Only"
}
