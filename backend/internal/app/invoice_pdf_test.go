package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// fakeMailer stands in for Resend: off until ready, then it keeps what it was asked to send.
type fakeMailer struct {
	mu    sync.Mutex
	ready bool
	fail  error
	sent  []mail.Message
}

func (f *fakeMailer) mailer(context.Context) (invoice.Mailer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.ready {
		return invoice.Mailer{}, nil
	}
	return invoice.Mailer{Sender: f, From: "NORAVE <test@example.invalid>"}, nil
}

func (f *fakeMailer) Send(_ context.Context, m mail.Message) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return "", f.fail
	}
	f.sent = append(f.sent, m)
	return "em_test", nil
}

func (f *fakeMailer) set(ready bool, fail error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ready, f.fail = ready, fail
}

func (f *fakeMailer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

func hexSum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func TestInvoicePDFAndEmail(t *testing.T) {
	e := newEnv(t)
	prefix := e.sellerPrefix()
	fy := gst.FinancialYear(time.Now())
	e.invoiceCleanup(e.snapCounter(prefix, fy))
	owner, finance := e.join(auth.RoleOwner), e.join(auth.RoleFinance)
	editor, viewer := e.join(auth.RoleEditor), e.join(auth.RoleViewer)
	mem := e.store.(*memStore)
	_, bucket := e.media.Private()

	d := finance.b.post("/v1/finance/invoices", e.invoiceForm("Pdf Buyer", "07"))
	if d.code != 201 {
		t.Fatalf("create: %d %s", d.code, d.body)
	}
	id := d.str("id")
	if r := finance.b.get("/v1/finance/invoices/" + id + "/pdf"); r.code != 409 || r.errCode() != "NOT_ISSUED" {
		t.Fatalf("a draft printed: %d %s", r.code, r.body)
	}
	iss := finance.b.post("/v1/finance/invoices/"+id+"/issue", nil)
	if iss.code != 200 {
		t.Fatalf("issue: %d %s", iss.code, iss.body)
	}
	number := iss.str("number")

	var original []byte
	t.Run("stored once when issued and downloaded as the same file", func(t *testing.T) {
		key := e.queryStr(`SELECT coalesce(pdf_key, '') FROM finance.invoices WHERE id = $1`, id)
		stored := e.queryStr(`SELECT coalesce(pdf_sha256, '') FROM finance.invoices WHERE id = $1`, id)
		if key != "invoices/"+fy+"/"+id+".pdf" || len(stored) != 64 || !mem.has(bucket, key) {
			t.Fatalf("not stored at issue: key %q sha %q", key, stored)
		}
		for _, p := range []*person{editor, viewer} {
			if r := p.b.get("/v1/finance/invoices/" + id + "/pdf"); r.code != 403 {
				t.Errorf("%s download: %d", p.role, r.code)
			}
		}
		if r := e.newBrowser().get("/v1/finance/invoices/" + id + "/pdf"); r.code != 401 {
			t.Errorf("signed out: %d", r.code)
		}
		r := owner.b.get("/v1/finance/invoices/" + id + "/pdf")
		if r.code != 200 || r.header.Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(r.body, []byte("%PDF-")) {
			t.Fatalf("download: %d %q", r.code, r.header.Get("Content-Type"))
		}
		want := `attachment; filename="` + strings.ReplaceAll(number, "/", "-") + `.pdf"`
		if r.header.Get("Content-Disposition") != want || !strings.Contains(r.header.Get("Cache-Control"), "no-store") {
			t.Errorf("headers: %q %q", r.header.Get("Content-Disposition"), r.header.Get("Cache-Control"))
		}
		if hexSum(r.body) != stored {
			t.Fatal("the download is not the stored original")
		}
		original = r.body
		if v := finance.b.get("/v1/finance/invoices/" + id + "/pdf?view=1"); !strings.HasPrefix(v.header.Get("Content-Disposition"), "inline;") || !bytes.Equal(v.body, original) {
			t.Errorf("view: %q", v.header.Get("Content-Disposition"))
		}
		// The stored file goes missing: it is printed again, matches the fingerprint and is put back.
		if err := mem.Delete(context.Background(), bucket, key); err != nil {
			t.Fatal(err)
		}
		if again := owner.b.get("/v1/finance/invoices/" + id + "/pdf"); again.code != 200 || !bytes.Equal(again.body, original) {
			t.Fatalf("printed again: %d, same bytes %v", again.code, bytes.Equal(again.body, original))
		}
		if !mem.has(bucket, key) {
			t.Error("the reprint was not stored back")
		}
		if n := e.queryInt(`SELECT count(*) FROM finance.invoice_events WHERE invoice_id = $1 AND kind = 'downloaded'`, id); n != 3 {
			t.Errorf("downloads in history: %d", n)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'invoice.downloaded' AND entity_id = $1`, id); n != 3 {
			t.Errorf("downloads in audit: %d", n)
		}
	})

	t.Run("email needs Resend, a good address and the right role", func(t *testing.T) {
		if g := owner.b.get("/v1/finance/invoices/" + id); g.json["email_ready"] != false {
			t.Fatalf("email_ready before set up: %v", g.json["email_ready"])
		}
		to := e.testEmail()
		if r := owner.b.post("/v1/finance/invoices/"+id+"/email", map[string]string{"to": to}); r.code != 409 || r.errCode() != "EMAIL_NOT_SET_UP" {
			t.Fatalf("not set up: %d %s", r.code, r.body)
		}
		e.mailer.set(true, nil)
		if g := owner.b.get("/v1/finance/invoices/" + id); g.json["email_ready"] != true {
			t.Fatalf("email_ready after set up: %v", g.json["email_ready"])
		}
		if r := editor.b.post("/v1/finance/invoices/"+id+"/email", map[string]string{"to": to}); r.code != 403 {
			t.Errorf("editor email: %d", r.code)
		}
		if r := owner.b.post("/v1/finance/invoices/"+id+"/email", map[string]string{"to": "not an address"}); r.code != 422 || r.str("error", "fields", "to") == "" {
			t.Errorf("bad address: %d %s", r.code, r.body)
		}
		r := finance.b.post("/v1/finance/invoices/"+id+"/email", map[string]string{"to": strings.ToUpper(to)})
		if r.code != 200 || e.mailer.count() != 1 {
			t.Fatalf("send: %d %s", r.code, r.body)
		}
		m := e.mailer.sent[0]
		if m.To != to || !strings.Contains(m.Subject, number) || len(m.Attachments) != 1 || !bytes.Equal(m.Attachments[0].Content, original) {
			t.Errorf("message: to %q subject %q", m.To, m.Subject)
		}
		masked := invoice.MaskEmail(to)
		if body := string(r.body); !strings.Contains(body, "Emailed to "+masked) || strings.Contains(body, to) {
			t.Errorf("history must hold the masked address only: %s", body)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'invoice.emailed' AND entity_id = $1 AND after->>'to' = $2`, id, masked); n != 1 {
			t.Errorf("audit: %d", n)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND after::text LIKE '%' || $2 || '%'`, id, to); n != 0 {
			t.Error("the full address reached the audit log")
		}
	})

	t.Run("Resend refusing and too many emails", func(t *testing.T) {
		to := e.testEmail()
		e.mailer.set(true, &mail.RejectedError{Reason: "The example.invalid domain is not verified."})
		if r := owner.b.post("/v1/finance/invoices/"+id+"/email", map[string]string{"to": to}); r.code != 422 || r.errCode() != "EMAIL_REFUSED" {
			t.Errorf("refused: %d %s", r.code, r.body)
		}
		e.mailer.set(true, mail.ErrUnreachable)
		if r := owner.b.post("/v1/finance/invoices/"+id+"/email", map[string]string{"to": to}); r.code != 503 {
			t.Errorf("unreachable: %d %s", r.code, r.body)
		}
		if n := e.queryInt(`SELECT count(*) FROM finance.invoice_events WHERE invoice_id = $1 AND kind = 'emailed'`, id); n != 1 {
			t.Errorf("a failed send was written in the history: %d", n)
		}
		e.mailer.set(true, nil)
		for i := 0; i < 4; i++ {
			if r := owner.b.post("/v1/finance/invoices/"+id+"/email", map[string]string{"to": to}); r.code != 200 {
				t.Fatalf("send %d: %d %s", i+2, r.code, r.body)
			}
		}
		if r := owner.b.post("/v1/finance/invoices/"+id+"/email", map[string]string{"to": to}); r.code != 429 || r.errCode() != "TOO_MANY_EMAILS" {
			t.Errorf("sixth in an hour: %d %s", r.code, r.body)
		}
	})

	t.Run("a cancelled invoice still downloads but is not emailed", func(t *testing.T) {
		if r := finance.b.post("/v1/finance/invoices/"+id+"/cancel", map[string]string{"reason": "Test cancel"}); r.code != 200 {
			t.Fatalf("cancel: %d %s", r.code, r.body)
		}
		if r := owner.b.get("/v1/finance/invoices/" + id + "/pdf"); r.code != 200 || !bytes.Equal(r.body, original) {
			t.Errorf("cancelled download: %d", r.code)
		}
		if r := owner.b.post("/v1/finance/invoices/"+id+"/email", map[string]string{"to": e.testEmail()}); r.code != 409 {
			t.Errorf("cancelled email: %d %s", r.code, r.body)
		}
	})
}
