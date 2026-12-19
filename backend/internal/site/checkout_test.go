package site

import (
	"reflect"
	"strings"
	"testing"
)

func TestCheckCheckout(t *testing.T) {
	tests := []struct {
		name  string
		in    Checkout
		want  map[string]any
		field string
		says  string
	}{
		{name: "empty stores nothing", in: Checkout{}, want: nil},
		{name: "the words that are written, trimmed", in: Checkout{Lede: " Three short steps. ", Note1Title: "Paid in full, safely", Closing: "Each piece is numbered."},
			want: map[string]any{"lede": "Three short steps.", "note1_title": "Paid in full, safely", "closing": "Each piece is numbered."}},
		{name: "a link in a line", in: Checkout{Note3Line: "Read [how refunds work](/pages/refunds)."}, want: map[string]any{"note3_line": "Read [how refunds work](/pages/refunds)."}},
		{name: "title too long", in: Checkout{Note2Title: strings.Repeat("a", maxCheckoutTitle+1)}, field: "checkout.note2_title", says: "40"},
		{name: "line too long", in: Checkout{Note1Line: strings.Repeat("a", maxCheckoutLine+1)}, field: "checkout.note1_line", says: "160"},
		{name: "a link that runs code", in: Checkout{Lede: "[x](javascript:alert(1))"}, field: "checkout.lede"},
		{name: "the line under Pay is plain text", in: Checkout{PayLine: "UPI and cards, secured by Razorpay."}, want: map[string]any{"pay_line": "UPI and cards, secured by Razorpay."}},
		{name: "the line under This is a gift is plain text", in: Checkout{GiftLine: "No prices in the parcel."}, want: map[string]any{"gift_line": "No prices in the parcel."}},
		{name: "a long line under This is a gift", in: Checkout{GiftLine: strings.Repeat("a", 121)}, field: "checkout.gift_line", says: "120 characters"},
		{name: "a long line under Pay", in: Checkout{PayLine: strings.Repeat("a", 121)}, field: "checkout.pay_line", says: "120 characters"},
		{name: "control character", in: Checkout{Closing: "Hi\u0007"}, field: "checkout.closing", says: "special characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, bad := checkCheckout(tt.in)
			if tt.field != "" {
				if bad[tt.field] == "" || !strings.Contains(bad[tt.field], tt.says) {
					t.Fatalf("bad = %v, want %s containing %q", bad, tt.field, tt.says)
				}
				return
			}
			if len(bad) != 0 {
				t.Fatalf("unexpected refusal %v", bad)
			}
			if tt.want == nil {
				if got != nil {
					t.Fatalf("got %v, want nothing stored", got)
				}
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCheckoutReadsBack(t *testing.T) {
	stored, _ := checkCheckout(Checkout{Lede: "Three short steps.", Note2Line: "Packed by hand."})
	got := checkoutOf(map[string]any{"checkout": stored})
	if got.Lede != "Three short steps." || got.Note2Line != "Packed by hand." || got.Closing != "" {
		t.Fatalf("read back %+v", got)
	}
	flat := map[string]any{}
	checkoutFlat(got, flat)
	if flat["checkout_lede"] != "Three short steps." || len(flat) != len(checkoutKeys) {
		t.Fatalf("history fields %v", flat)
	}
}
