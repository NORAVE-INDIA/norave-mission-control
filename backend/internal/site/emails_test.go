package site

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

func invoiceKind(t *testing.T) emailKind {
	t.Helper()
	k, ok := emailKindOf("invoice")
	if !ok {
		t.Fatal("no invoice email in the list")
	}
	return k
}

func TestEveryDefaultPassesItsOwnRules(t *testing.T) {
	for _, k := range emailKinds {
		clean, bad := checkEmailTemplate(k, EmailTemplate{Subject: k.Subject, Body: k.Body})
		if len(bad) != 0 {
			t.Errorf("%s default is refused: %v", k.Key, bad)
		}
		if clean.Subject != k.Subject || clean.Body != k.Body {
			t.Errorf("%s default changes when cleaned", k.Key)
		}
		for _, d := range k.Details {
			if d.Label == "" || d.Sample == "" && d.Name != "reply_line" {
				t.Errorf("%s detail %s needs a label and a sample", k.Key, d.Name)
			}
		}
	}
}

func TestCheckEmailTemplate(t *testing.T) {
	k := invoiceKind(t)
	long := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		name    string
		in      EmailTemplate
		field   string // the field key expected in the refusals, "" for none
		contain string
	}{
		{"fine", EmailTemplate{"Invoice {invoice_number}", "Hello {customer_name}, thanks."}, "", ""},
		{"subject of only details is valid", EmailTemplate{"{brand}{invoice_number}", "x"}, "", ""},
		{"subject needs words", EmailTemplate{"", "x"}, "emails.invoice.subject", "subject"},
		{"subject too long", EmailTemplate{long(121), "x"}, "emails.invoice.subject", "120"},
		{"subject at the limit", EmailTemplate{long(120), "x"}, "", ""},
		{"details count as one letter", EmailTemplate{strings.Repeat("{customer_name}", 30), "x"}, "", ""},
		{"newline in subject", EmailTemplate{"a\nb", "x"}, "emails.invoice.subject", "one line"},
		{"body needs words", EmailTemplate{"s", "  "}, "emails.invoice.body", ""},
		{"body too long", EmailTemplate{"s", long(2001)}, "emails.invoice.body", "2000"},
		{"body far too long", EmailTemplate{"s", long(9000)}, "emails.invoice.body", "2000"},
		{"heading in body", EmailTemplate{"s", "# Hello"}, "emails.invoice.body", "heading"},
		{"picture in body", EmailTemplate{"s", "![a](https://a.example/b.png)"}, "emails.invoice.body", "picture"},
		{"bad link", EmailTemplate{"s", "[a](javascript:alert(1))"}, "emails.invoice.body", "link"},
		{"store link", EmailTemplate{"s", "[Shop](/products)"}, "", ""},
		{"detail in a link address", EmailTemplate{"s", "[a](https://{customer_name}/x)"}, "emails.invoice.body", "link address"},
		{"detail alone as address", EmailTemplate{"s", "[a]({invoice_number})"}, "emails.invoice.body", "link address"},
		{"detail in an automatic link", EmailTemplate{"s", "<https://{brand}>"}, "emails.invoice.body", "link address"},
		{"detail in a link name is fine", EmailTemplate{"s", "[{customer_name}](/products)"}, "", ""},
		{"unknown detail in subject", EmailTemplate{"Order {order_id}", "x"}, "emails.invoice.subject", "{order_id}"},
		{"unknown detail in body", EmailTemplate{"s", "Order {order_id}"}, "emails.invoice.body", "{order_id}"},
		{"other braces stay as typed", EmailTemplate{"{Name} { brand }", "{x1} {}"}, "", ""},
		{"special characters", EmailTemplate{"s", "a\x01b"}, "emails.invoice.body", "special"},
		{"direction marks", EmailTemplate{"a\u202eb", "x"}, "emails.invoice.subject", "special"},
		{"private use characters", EmailTemplate{"s", "ab"}, "emails.invoice.body", "special"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, bad := checkEmailTemplate(k, tt.in)
			if tt.field == "" {
				if len(bad) != 0 {
					t.Fatalf("refused: %v", bad)
				}
				return
			}
			msg, ok := bad[tt.field]
			if !ok || len(bad) != 1 {
				t.Fatalf("want only %s refused, got %v", tt.field, bad)
			}
			if !strings.Contains(msg, tt.contain) {
				t.Errorf("message %q misses %q", msg, tt.contain)
			}
			if strings.Contains(msg, "—") || strings.Contains(msg, "--") {
				t.Errorf("no dashes in messages: %q", msg)
			}
		})
	}
}

