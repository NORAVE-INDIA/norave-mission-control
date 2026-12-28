package campaigns

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestJourneyWords(t *testing.T) {
	batch, _ := defOf(JourneyBatchOpening)
	checkout, _ := defOf(JourneyCheckoutLeft)
	review, _ := defOf(JourneyReviewRequest)
	stock, _ := defOf(JourneyBackInStock)
	birthday, _ := defOf(JourneyBirthday)
	cases := []struct {
		name  string
		d     journeyDef
		in    EmailInput
		field string // the field that is refused, or "" when the words are fine
	}{
		{"batch details in a batch journey", batch, EmailInput{Subject: "{batch} of {product}", Body: "{first_name}, open.", ButtonLabel: "Reserve"}, ""},
		{"a batch journey's button needs words", batch, EmailInput{Subject: "x", Body: "y"}, "button_label"},
		{"a batch journey's typed page is ignored", batch, EmailInput{Subject: "x", Body: "y", ButtonLabel: "Go", ButtonPath: "//evil.example"}, ""},
		{"product outside a batch journey", checkout, EmailInput{Subject: "{product}", Body: "y", ButtonLabel: "Go", ButtonPath: "/checkout"}, "subject"},
		{"an unknown detail", batch, EmailInput{Subject: "x", Body: "{price}", ButtonLabel: "Go"}, "body"},
		{"every default is fine", checkout, checkout.Defaults, ""},
		{"product in the review request", review, EmailInput{Subject: "How is your {product}?", Body: "{first_name}, tell us.", ButtonLabel: "Write a review"}, ""},
		{"no batch in the review request", review, EmailInput{Subject: "{batch}", Body: "y", ButtonLabel: "Go"}, "subject"},
		{"the review request's button needs words", review, EmailInput{Subject: "x", Body: "y"}, "button_label"},
		{"product in a piece journey", stock, EmailInput{Subject: "{product} is here", Body: "y", ButtonLabel: "See it"}, ""},
		{"no batch in a piece journey", stock, EmailInput{Subject: "{batch}", Body: "y", ButtonLabel: "See it"}, "subject"},
		{"no product in the birthday note", birthday, EmailInput{Subject: "{product}", Body: "y", ButtonLabel: "Go", ButtonPath: "/"}, "subject"},
		{"the review request's typed page is ignored", review, EmailInput{Subject: "x", Body: "y", ButtonLabel: "Go", ButtonPath: "//evil.example"}, ""},
	}
	for _, c := range cases {
		out, bad := c.d.check(c.in)
		switch {
		case c.field == "" && len(bad) > 0:
			t.Errorf("%s: refused %v", c.name, bad)
		case c.field != "" && bad[c.field] == "":
			t.Errorf("%s: %s not refused (%v)", c.name, c.field, bad)
		case (c.d.Batch || c.d.Review || c.d.Piece) && out.ButtonPath != "":
			t.Errorf("%s: kept a page %q", c.name, out.ButtonPath)
		}
	}
	for _, d := range journeyDefs {
		if _, bad := d.check(d.Defaults); len(bad) > 0 {
			t.Errorf("%s defaults refused: %v", d.Kind, bad)
		}
	}
	if msg := onlyDetails("price", batch.details()); msg != "Only {first_name}, {product} and {batch} can be filled in. Remove {price}." {
		t.Errorf("message: %q", msg)
	}
}

func TestJourneyFill(t *testing.T) {
	batch, _ := defOf(JourneyBackInSize)
	got := batch.fill(EmailInput{Subject: "{product} is back", Body: "{first_name}, {batch} is open."}, "The Ranger", batchLabel(2), "the-ranger")
	if got.Subject != "The Ranger is back" || !strings.Contains(got.Body, "{first_name}, Batch 02 is open.") || got.ButtonPath != "/products/the-ranger" {
		t.Errorf("fill: %+v", got)
	}
	review, _ := defOf(JourneyReviewRequest)
	got = review.fill(review.Defaults, "Classic Leather Belt", "", "/orders/NRV-1042")
	if got.Subject != "Your thoughts on Classic Leather Belt" || !strings.HasPrefix(got.Body, "{first_name},") ||
		strings.Contains(got.Body, "{product}") || got.ButtonPath != "/orders/NRV-1042" || got.ButtonLabel != "Write a review" {
		t.Errorf("review fill: %+v", got)
	}
	if got := review.fill(review.Defaults, "The Ranger", "", ""); got.ButtonPath != sampleOrders {
		t.Errorf("a preview opens %q", got.ButtonPath)
	}
	if review.MinWait != 72 || review.MaxWait != 720 || !review.Days || review.Channel != "reviews" {
		t.Errorf("review wait or channel: %+v", review)
	}
	stock, _ := defOf(JourneyBackInStock)
	got = stock.fill(stock.Defaults, pieceName("The Ranger", "M", "Black"), "", "the-ranger")
	if got.Subject != "The Ranger in Black, size M is here" || got.ButtonPath != "/products/the-ranger" {
		t.Errorf("piece fill: %+v", got)
	}
	win, _ := defOf(JourneyWinBack)
	if got := win.fill(win.Defaults, "x", "y", "z"); got != win.Defaults {
		t.Errorf("a one person journey changed: %+v", got)
	}
}

func TestJourneyEmailID(t *testing.T) {
	a := journeyEmailID(JourneyCheckoutLeft, "0190f1e2-0000-7000-8000-000000000001")
	if a != journeyEmailID(JourneyCheckoutLeft, "0190f1e2-0000-7000-8000-000000000001") {
		t.Error("the same journey and order must give the same email")
	}
	if a == journeyEmailID(JourneyWinBack, "0190f1e2-0000-7000-8000-000000000001") {
		t.Error("two journeys must never share an email")
	}
}

// A long product name never carries a batch email past the store's limits.
func TestFillFitsTheLimits(t *testing.T) {
	d, _ := defOf(JourneyBatchOpening)
	long := strings.Repeat("Hand Tooled Heritage Boot ", 6)
	out := d.fill(EmailInput{Subject: strings.Repeat("a", 140) + " {product}", Body: "{product}"}, long, "Batch 02", "boot")
	if n := utf8.RuneCountInString(out.Subject); n != MaxSubject || !strings.HasSuffix(out.Subject, "…") {
		t.Errorf("subject %d letters: %q", n, out.Subject)
	}
	if out.Body != long {
		t.Errorf("a body within the limit changed: %q", out.Body)
	}
}

func TestPieceName(t *testing.T) {
	for _, c := range [][4]string{
		{"The Ranger", "", "", "The Ranger"},
		{"The Ranger", "M", "", "The Ranger in size M"},
		{"The Ranger", "", "Tan", "The Ranger in Tan"},
		{"The Wallet", "One size", "", "The Wallet"},
		{"The Wallet", "Free Size", "Tan", "The Wallet in Tan"},
	} {
		if got := pieceName(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("pieceName(%q, %q, %q) = %q, want %q", c[0], c[1], c[2], got, c[3])
		}
	}
}
