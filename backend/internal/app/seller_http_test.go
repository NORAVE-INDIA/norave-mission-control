package app_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Seller details through the real router and database. finance.seller_profiles and seller_signatures are
// append only (not even the migrator may delete), so this test cannot clean up after itself. It therefore adds
// as little as it can (two versions and one signature per run), names the trade name "TEST SELLER DEV ONLY" so the
// owner can tell the rows apart, and only checks relative changes: a version goes up by one, a no op stays put.

// sellerPNG is a small see-through picture with a few inked pixels.
func sellerPNG(t *testing.T, ink bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 60, 30))
	if ink {
		for x := 10; x < 50; x++ {
			img.Set(x, 15, color.NRGBA{A: 255})
			img.Set(x, 16, color.NRGBA{A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// uploadSignature posts a file the way the browser does, as multipart.
func uploadSignature(b *browser, method, name string, data []byte) *resp {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("method", method)
	part, _ := w.CreateFormFile("file", name)
	_, _ = part.Write(data)
	_ = w.Close()
	return b.call("POST", "/v1/finance/seller/signatures", nil, func(r *http.Request) {
		r.Header.Set("Content-Type", w.FormDataContentType())
		r.Body = io.NopCloser(bytes.NewReader(body.Bytes()))
		r.ContentLength = int64(body.Len())
	})
}

func TestSellerHTTP(t *testing.T) {
	e := newEnv(t)
	owner, admin, finance := e.join(auth.RoleOwner), e.join(auth.RoleAdmin), e.join(auth.RoleFinance)
	editor, viewer := e.join(auth.RoleEditor), e.join(auth.RoleViewer)
	e.stepUp(owner, owner.b)
	// The run saves a footer of its own so each save is a new version; the last save leaves the footer empty again,
	// so dev invoices end with the default closing line, not this run's text. Versions are never deleted.
	e.resetSellerFooter(owner)

	form := map[string]any{
		"legal_name": "Test Seller Legal", "trade_name": "TEST SELLER DEV ONLY", "gstin": "27AAPFU0939F1ZV",
		"address_line1": "12 Market Road", "city": "Sometown", "pincode": "100001", "email": "test@example.invalid",
		"phone": "9876543210", "series_prefix": "TST", "footer": "test-" + e.run,
	}
	with := func(extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range form {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	// current is the newest version number, 0 when none was ever saved.
	current := func() int {
		r := owner.b.get("/v1/finance/seller")
		mustCode(t, "read seller", r, 200, "")
		if _, ok := r.json["profile"].(map[string]any); !ok {
			return 0
		}
		return int(r.num("profile", "version"))
	}
	savedAudit := func(r *resp) int {
		return e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = 'seller.saved'`, r.header.Get("X-Request-ID"))
	}

	t.Run("roles", func(t *testing.T) {
		for role, p := range map[string]*person{"owner": owner, "admin": admin, "finance": finance} {
			if r := p.b.get("/v1/finance/seller"); r.code != 200 {
				t.Errorf("%s read: %d %s", role, r.code, r.body)
			}
		}
		for role, p := range map[string]*person{"editor": editor, "viewer": viewer} {
			if r := p.b.get("/v1/finance/seller"); r.code != 403 || r.errCode() != "FORBIDDEN" {
				t.Errorf("%s read: %d %s, want 403", role, r.code, r.body)
			}
		}
		// Admin and finance may read but not save. They are refused before the step up check is reached.
		for role, p := range map[string]*person{"admin": admin, "finance": finance, "editor": editor, "viewer": viewer} {
			e.stepUp(p, p.b)
			if r := p.b.put("/v1/finance/seller", form); r.code != 403 || r.errCode() != "FORBIDDEN" {
				t.Errorf("%s save: %d %s, want 403 FORBIDDEN", role, r.code, r.body)
			}
			if r := uploadSignature(p.b, "drawn", "sig.png", sellerPNG(t, true)); r.code != 403 || r.errCode() != "FORBIDDEN" {
				t.Errorf("%s signature: %d %s, want 403 FORBIDDEN", role, r.code, r.body)
			}
		}
		if r := e.newBrowser().get("/v1/finance/seller"); r.code != 401 {
			t.Errorf("signed out: %d", r.code)
		}
	})

	t.Run("the owner needs a fresh code to save", func(t *testing.T) {
		fresh := e.join(auth.RoleOwner) // joined, signed in, no step up yet
		before := current()
		r := fresh.b.put("/v1/finance/seller", form)
		mustCode(t, "save without step up", r, 403, "STEP_UP_REQUIRED")
		if current() != before {
			t.Errorf("a refused save added a version")
		}
	})

	t.Run("a missing signature is refused", func(t *testing.T) {
		before := current()
		r := owner.b.put("/v1/finance/seller", with(map[string]any{"signature_id": "0193b3a0-0000-7000-8000-0000000000ff", "signatory_name": "Test Signer"}))
		mustCode(t, "unknown signature", r, 422, "VALIDATION")
		if r.field("signature_id") == "" {
			t.Errorf("no signature_id message: %s", r.body)
		}
		if current() != before {
			t.Errorf("a refused save added a version")
		}
	})

	t.Run("a bad form is refused with fields", func(t *testing.T) {
		before := current()
		r := owner.b.put("/v1/finance/seller", with(map[string]any{"gstin": "27AAPFU0939F1ZX", "pincode": "012345"}))
		mustCode(t, "bad form", r, 422, "VALIDATION")
		if r.field("gstin") == "" || r.field("pincode") == "" {
			t.Errorf("fields: %s", r.body)
		}
		if current() != before {
			t.Errorf("a refused save added a version")
		}
	})

	t.Run("saving adds a version and the same form again adds nothing", func(t *testing.T) {
		before := current()
		r := owner.b.put("/v1/finance/seller", form)
		mustCode(t, "save", r, 200, "")
		if got := int(r.num("profile", "version")); got != before+1 {
			t.Fatalf("version %d, want %d", got, before+1)
		}
		if r.str("profile", "trade_name") != "TEST SELLER DEV ONLY" || r.str("profile", "created_by_name") != owner.name {
			t.Errorf("saved profile: %s", r.body)
		}
		if n := savedAudit(r); n != 1 {
			t.Errorf("%d seller.saved audit rows, want 1", n)
		}
		again := owner.b.put("/v1/finance/seller", form)
		mustCode(t, "save again", again, 200, "")
		if got := int(again.num("profile", "version")); got != before+1 {
			t.Errorf("version %d after saving the same form, want %d", got, before+1)
		}
		if n := savedAudit(again); n != 0 {
			t.Errorf("a no op save wrote %d audit rows", n)
		}
		if len(again.arr("versions")) < 1 {
			t.Errorf("history: %s", again.body)
		}
	})

	t.Run("a signature is stored, readable and used by a new version", func(t *testing.T) {
		bad := uploadSignature(owner.b, "drawn", "sig.png", []byte("not a picture"))
		mustCode(t, "not a png", bad, 422, "SIGNATURE_REFUSED")
		empty := uploadSignature(owner.b, "drawn", "sig.png", sellerPNG(t, false))
		mustCode(t, "no ink", empty, 422, "SIGNATURE_REFUSED")
		wrong := uploadSignature(owner.b, "scribbled", "sig.png", sellerPNG(t, true))
		mustCode(t, "unknown method", wrong, 400, "VALIDATION")

		up := uploadSignature(owner.b, "drawn", "sig.png", sellerPNG(t, true))
		mustCode(t, "add signature", up, 201, "")
		id := up.str("id")
		if id == "" || up.str("method") != "drawn" || up.num("width") < 1 || up.num("height") < 1 {
			t.Fatalf("signature: %s", up.body)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = 'seller.signature_added'`, up.header.Get("X-Request-ID")); n != 1 {
			t.Errorf("%d signature audit rows, want 1", n)
		}
		img := finance.b.call("GET", "/v1/finance/seller/signatures/"+id, nil)
		if img.code != 200 || img.header.Get("Content-Type") != "image/png" || !bytes.HasPrefix(img.body, []byte("\x89PNG")) {
			t.Fatalf("read back: %d %s", img.code, img.header.Get("Content-Type"))
		}
		if _, err := png.Decode(bytes.NewReader(img.body)); err != nil {
			t.Errorf("the stored signature is not a PNG: %v", err)
		}
		if r := editor.b.call("GET", "/v1/finance/seller/signatures/"+id, nil); r.code != 403 {
			t.Errorf("editor read signature: %d", r.code)
		}
		mustCode(t, "unknown id", owner.b.call("GET", "/v1/finance/seller/signatures/0193b3a0-0000-7000-8000-0000000000fe", nil), 404, "NOT_FOUND")
		mustCode(t, "not an id", owner.b.call("GET", "/v1/finance/seller/signatures/nope", nil), 404, "NOT_FOUND")

		before := current()
		r := owner.b.put("/v1/finance/seller", with(map[string]any{"signature_id": id, "signatory_name": "Test Signer"}))
		mustCode(t, "save with signature", r, 200, "")
		if got := int(r.num("profile", "version")); got != before+1 {
			t.Errorf("version %d, want %d", got, before+1)
		}
		if r.str("profile", "signature", "id") != id {
			t.Errorf("the version does not name the signature: %s", r.body)
		}
		if n := savedAudit(r); n != 1 {
			t.Errorf("%d seller.saved audit rows, want 1", n)
		}
	})
}

// resetSellerFooter leaves the seller's footer empty again after a test saved its own, keeping every other detail
// and the signature, so dev invoices end with the default closing line. Versions are never deleted.
func (e *env) resetSellerFooter(owner *person) {
	e.t.Cleanup(func() {
		r := owner.b.get("/v1/finance/seller")
		prof, ok := r.json["profile"].(map[string]any)
		if !ok || prof["footer"] == "" {
			return
		}
		body := map[string]any{"footer": ""}
		for _, k := range []string{"legal_name", "trade_name", "gstin", "address_line1", "address_line2", "city", "pincode", "email", "phone",
			"logo_asset_id", "signatory_name", "signatory_title", "series_prefix", "terms"} {
			body[k] = prof[k]
		}
		if sig, ok := prof["signature"].(map[string]any); ok {
			body["signature_id"] = sig["id"]
		}
		e.stepUp(owner, owner.b)
		if r := owner.b.put("/v1/finance/seller", body); r.code != 200 {
			e.t.Errorf("leave the footer empty: %d %s", r.code, r.body)
		}
	})
}