func TestUnknownDetailMessageListsTheOnesThatWork(t *testing.T) {
	_, bad := checkEmailTemplate(invoiceKind(t), EmailTemplate{"s", "{order_id}"})
	want := "{order_id} is not available in this email. You can fill in: Customer name {customer_name}, Invoice number {invoice_number}"
	if !strings.HasPrefix(bad["emails.invoice.body"], want) {
		t.Errorf("message %q", bad["emails.invoice.body"])
	}
}

func TestRequiredDetailCannotBeDropped(t *testing.T) {
	k := emailKind{Key: "x", Title: "X", Subject: "s {code}", Body: "b {code}", Details: []emailDetail{{Name: "code", Label: "Code", Sample: "123456", Required: true}}}
	if _, bad := checkEmailTemplate(k, EmailTemplate{"s {code}", "b"}); len(bad) != 0 {
		t.Errorf("one use is enough: %v", bad)
	}
	_, bad := checkEmailTemplate(k, EmailTemplate{"s", "b"})
	if !strings.Contains(bad["emails.x.body"], "{code}") {
		t.Errorf("dropping a needed detail is refused: %v", bad)
	}
}

func TestCheckEmails(t *testing.T) {
	k := invoiceKind(t)
	// Unknown kinds are refused.
	if _, bad := checkEmails(map[string]EmailTemplate{"order": {"a", "b"}}); bad["emails.order"] == "" {
		t.Errorf("unknown kind: %v", bad)
	}
	// A kind equal to its default, or empty, is not stored: it is a reset.
	for name, in := range map[string]EmailTemplate{"default": {k.Subject, k.Body}, "empty": {}} {
		patch, bad := checkEmails(map[string]EmailTemplate{"invoice": in})
		if len(bad) != 0 {
			t.Fatalf("%s refused: %v", name, bad)
		}
		if v, ok := patch["invoice"]; !ok || v != nil {
			t.Errorf("%s: want a reset, got %v", name, patch)
		}
	}
	// Only the words that differ from the default are stored, so a later change to the other still reaches the owner.
	patch, bad := checkEmails(map[string]EmailTemplate{"invoice": {k.Subject, "Hello, here it is."}})
	if len(bad) != 0 {
		t.Fatal(bad)
	}
	stored, _ := patch["invoice"].(map[string]any)
	if stored["body"] != "Hello, here it is." || len(stored) != 1 {
		t.Errorf("stored %v", stored)
	}
	// Words are saved trimmed.
	patch, _ = checkEmails(map[string]EmailTemplate{"invoice": {"  Hi {brand} ", "Body"}})
	if s, _ := patch["invoice"].(map[string]any); s["subject"] != "Hi {brand}" {
		t.Errorf("subject saved as %q", s["subject"])
	}
	// One bad field refuses the kind.
	if _, bad := checkEmails(map[string]EmailTemplate{"invoice": {"ok", "{nope}"}}); len(bad) != 1 {
		t.Errorf("refusals %v", bad)
	}
}

func TestMergeEmailsKeepsKindsNotSent(t *testing.T) {
	base := map[string]any{
		"invoice": map[string]any{"body": "old"},
		"login":   map[string]any{"body": "kept"},
	}
	got := mergeEmails(base, map[string]any{"invoice": map[string]any{"subject": "new"}})
	if got["login"] == nil || got["invoice"].(map[string]any)["subject"] != "new" {
		t.Errorf("merge %v", got)
	}
	if _, ok := base["invoice"].(map[string]any)["subject"]; ok {
		t.Error("the draft being read must not change")
	}
	got = mergeEmails(base, map[string]any{"invoice": nil})
	if _, ok := got["invoice"]; ok || got["login"] == nil {
		t.Errorf("a reset removes only that kind: %v", got)
	}
	if got := mergeEmails(nil, map[string]any{"invoice": nil}); got == nil || len(got) != 0 {
		t.Errorf("no part yet: %v", got)
	}
}

