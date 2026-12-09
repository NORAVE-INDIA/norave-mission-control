package mail

import (
	"strings"
	"testing"
)

var testDetails = []Detail{
	{"customer_name", "Harpreet Kaur"},
	{"invoice_number", "NRV/26-27/00001"},
	{"brand", "NORAVE"},
}

func render(body string, details []Detail) CustomerOutput {
	return RenderCustomer(CustomerInput{Subject: "Your {brand} invoice {invoice_number}", Body: body, Details: details, StoreURL: "https://shop.example", Brand: "NORAVE", ContactEmail: "care@example.com"})
}

func TestRenderCustomerBasics(t *testing.T) {
	out := render("Hello {customer_name},\n\nYour invoice **{invoice_number}** is attached.\n\nThank you,\n{brand}", testDetails)
	if out.Subject != "Your NORAVE invoice NRV/26-27/00001" {
		t.Errorf("subject %q", out.Subject)
	}
	for _, want := range []string{"Hello Harpreet Kaur,", "<strong>NRV/26-27/00001</strong>", "Thank you,<br>NORAVE", `name="color-scheme" content="light"`, "care@example.com"} {
		if !strings.Contains(out.HTML, want) {
			t.Errorf("html misses %q:\n%s", want, out.HTML)
		}
	}
	wantText := "Hello Harpreet Kaur,\n\nYour invoice NRV/26-27/00001 is attached.\n\nThank you,\nNORAVE"
	if !strings.HasPrefix(out.Text, "◆\nNORAVÉ\n\n"+wantText) {
		t.Errorf("text %q", out.Text)
	}
	for _, bad := range []string{"fonts.googleapis", "<script", "<style", "<img", "class="} {
		if strings.Contains(out.HTML, bad) {
			t.Errorf("html holds %q", bad)
		}
	}
}

func TestRenderCustomerIsDeterministic(t *testing.T) {
	a := render("Hello {customer_name},\n\n- one\n- two\n\n[Shop](/products)", testDetails)
	b := render("Hello {customer_name},\n\n- one\n- two\n\n[Shop](/products)", testDetails)
	if a != b {
		t.Error("the same input must give the same bytes")
	}
}

// A buyer's name is data, never Markdown, HTML, a link or a header.
func TestRenderCustomerHostileValues(t *testing.T) {
	names := []string{
		"*Ravi* [x](https://evil.example)",
		"<script>alert(1)</script>",
		"<img src=x onerror=alert(1)>",
		"Ravi\r\nBcc: boss@evil.example",
		"Ravi\u202Eevil\u200F",
		"`code` # head > quote",
		"\uE000\uE001 {brand}",
	}
	for _, name := range names {
		d := []Detail{{"customer_name", name}, {"brand", "NORAVE"}}
		out := RenderCustomer(CustomerInput{Subject: "Hi {customer_name}", Body: "Hello {customer_name}, welcome.", Details: d, Brand: "NORAVE"})
		for _, bad := range []string{"<script", "<img", "<em>", "<a ", "<h1", "<code", "<blockquote"} {
			if strings.Contains(out.HTML, bad) {
				t.Errorf("name %q leaked %q:\n%s", name, bad, out.HTML)
			}
		}
		for _, bad := range []string{"\r", "\u202E", "\u200F", "\uE000"} {
			if strings.Contains(out.HTML, bad) || strings.Contains(out.Subject, bad) || strings.Contains(out.Text, bad) {
				t.Errorf("name %q leaked %q", name, bad)
			}
		}
		if strings.ContainsAny(out.Subject, "\r\n") {
			t.Errorf("subject has a line break: %q", out.Subject)
		}
	}
	// Shown as typed, escaped only in the HTML.
	out := RenderCustomer(CustomerInput{Subject: "Hi {customer_name}", Body: "Hello {customer_name}.", Details: []Detail{{"customer_name", "*Ravi* [x](https://evil.example) & <b>"}}})
	if !strings.Contains(out.HTML, "*Ravi* [x](https://evil.example) &amp; &lt;b&gt;") {
		t.Errorf("the name must show as typed:\n%s", out.HTML)
	}
	if out.Subject != "Hi *Ravi* [x](https://evil.example) & <b>" {
		t.Errorf("the subject is plain text, not HTML: %q", out.Subject)
	}
}

