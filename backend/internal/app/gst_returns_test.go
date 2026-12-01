package app_test

import (
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// GST returns (13c-6): owners, admins and finance see a month; downloading its files asks for a fresh 2FA code and
// is written in the audit log; the other roles are refused.
func TestGSTReturnsHTTP(t *testing.T) {
	e := newEnv(t)
	owner, admin, finance := e.join(auth.RoleOwner), e.join(auth.RoleAdmin), e.join(auth.RoleFinance)
	editor, operations, viewer := e.join(auth.RoleEditor), e.join(auth.RoleOperations), e.join(auth.RoleViewer)
	month := time.Now().In(time.FixedZone("IST", 19800)).Format("2006-01")

	for _, p := range []*person{editor, operations, viewer} {
		if r := p.b.get("/v1/finance/gst-returns?month=" + month); r.code != 403 {
			t.Errorf("%s sees GST returns: %d", p.role, r.code)
		}
		if r := p.b.get("/v1/finance/gst-returns/download?month=" + month); r.code != 403 {
			t.Errorf("%s downloads GST returns: %d", p.role, r.code)
		}
	}
	for _, p := range []*person{owner, admin, finance} {
		r := p.b.get("/v1/finance/gst-returns?month=" + month)
		if r.code != 200 || r.str("month") != month || r.json["b2cs"] == nil || r.json["docs"] == nil || r.json["gstr3b"] == nil {
			t.Errorf("%s month: %d %s", p.role, r.code, r.body)
		}
	}
	for _, bad := range []string{"", "2026-13", "2024-12", "2099-01", "Dec"} {
		if r := owner.b.get("/v1/finance/gst-returns?month=" + bad); r.code != 400 {
			t.Errorf("month %q: %d", bad, r.code)
		}
	}

	if r := finance.b.get("/v1/finance/gst-returns/download?month=" + month); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Errorf("download without a fresh code: %d %s", r.code, r.errCode())
	}
	e.stepUp(finance, finance.b)
	r := finance.b.get("/v1/finance/gst-returns/download?month=" + month)
	if r.code != 200 || r.header.Get("Content-Type") != "application/zip" || len(r.body) < 100 {
		t.Fatalf("download: %d %s", r.code, r.header.Get("Content-Type"))
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'gst_return.downloaded' AND actor_id = $1::uuid AND entity_id = $2`, finance.id, month); n != 1 {
		t.Errorf("the download is audited once, found %d", n)
	}
}