func TestEmailsOfToleratesAnything(t *testing.T) {
	k := invoiceKind(t)
	for name, payload := range map[string]map[string]any{
		"no part":    {},
		"wrong type": {"emails": "x"},
		"wrong kind": {"emails": map[string]any{"invoice": 5}},
		"old kind":   {"emails": map[string]any{"gone": map[string]any{"body": "x"}}},
	} {
		got := emailsOf(payload)["invoice"]
		if got.Subject != k.Subject || got.Body != k.Body {
			t.Errorf("%s: %+v", name, got)
		}
	}
	got := emailsOf(map[string]any{"emails": map[string]any{"invoice": map[string]any{"body": "mine"}}})["invoice"]
	if got.Body != "mine" || got.Subject != k.Subject {
		t.Errorf("a stored body with the default subject: %+v", got)
	}
}

func TestEmailsInEveryList(t *testing.T) {
	payload := func(body string) map[string]any {
		return map[string]any{"emails": map[string]any{"invoice": map[string]any{"body": body}}}
	}
	a, b := map[string]any{}, map[string]any{}
	emailsFlat(emailsOf(payload("")), a)
	emailsFlat(emailsOf(payload("Different words")), b)
	// The draft and published sides are compared with these keys.
	if sameFlat(a, b) {
		t.Error("a changed email must make the sides differ, or Publish stays closed")
	}
	if got := changedFields(a, b); !contains(got, "emails_invoice_body") || contains(got, "emails_invoice_subject") {
		t.Errorf("changedFields %v", got)
	}
	res := publish.Diff(append([]publish.Field{}, emailFields()...), a, b)
	if len(res.Changes) != 1 || res.Changes[0].Label != "Invoice email body" {
		t.Errorf("diff %+v", res.Changes)
	}
	if a["emails_invoice_subject"] != invoiceKind(t).Subject {
		t.Errorf("flat shows what a customer would get: %v", a)
	}
}

func TestRestoreBringsBackEmailsAndKeepsTodaysForOldVersions(t *testing.T) {
	base := map[string]any{"emails": map[string]any{"invoice": map[string]any{"body": "today"}}}
	old := map[string]any{"emails": map[string]any{"invoice": map[string]any{"body": "then"}}}
	got := restoredPayload(base, nil, old)
	if emailsOf(got)["invoice"].Body != "then" {
		t.Errorf("restore brings the old wording back: %v", got["emails"])
	}
	if emailsOf(restoredPayload(base, nil, map[string]any{}))["invoice"].Body != "today" {
		t.Error("a version from before emails keeps today's wording")
	}
	if emailsOf(base)["invoice"].Body != "today" {
		t.Error("a restore only makes a draft, it never edits the document it started from")
	}
}

func TestStarterHasEmails(t *testing.T) {
	if _, ok := Starter()["emails"].(map[string]any); !ok {
		t.Error("the starter document has an emails part")
	}
}

func TestCheckPartsEmails(t *testing.T) {
	k := invoiceKind(t)
	in := DraftInput{Emails: &map[string]EmailTemplate{"invoice": {k.Subject, "Own words."}}}
	if in.empty() {
		t.Error("a save with only emails is not empty")
	}
	parts, bad := checkParts(in)
	if len(bad) != 0 {
		t.Fatal(bad)
	}
	patch, _ := parts["emails"].(map[string]any)
	if s, _ := patch["invoice"].(map[string]any); s["body"] != "Own words." {
		t.Errorf("parts %v", parts)
	}
}

func TestEmailKindsForTheScreen(t *testing.T) {
	infos := emailKindInfos()
	if len(infos) != len(emailKinds) || infos[0].Key != "invoice" || infos[0].DefaultBody == "" || infos[0].Title == "" || infos[0].When == "" {
		t.Fatalf("infos %+v", infos)
	}
	if len(infos[0].Placeholders) != len(invoiceKind(t).Details) || infos[0].Placeholders[0].Name != "customer_name" || infos[0].Placeholders[0].Label != "Customer name" {
		t.Errorf("placeholders %+v", infos[0].Placeholders)
	}
}