func TestRenderCustomerClampsValues(t *testing.T) {
	out := RenderCustomer(CustomerInput{Subject: "{customer_name}", Body: "x {customer_name}", Details: []Detail{{"customer_name", strings.Repeat("a", 5000)}}})
	if n := len([]rune(out.Subject)); n > 150 {
		t.Errorf("subject has %d letters", n)
	}
	if strings.Contains(out.HTML, strings.Repeat("a", 300)) {
		t.Error("a value must be cut short")
	}
}

func TestRenderCustomerTemplateIsNotTrusted(t *testing.T) {
	out := render("<script>alert(1)</script>\n\n<img src=x onerror=1>\n\n# Heading\n\n![pic](https://a.example/x.png)\n\n> quote\n\n```\ncode\n```", testDetails)
	for _, bad := range []string{"<script", "<img", "<h1", "<blockquote", "<pre", "<code"} {
		if strings.Contains(out.HTML, bad) {
			t.Errorf("html holds %q:\n%s", bad, out.HTML)
		}
	}
	if !strings.Contains(out.HTML, "&lt;script&gt;") {
		t.Errorf("pasted HTML must show as typed:\n%s", out.HTML)
	}
}

func TestRenderCustomerLinks(t *testing.T) {
	out := render("[Shop](/products) [Site](https://a.example/x?y=1&z=2) [Mail](mailto:a@b.example) [Bad](javascript:alert(1)) [Proto](//evil.example) [Detail](https://{customer_name}/x) [Num]({invoice_number})", testDetails)
	for _, want := range []string{`href="https://shop.example/products"`, `href="https://a.example/x?y=1&amp;z=2"`, `href="mailto:a@b.example"`, `target="_blank"`, `rel="noopener noreferrer"`} {
		if !strings.Contains(out.HTML, want) {
			t.Errorf("html misses %q:\n%s", want, out.HTML)
		}
	}
	for _, bad := range []string{"javascript:", `href="//evil`, "evil.example", `href="https://Harpreet`, `href="NRV`} {
		if strings.Contains(out.HTML, bad) {
			t.Errorf("html holds %q:\n%s", bad, out.HTML)
		}
	}
	if !strings.Contains(out.Text, "Shop (https://shop.example/products)") {
		t.Errorf("text %q", out.Text)
	}
	noBase := RenderCustomer(CustomerInput{Subject: "x", Body: "[Shop](/products)"})
	if strings.Contains(noBase.HTML, "<a ") {
		t.Errorf("a store path with no store address cannot be a link:\n%s", noBase.HTML)
	}
}

func TestDetailInAddress(t *testing.T) {
	names := []string{"customer_name", "invoice_number"}
	tests := map[string]bool{
		"[a](https://{customer_name}/x)": true,
		"[a]({invoice_number})":          true,
		"<https://{customer_name}>":      true,
		"[{customer_name}](/products)":   false,
		"{customer_name} [a](/products)": false,
		"[a]({unknown_thing})":           false,
	}
	for src, want := range tests {
		if got := DetailInAddress(Protect(src, names)); got != want {
			t.Errorf("%q = %v, want %v", src, got, want)
		}
	}
}

func TestEmptyValueDropsSpaceBeforePunctuation(t *testing.T) {
	empty := []Detail{{"customer_name", ""}, {"brand", "NORAVE"}}
	tests := []struct{ body, text string }{
		{"Hello {customer_name},", "Hello,"},
		{"Dear {customer_name}.", "Dear."},
		{"Hi {customer_name}!", "Hi!"},
		{"{customer_name} thanks you", "thanks you"},
		{"Thanks {customer_name}", "Thanks"},
		{"Hello {customer_name} there", "Hello there"},
		{"Hello {customer_name}, bye {customer_name}; ok", "Hello, bye; ok"},
		{"Hello {customer_name},\n{brand}", "Hello,\nNORAVE"},
	}
	for _, tt := range tests {
		out := RenderCustomer(CustomerInput{Subject: tt.body, Body: tt.body, Details: empty})
		if !strings.HasPrefix(out.Text, "◆\nNORAVÉ\n\n"+tt.text) {
			t.Errorf("%q text = %q, want %q", tt.body, out.Text, tt.text)
		}
		if strings.Contains(out.HTML, "Hello ,") || strings.Contains(out.HTML, "Dear .") {
			t.Errorf("%q html keeps the space:\n%s", tt.body, out.HTML)
		}
		if !strings.Contains(out.HTML, strings.ReplaceAll(tt.text, "\n", "<br>")) {
			t.Errorf("%q html differs from the text %q:\n%s", tt.body, tt.text, out.HTML)
		}
	}
	if out := RenderCustomer(CustomerInput{Subject: "Hi {customer_name}, welcome", Body: "x", Details: empty}); out.Subject != "Hi, welcome" {
		t.Errorf("subject %q", out.Subject)
	}
}

