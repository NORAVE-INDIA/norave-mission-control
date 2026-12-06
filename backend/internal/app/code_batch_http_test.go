package app_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Phase 7e2: a batch of one-off codes. Owners and admins make it; each code is the start, a dash and 8 letters and
// numbers without look-alikes; the store reads each code (and never the start) as an ordinary code; the start stays as
// made; the download needs price.change and a fresh code, and is kept in the audit log.
func TestCodeBatchHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor := e.join(auth.RoleOwner), e.join(auth.RoleEditor)
	start := "TESTB" + strings.ToUpper(randHex(3))
	body := func(code string, size any) map[string]any {
		return map[string]any{"code": code, "kind": "percent", "value": 10, "applies_to": "all", "targets": []any{}, "min_order_rupees": 0,
			"max_uses": 1, "max_per_person": 1, "starts_at": nil, "ends_at": nil, "first_order_only": false, "creator": "", "note": "",
			"version": 0, "batch_size": size}
	}
	t.Cleanup(func() {
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM catalog.discount_codes WHERE code = $1`, start)
	})

	if r := editor.b.post("/v1/discounts", body(start, 3)); r.code != 403 {
		t.Errorf("an editor made a batch: %d", r.code)
	}
	if r := owner.b.post("/v1/discounts", body(start+"TOOLONGSTART", 3)); r.code != 400 && r.code != 422 {
		t.Errorf("a start too long for a code: %d %s", r.code, r.body)
	}
	if r := owner.b.post("/v1/discounts", body(start, 501)); r.code != 400 && r.code != 422 {
		t.Errorf("501 codes at once: %d %s", r.code, r.body)
	}
	r := owner.b.post("/v1/discounts", body(start, 3))
	if r.code != 201 {
		t.Fatalf("make a batch: %d %s", r.code, r.body)
	}
	id := r.str("id")

	rows, err := e.mig.Query(context.Background(), `SELECT code FROM catalog.discount_batch_codes WHERE offer_id = $1::uuid ORDER BY code`, id)
	if err != nil {
		t.Fatal(err)
	}
	var made []string
	for rows.Next() {
		var c string
		_ = rows.Scan(&c)
		made = append(made, c)
	}
	rows.Close()
	shape := regexp.MustCompile(`^` + start + `-[ABCDEFGHJKMNPQRSTUVWXYZ23456789]{8}$`)
	if len(made) != 3 {
		t.Fatalf("made %d codes, want 3", len(made))
	}
	for _, c := range made {
		if !shape.MatchString(c) {
			t.Errorf("code %q is not the start, a dash and 8 letters and numbers without look-alikes", c)
		}
	}
	// The store sees each code with the offer's rules, never the start itself.
	if n := e.queryInt(`SELECT count(*)::int FROM catalog_public.discount_codes_v1 WHERE code = ANY($1) AND kind = 'percent' AND value = 1000`, made); n != 3 {
		t.Errorf("the store sees %d of the 3 codes", n)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM catalog_public.discount_codes_v1 WHERE code = $1`, start); n != 0 {
		t.Error("the store can read the batch's start as a code")
	}
	// The start stays as made; the rules may change, for every code at once.
	upd := body(start+"X", nil)
	upd["version"] = 1
	if r := owner.b.call("PUT", "/v1/discounts/"+id, upd); r.code != 400 && r.code != 422 {
		t.Errorf("changing a batch's start: %d %s", r.code, r.body)
	}
	upd = body(start, nil)
	upd["version"], upd["value"] = 1, 20
	if r := owner.b.call("PUT", "/v1/discounts/"+id, upd); r.code != 200 {
		t.Fatalf("change the batch's percent: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM catalog_public.discount_codes_v1 WHERE code = ANY($1) AND value = 2000`, made); n != 3 {
		t.Errorf("%d of 3 codes follow the new percent", n)
	}
	// A single code may not take a batch code's text.
	if r := owner.b.post("/v1/discounts", body(made[0], nil)); r.code != 400 && r.code != 422 {
		t.Errorf("a single code with a batch code's text: %d %s", r.code, r.body)
	}

	// The download: owners and admins, with a fresh code, kept in the audit log.
	file := "/v1/discounts/" + id + "/codes"
	if r := editor.b.get(file); r.code != 403 {
		t.Errorf("an editor downloaded the codes: %d", r.code)
	}
	if r := owner.b.get(file); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Errorf("owner without a fresh code: %d %s", r.code, r.errCode())
	}
	e.stepUp(owner, owner.b)
	got := owner.b.get(file)
	if got.code != 200 || got.header.Get("Content-Type") != "text/csv; charset=utf-8" {
		t.Fatalf("download: %d %s", got.code, got.header.Get("Content-Type"))
	}
	lines := strings.Split(strings.TrimSpace(string(got.body)), "\n")
	if len(lines) != 4 || lines[0] != "Code,Used" || !strings.HasPrefix(lines[1], made[0]+",") {
		t.Errorf("file = %q", got.body)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM admin.audit_log WHERE action = 'discount_code.batch_downloaded' AND entity_id = $1`, id); n != 1 {
		t.Errorf("%d audit rows for the download, want 1", n)
	}
	// The same codes as a PDF and as Markdown (every download comes three ways), each kept in the audit log too.
	if pdf := owner.b.get(file + "?format=pdf"); pdf.code != 200 || !strings.HasPrefix(string(pdf.body), "%PDF") {
		t.Errorf("codes as a PDF: %d", pdf.code)
	}
	if md := owner.b.get(file + "?format=md"); md.code != 200 || !strings.Contains(string(md.body), "| "+made[0]+" |") {
		t.Errorf("codes as Markdown: %d %.300s", md.code, md.body)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM admin.audit_log WHERE action = 'discount_code.batch_downloaded' AND entity_id = $1 AND after->>'format' IN ('pdf', 'md')`, id); n != 2 {
		t.Errorf("%d audit rows for the PDF and Markdown downloads, want 2", n)
	}
}