// ---- sending and previewing ----------------------------------------------------------------------------

func published(t *testing.T, sub, body string) *Service {
	t.Helper()
	s := NewService(nil, "", nil).WithPreview(nil, "https://shop.example", "")
	e := map[string]any{}
	if sub != "" {
		e["subject"] = sub
	}
	if body != "" {
		e["body"] = body
	}
	s.publishedPayload = func(context.Context) (map[string]any, bool, error) {
		return map[string]any{"emails": map[string]any{"invoice": e}}, true, nil
	}
	return s
}

var sendValues = map[string]string{
	"customer_name": "Harpreet Kaur", "invoice_number": "NRV/26-27/00001", "invoice_date": "14 Nov 2026", "total": "₹1,499",
	"brand": "NORAVE", "reply_line": "If anything on it looks wrong, reply to this email.",
}

func TestCustomerEmailUsesThePublishedWording(t *testing.T) {
	s := published(t, "Receipt {invoice_number}", "Dear {customer_name}, here is {total}.\n\n[Shop](/products)")
	subject, html, text, err := s.CustomerEmail(context.Background(), "invoice", sendValues, "NORAVE", "care@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if subject != "Receipt NRV/26-27/00001" || !strings.Contains(html, "Dear Harpreet Kaur, here is ₹1,499.") || !strings.Contains(html, `href="https://shop.example/products"`) {
		t.Errorf("subject %q\n%s", subject, html)
	}
	if !strings.Contains(text, "Shop (https://shop.example/products)") || !strings.Contains(html, "care@example.com") {
		t.Errorf("text %q", text)
	}
}

func TestCustomerEmailDefaultKeepsToday(t *testing.T) {
	s := published(t, "", "")
	subject, html, text, err := s.CustomerEmail(context.Background(), "invoice", sendValues, "NORAVE", "")
	if err != nil {
		t.Fatal(err)
	}
	if subject != "Your NORAVE invoice NRV/26-27/00001" {
		t.Errorf("subject %q", subject)
	}
	wantText := "Hello Harpreet Kaur,\n\nYour invoice NRV/26-27/00001 dated 14 Nov 2026 for ₹1,499 is attached.\n\nIf anything on it looks wrong, reply to this email.\n\nThank you,\nNORAVE"
	if !strings.HasPrefix(text, "◆\nNORAVÉ\n\n"+wantText) {
		t.Errorf("text %q", text)
	}
	if strings.Contains(html, "—") || !strings.Contains(html, "Thank you,<br>NORAVE") {
		t.Errorf("html %s", html)
	}
	// No buyer name and no reply address: no gap, no stray punctuation.
	v := map[string]string{"invoice_number": "N/1", "invoice_date": "1 Jan 2026", "total": "₹10", "brand": "NORAVE"}
	_, _, text, _ = s.CustomerEmail(context.Background(), "invoice", v, "NORAVE", "")
	if !strings.HasPrefix(text, "◆\nNORAVÉ\n\n"+"Hello,\n\nYour invoice N/1 dated 1 Jan 2026 for ₹10 is attached.\n\nThank you,\nNORAVE") {
		t.Errorf("text %q", text)
	}
}

func TestCustomerEmailFallsBackOnAStaleOrUnreadableTemplate(t *testing.T) {
	k := invoiceKind(t)
	cases := map[string]*Service{
		"detail no longer in the list": published(t, "Order {order_id}", ""),
		"fails today's rules":          published(t, "", "# Heading"),
		"subject with a newline":       published(t, "a\nb", ""),
	}
	unread := NewService(nil, "", nil)
	unread.publishedPayload = func(context.Context) (map[string]any, bool, error) { return nil, false, errors.New("db down") }
	cases["cannot be read"] = unread
	for name, s := range cases {
		subject, html, text, err := s.CustomerEmail(context.Background(), "invoice", sendValues, "NORAVE", "")
		if err != nil {
			t.Fatalf("%s: a failed read never blocks a send: %v", name, err)
		}
		if subject != "Your NORAVE invoice NRV/26-27/00001" || strings.Contains(subject+html+text, "{") {
			t.Errorf("%s: wanted the default wording, got %q", name, subject)
		}
	}
	// Only the stale field falls back? No: the whole kind does, so a customer never gets half of each.
	_ = k
}