func TestEmptyParagraphDisappears(t *testing.T) {
	out := RenderCustomer(CustomerInput{Subject: "x", Body: "One\n\n{reply_line}\n\nTwo", Details: []Detail{{"reply_line", ""}}})
	if strings.Count(out.HTML, "<p ") != 2 || !strings.HasPrefix(out.Text, "◆\nNORAVÉ\n\n"+"One\n\nTwo") {
		t.Errorf("an empty paragraph must not leave a gap:\n%s\n%q", out.HTML, out.Text)
	}
}

func TestUnknownBracesStayLiteral(t *testing.T) {
	out := render("Keep {Not_A_Name} and {x1} and { brand } and {order_id}.", testDetails)
	if !strings.Contains(out.Text, "Keep {Not_A_Name} and {x1} and { brand } and {order_id}.") {
		t.Errorf("text %q", out.Text)
	}
}

func TestRenderCustomerListsAndText(t *testing.T) {
	out := render("Items:\n\n- one **bold**\n- two\n  - nested\n\n1. first\n2. second", testDetails)
	for _, want := range []string{"<ul ", "<li ", "<ol "} {
		if !strings.Contains(out.HTML, want) {
			t.Errorf("html misses %q:\n%s", want, out.HTML)
		}
	}
	for _, want := range []string{"- one bold\n- two\n  - nested", "1. first\n2. second"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("text misses %q:\n%s", want, out.Text)
		}
	}
}

func TestMaskEmail(t *testing.T) {
	for in, want := range map[string]string{"harpreet@gmail.com": "h***@gmail.com", "bad": "***", "@x.com": "***"} {
		if got := MaskEmail(in); got != want {
			t.Errorf("MaskEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRenderCustomerCodeCard(t *testing.T) {
	body := "Hello {customer_name},\n\nA code for you.\n\nMore words.\n\nWith care,\nNORAVÉ"
	d := []Detail{{"customer_name", "Simran"}}
	card := &CodeCard{Label: "Kept for you", Code: "GIFT10", Offer: "10% off", Note: "Until 12 Jan 2027.", Button: "Use my code", Href: "https://shop.example/?code=GIFT10"}
	out := RenderCustomer(CustomerInput{Subject: "s", Body: body, Details: d, Card: card})
	open, code, more := strings.Index(out.HTML, "A code for you."), strings.Index(out.HTML, ">GIFT10<"), strings.Index(out.HTML, "More words.")
	if open < 0 || code < open || more < code {
		t.Fatalf("the card must sit after the opening line and before the rest: %d %d %d", open, code, more)
	}
	if !strings.Contains(out.HTML, `href="https://shop.example/?code=GIFT10"`) || !strings.Contains(out.Text, "GIFT10\n10% off") {
		t.Fatalf("card button or plain text missing:\n%s", out.Text)
	}
	// A button whose address is not a plain web address is dropped, the code stays.
	for _, href := range []string{"javascript:alert(1)", "//evil.example", "https://u:p@evil.example"} {
		bad := *card
		bad.Href = href
		out := RenderCustomer(CustomerInput{Subject: "s", Body: body, Details: d, Card: &bad})
		if strings.Contains(out.HTML, "Use my code") || !strings.Contains(out.HTML, ">GIFT10<") {
			t.Fatalf("%q: button must go, code must stay", href)
		}
	}
}