func TestCustomerEmailUnknownKind(t *testing.T) {
	if _, _, _, err := published(t, "", "").CustomerEmail(context.Background(), "nope", nil, "", ""); err == nil {
		t.Error("an unknown kind is an error")
	}
}

func TestPreviewEmail(t *testing.T) {
	s := published(t, "", "")
	out, err := s.PreviewEmail(EmailDraft{Kind: "invoice", Subject: "Hi {customer_name}", Body: "Hello {customer_name}.\n\n[a](/products)"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Subject != "Hi Harpreet Kaur" || !strings.Contains(out.HTML, "Hello Harpreet Kaur.") || !strings.Contains(out.HTML, "https://shop.example/products") || out.Text == "" {
		t.Errorf("preview %+v", out)
	}
	again, _ := s.PreviewEmail(EmailDraft{Kind: "invoice", Subject: "Hi {customer_name}", Body: "Hello {customer_name}.\n\n[a](/products)"})
	if *again != *out {
		t.Error("the preview of the same words is the same bytes")
	}
	_, err = s.PreviewEmail(EmailDraft{Kind: "invoice", Subject: "x", Body: "{order_id}"})
	var p *httpapi.Problem
	if !errors.As(err, &p) || p.Status != http.StatusUnprocessableEntity || p.Fields["emails.invoice.body"] == "" {
		t.Errorf("a refused draft is a 422 with the field: %v", err)
	}
	if _, err = s.PreviewEmail(EmailDraft{Kind: "nope", Subject: "x", Body: "y"}); err == nil {
		t.Error("unknown kind")
	}
}

type fakeSender struct{ sent []mail.Message }

func (f *fakeSender) Send(_ context.Context, m mail.Message) (string, error) {
	f.sent = append(f.sent, m)
	return "id", nil
}

func testService(t *testing.T, sender mail.Sender, count int64) (*Service, *[]string) {
	t.Helper()
	s := published(t, "", "")
	s.WithMailer(func(context.Context) (Mailer, error) {
		return Mailer{Sender: sender, From: "NORAVE <a@example.com>"}, nil
	})
	var logged []string
	s.emailTestCount = func(context.Context, string, time.Time) (int64, error) { return count, nil }
	s.emailTestLog = func(_ context.Context, _ Actor, kind, masked string) error {
		logged = append(logged, kind+" "+masked)
		return nil
	}
	return s, &logged
}

func TestSendEmailTestGoesToTheSignedInPersonOnly(t *testing.T) {
	f := &fakeSender{}
	s, logged := testService(t, f, 0)
	res, err := s.SendEmailTest(context.Background(), Actor{ID: "u1", Name: "Owner"}, "owner@example.com", EmailDraft{Kind: "invoice", Subject: "Hi {customer_name}", Body: "Hello."})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 || f.sent[0].To != "owner@example.com" || f.sent[0].Subject != "Test: Hi Harpreet Kaur" || f.sent[0].HTML == "" || f.sent[0].Text == "" || f.sent[0].From == "" {
		t.Fatalf("sent %+v", f.sent)
	}
	if res.SentTo != "o***@example.com" || len(*logged) != 1 || (*logged)[0] != "invoice o***@example.com" {
		t.Errorf("result %+v, logged %v", res, *logged)
	}
}

func TestSendEmailTestRefusals(t *testing.T) {
	good := EmailDraft{Kind: "invoice", Subject: "s", Body: "b"}
	status := func(err error) (int, string) {
		var p *httpapi.Problem
		if errors.As(err, &p) {
			return p.Status, p.Code
		}
		return 0, ""
	}
	// Not set up.
	s, _ := testService(t, nil, 0)
	if _, err := s.SendEmailTest(context.Background(), Actor{ID: "u1"}, "o@example.com", good); err == nil {
		t.Error("no sender")
	} else if st, code := status(err); st != http.StatusConflict || code != "EMAIL_NOT_SET_UP" || strings.Contains(err.Error(), "PDF") {
		t.Errorf("not set up: %d %s %v", st, code, err)
	}
	// Five already this hour.
	f := &fakeSender{}
	s, _ = testService(t, f, 5)
	if _, err := s.SendEmailTest(context.Background(), Actor{ID: "u1"}, "o@example.com", good); err == nil {
		t.Error("the sixth test in an hour is refused")
	} else if st, code := status(err); st != http.StatusTooManyRequests || code != "TOO_MANY_EMAILS" || !strings.Contains(err.Error(), "5") {
		t.Errorf("limit: %d %s %v", st, code, err)
	}
	if len(f.sent) != 0 {
		t.Error("nothing is sent over the limit")
	}
	// A refused draft sends nothing.
	s, _ = testService(t, f, 0)
	if _, err := s.SendEmailTest(context.Background(), Actor{ID: "u1"}, "o@example.com", EmailDraft{Kind: "invoice", Subject: "s", Body: "{nope}"}); err == nil || len(f.sent) != 0 {
		t.Errorf("refused draft: %v", err)
	}
	// No address on the account.
	if _, err := s.SendEmailTest(context.Background(), Actor{ID: "u1"}, " ", good); err == nil {
		t.Error("no address")
	}
}

func emailRouter(s *Service, p *auth.Principal) http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.WithPrincipal(req.Context(), p)))
		})
	})
	h := &handler{s: s}
	r.Post("/site/emails/preview", h.emailPreview)
	r.Post("/site/emails/test", h.emailTest)
	return r
}

func post(h http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestEmailHandlers(t *testing.T) {
	f := &fakeSender{}
	s, _ := testService(t, f, 0)
	h := emailRouter(s, &auth.Principal{StaffID: "u1", FullName: "Owner", Email: "owner@example.com"})

	rec := post(h, "/site/emails/preview", `{"kind":"invoice","subject":"Hi","body":"Hello {customer_name}."}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Hello Harpreet Kaur.") {
		t.Errorf("preview %d %s", rec.Code, rec.Body)
	}
	rec = post(h, "/site/emails/preview", `{"kind":"invoice","subject":"Hi","body":"{nope}"}`)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), "emails.invoice.body") {
		t.Errorf("refused preview %d %s", rec.Code, rec.Body)
	}
	// An address in the request is not something the endpoint knows: it is refused, never used.
	rec = post(h, "/site/emails/test", `{"kind":"invoice","subject":"Hi","body":"Hello.","to":"x@evil.example"}`)
	if rec.Code != 400 || len(f.sent) != 0 {
		t.Errorf("a request with an address: %d sent %d", rec.Code, len(f.sent))
	}
	rec = post(h, "/site/emails/test", `{"kind":"invoice","subject":"Hi","body":"Hello."}`)
	if rec.Code != 200 || len(f.sent) != 1 || f.sent[0].To != "owner@example.com" || !strings.Contains(rec.Body.String(), "o***@example.com") {
		t.Errorf("test %d %s sent %+v", rec.Code, rec.Body, f.sent)
	}
	if strings.Contains(rec.Body.String(), "owner@example.com") {
		t.Error("the answer shows the address masked only")
	}
	// A person with no address on the account.
	noMail := emailRouter(s, &auth.Principal{StaffID: "u2", FullName: "No Mail"})
	if rec = post(noMail, "/site/emails/test", `{"kind":"invoice","subject":"Hi","body":"Hello."}`); rec.Code == 200 {
		t.Errorf("no address: %d", rec.Code)
	}
}

func TestLimitEmailPreview(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	h := func(id string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limitEmailPreview()(ok).ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), &auth.Principal{StaffID: id})))
		})
	}
	_ = h
	lim := limitEmailPreview()(ok)
	call := func(id string) int {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{StaffID: id}))
		rec := httptest.NewRecorder()
		lim.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := 0; i < emailPreviewsPerMin; i++ {
		if c := call("u1"); c != 200 {
			t.Fatalf("call %d = %d", i, c)
		}
	}
	if c := call("u1"); c != 429 {
		t.Errorf("over the limit = %d", c)
	}
	if c := call("u2"); c != 200 {
		t.Errorf("another person has their own count: %d", c)
	}
}
