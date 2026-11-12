package app_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// secretValue is a recognisable plain value. If it shows up in a list, an
// error body, the audit log or a log line, a test fails.
func secretValue(e *env) string { return "S3cret-" + e.run + "-VALUE-0042" }

func vaultName(e *env, tail string) string { return "test-" + e.run + "-" + tail }

// owner joins an owner who has also opened the step up window.
func (e *env) owner() *person {
	e.t.Helper()
	p := e.join(auth.RoleOwner)
	e.stepUp(p, p.b)
	return p
}

func noValue(t *testing.T, what string, r *resp, values ...string) {
	t.Helper()
	for _, v := range values {
		if v != "" && bytes.Contains(r.body, []byte(v)) {
			t.Fatalf("%s: the answer holds a secret value: %s", what, r.body)
		}
	}
}

func createRecord(t *testing.T, p *person, name, value, notes string) string {
	t.Helper()
	r := p.b.post("/v1/vault", map[string]string{"name": name, "category": "Logins", "value": value, "notes": notes})
	if r.code != 201 || r.str("id") == "" {
		t.Fatalf("create %s: %d %s", name, r.code, r.body)
	}
	return r.str("id")
}

func TestVaultCreateListRevealUpdateDelete(t *testing.T) {
	e := newEnv(t)
	o := e.owner()
	val, notes := secretValue(e), "Recovery phone is the shop landline "+e.run
	name := vaultName(e, "gmail")

	r := o.b.post("/v1/vault", map[string]string{"name": name, "category": "Logins", "value": val, "notes": notes})
	if r.code != 201 || r.str("name") != name || r.str("category") != "Logins" || r.str("updated_by_name") != o.name {
		t.Fatalf("create: %d %s", r.code, r.body)
	}
	if r.json["has_notes"] != true || r.json["hint"] != nil || r.json["last_revealed_at"] != nil {
		t.Fatalf("create summary: %s", r.body)
	}
	noValue(t, "create", r, val, notes)
	id := r.str("id")

	// The list shows the record without any value.
	list := o.b.get("/v1/vault?q=" + name)
	if list.code != 200 || len(list.json["items"].([]any)) != 1 {
		t.Fatalf("list: %d %s", list.code, list.body)
	}
	noValue(t, "list", list, val, notes)
	if cats, _ := list.json["categories"].([]any); len(cats) == 0 {
		t.Fatalf("categories missing: %s", list.body)
	}
	if byCat := o.b.get("/v1/vault?category=NoSuchCategory-" + e.run); len(byCat.json["items"].([]any)) != 0 {
		t.Fatalf("category filter: %s", byCat.body)
	}
	if search := o.b.get("/v1/vault?q=%25"); search.code != 200 {
		t.Fatalf("a percent sign is a literal search: %d", search.code)
	}

	// Name taken: 409, no value in the body.
	dup := o.b.post("/v1/vault", map[string]string{"name": name, "value": "another-" + val})
	if dup.code != 409 || dup.errCode() != "NAME_TAKEN" {
		t.Fatalf("duplicate: %d %s", dup.code, dup.body)
	}
	noValue(t, "duplicate", dup, val, "another-"+val)

	updatedAt := func() time.Time {
		t.Helper()
		var at time.Time
		if err := e.mig.QueryRow(context.Background(), `SELECT updated_at FROM vault.items WHERE id = $1::uuid`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	beforeReveal := updatedAt()

	// Reveal needs a fresh code.
	fresh := e.signIn(o)
	if x := fresh.post("/v1/vault/"+id+"/reveal", nil); x.code != 403 || x.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("reveal without step up: %d %s", x.code, x.body)
	}
	noValue(t, "reveal refused", o.b.get("/v1/vault"), val)
	e.stepUp(o, fresh)
	rev := fresh.post("/v1/vault/"+id+"/reveal", nil)
	if rev.code != 200 || rev.str("value") != val || rev.str("notes") != notes {
		t.Fatalf("reveal: %d %s", rev.code, rev.body)
	}
	if cc := rev.header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("a reveal must not be cached, Cache-Control = %q", cc)
	}
	after := o.b.get("/v1/vault?q=" + name)
	item := after.json["items"].([]any)[0].(map[string]any)
	if item["last_revealed_by_name"] != o.name || item["last_revealed_at"] == nil {
		t.Fatalf("last revealed not shown: %v", item)
	}

	if got := updatedAt(); !got.Equal(beforeReveal) {
		t.Fatalf("revealing must not change updated_at: %v became %v", beforeReveal, got)
	}

	// The reveal is audited with the name only.
	var n int
	var afterJSON string
	err := e.mig.QueryRow(context.Background(), `SELECT count(*), coalesce(max("after"::text), '') FROM admin.audit_log
		WHERE action = 'vault.revealed' AND entity_id = $1 AND actor_id = $2::uuid`, id, o.id).Scan(&n, &afterJSON)
	if err != nil || n != 1 || !strings.Contains(afterJSON, name) || strings.Contains(afterJSON, val) {
		t.Fatalf("reveal audit: n=%d after=%s err=%v", n, afterJSON, err)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND ("before"::text LIKE '%' || $2 || '%' OR "after"::text LIKE '%' || $2 || '%')`, id, val) != 0 {
		t.Fatal("no audit row may hold the value")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'vault.created' AND entity_id = $1`, id) != 1 {
		t.Fatal("create must be audited")
	}

	// Rename re-encrypts with the new name bound: the value still reveals.
	newName := vaultName(e, "gmail-main")
	up := o.b.patch("/v1/vault/"+id, map[string]string{"name": newName})
	if up.code != 200 || up.str("name") != newName {
		t.Fatalf("rename: %d %s", up.code, up.body)
	}
	if !updatedAt().After(beforeReveal) {
		t.Fatal("a real change must still move updated_at")
	}
	if rev := o.b.post("/v1/vault/"+id+"/reveal", nil); rev.code != 200 || rev.str("value") != val || rev.str("notes") != notes {
		t.Fatalf("reveal after rename: %d %s", rev.code, rev.body)
	}
	// A new value, kept notes, then notes cleared, and an empty value keeps the value.
	val2 := val + "-v2"
	if up := o.b.patch("/v1/vault/"+id, map[string]string{"value": val2}); up.code != 200 {
		t.Fatalf("new value: %d %s", up.code, up.body)
	}
	noValue(t, "update", o.b.get("/v1/vault"), val, val2)
	if up := o.b.patch("/v1/vault/"+id, map[string]string{"value": "", "category": "Banking"}); up.code != 200 || up.str("category") != "Banking" {
		t.Fatalf("keep value: %d %s", up.code, up.body)
	}
	if rev := o.b.post("/v1/vault/"+id+"/reveal", nil); rev.str("value") != val2 || rev.str("notes") != notes {
		t.Fatalf("value and notes after update: %s", rev.body)
	}
	// An empty notes string and a missing notes key both keep the notes.
	if up := o.b.patch("/v1/vault/"+id, map[string]string{"notes": ""}); up.code != 200 || up.json["has_notes"] != true {
		t.Fatalf("empty notes must keep them: %d %s", up.code, up.body)
	}
	if rev := o.b.post("/v1/vault/"+id+"/reveal", nil); rev.str("notes") != notes {
		t.Fatalf("notes after an empty string: %s", rev.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'vault.updated' AND entity_id = $1 AND "after"::text LIKE '%notes%'`, id) != 0 {
		t.Fatal("keeping the notes must not be audited as a notes change")
	}
	// "notes": null removes them for good.
	if up := o.b.patch("/v1/vault/"+id, map[string]any{"notes": nil}); up.code != 200 || up.json["has_notes"] != false {
		t.Fatalf("clear notes: %d %s", up.code, up.body)
	}
	if rev := o.b.post("/v1/vault/"+id+"/reveal", nil); rev.str("value") != val2 || rev.str("notes") != "" {
		t.Fatalf("after clearing notes: %s", rev.body)
	}
	if e.queryInt(`SELECT count(*) FROM vault.items WHERE id = $1::uuid AND notes_ciphertext IS NULL AND notes_nonce IS NULL`, id) != 1 {
		t.Fatal("clearing the notes must remove the stored ciphertext and nonce")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'vault.updated' AND entity_id = $1 AND "after"::text LIKE '%notes%'`, id) != 1 {
		t.Fatal("clearing the notes must be audited with notes as the changed field")
	}
	// Renaming onto another record's name is refused.
	other := createRecord(t, o, vaultName(e, "other"), "x-"+val, "")
	if x := o.b.patch("/v1/vault/"+other, map[string]string{"name": newName}); x.code != 409 || x.errCode() != "NAME_TAKEN" {
		t.Fatalf("rename onto a taken name: %d %s", x.code, x.body)
	}
	changed := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'vault.updated' AND entity_id = $1`, id)
	if changed != 4 {
		t.Fatalf("each real change is audited once, got %d", changed)
	}
	if o.b.patch("/v1/vault/"+id, map[string]string{"category": "Banking"}).code != 200 || e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'vault.updated' AND entity_id = $1`, id) != changed {
		t.Fatal("a change that changes nothing must not be audited")
	}

	// Too large, blank and unknown ids.
	big := o.b.post("/v1/vault", map[string]string{"name": vaultName(e, "big"), "value": strings.Repeat("a", 8*1024+1)})
	if big.code != 413 || big.errCode() != "VALUE_TOO_LARGE" {
		t.Fatalf("too large: %d %s", big.code, big.errCode())
	}
	if blank := o.b.post("/v1/vault", map[string]string{"name": "  ", "value": "v"}); blank.code != 400 {
		t.Fatalf("blank name: %d", blank.code)
	}
	if x := o.b.post("/v1/vault/0190c1a2-0000-7000-8000-000000000001/reveal", nil); x.code != 404 {
		t.Fatalf("unknown id: %d", x.code)
	}
	if x := o.b.post("/v1/vault/not-an-id/reveal", nil); x.code != 404 {
		t.Fatalf("bad id: %d", x.code)
	}

	// Delete hides it.
	if d := o.b.del("/v1/vault/" + id); d.code != 204 {
		t.Fatalf("delete: %d %s", d.code, d.body)
	}
	if d := o.b.del("/v1/vault/" + id); d.code != 404 {
		t.Fatalf("second delete: %d", d.code)
	}
	if x := o.b.post("/v1/vault/"+id+"/reveal", nil); x.code != 404 {
		t.Fatalf("reveal after delete: %d", x.code)
	}
	if l := o.b.get("/v1/vault?q=" + newName); len(l.json["items"].([]any)) != 0 {
		t.Fatalf("deleted record still listed: %s", l.body)
	}
	// The name is free again.
	createRecord(t, o, newName, "again", "")
}

func TestVaultChangesNeedStepUp(t *testing.T) {
	e := newEnv(t)
	o := e.join(auth.RoleOwner) // no step up yet
	for name, call := range map[string]func() *resp{
		"create": func() *resp { return o.b.post("/v1/vault", map[string]string{"name": vaultName(e, "x"), "value": "v"}) },
		"update": func() *resp {
			return o.b.patch("/v1/vault/0190c1a2-0000-7000-8000-000000000001", map[string]string{"name": "n"})
		},
		"delete": func() *resp { return o.b.del("/v1/vault/0190c1a2-0000-7000-8000-000000000001") },
		"reveal": func() *resp { return o.b.post("/v1/vault/0190c1a2-0000-7000-8000-000000000001/reveal", nil) },
	} {
		if r := call(); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
			t.Errorf("%s without step up: %d %s", name, r.code, r.body)
		}
	}
	// Reading the list needs no code.
	if r := o.b.get("/v1/vault"); r.code != 200 {
		t.Fatalf("owner list: %d", r.code)
	}
	if e.queryInt(`SELECT count(*) FROM vault.items WHERE name = $1`, vaultName(e, "x")) != 0 {
		t.Fatal("a refused create must not write")
	}
}

func TestVaultRefusesEveryoneButOwners(t *testing.T) {
	e := newEnv(t)
	o := e.owner()
	id := createRecord(t, o, vaultName(e, "owner-only"), secretValue(e), "")
	for _, role := range []string{auth.RoleAdmin, auth.RoleEditor, auth.RoleOperations, auth.RoleFinance, auth.RoleViewer} {
		p := e.join(role)
		e.stepUp(p, p.b) // even with a fresh code the role decides first
		calls := map[string]*resp{
			"list":   p.b.get("/v1/vault"),
			"create": p.b.post("/v1/vault", map[string]string{"name": vaultName(e, "no-"+role), "value": "v"}),
			"update": p.b.patch("/v1/vault/"+id, map[string]string{"name": vaultName(e, "renamed-"+role)}),
			"delete": p.b.del("/v1/vault/" + id),
			"reveal": p.b.post("/v1/vault/"+id+"/reveal", nil),
		}
		for name, r := range calls {
			if r.code != 403 || r.errCode() != "FORBIDDEN" {
				t.Errorf("%s %s: %d %s", role, name, r.code, r.body)
			}
			noValue(t, role+" "+name, r, secretValue(e))
		}
	}
	if e.queryInt(`SELECT count(*) FROM vault.items WHERE id = $1::uuid AND deleted_at IS NULL AND name = $2`, id, vaultName(e, "owner-only")) != 1 {
		t.Fatal("a refused change must not touch the record")
	}
	// Signed out.
	if r := e.newBrowser().get("/v1/vault"); r.code != 401 {
		t.Fatalf("signed out: %d", r.code)
	}
}

func TestVaultRevealLimitIsThirtyAnHour(t *testing.T) {
	e := newEnv(t)
	o := e.owner()
	id := createRecord(t, o, vaultName(e, "busy"), secretValue(e), "")
	for i := 1; i <= 30; i++ {
		if r := o.b.post("/v1/vault/"+id+"/reveal", nil); r.code != 200 {
			t.Fatalf("reveal %d: %d %s", i, r.code, r.body)
		}
	}
	r := o.b.post("/v1/vault/"+id+"/reveal", nil)
	if r.code != 429 || r.errCode() != "RATE_LIMITED" || r.header.Get("Retry-After") == "" {
		t.Fatalf("31st reveal: %d %s", r.code, r.body)
	}
	noValue(t, "limited reveal", r, secretValue(e))
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'vault.revealed' AND actor_id = $1::uuid`, o.id) != 30 {
		t.Fatal("only the 30 allowed reveals are audited")
	}
	// Another owner has their own allowance.
	o2 := e.owner()
	if r := o2.b.post("/v1/vault/"+id+"/reveal", nil); r.code != 200 {
		t.Fatalf("second owner: %d %s", r.code, r.body)
	}
}

func TestVaultCiphertextIsBoundToItsRow(t *testing.T) {
	e := newEnv(t)
	o := e.owner()
	valA, valB := secretValue(e)+"-A", secretValue(e)+"-B"
	a := createRecord(t, o, vaultName(e, "row-a"), valA, "")
	b := createRecord(t, o, vaultName(e, "row-b"), valB, "")

	var raw []byte
	if err := e.mig.QueryRow(context.Background(), `SELECT value_ciphertext FROM vault.items WHERE id = $1::uuid`, a).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(valA)) {
		t.Fatal("the stored value is not encrypted")
	}
	// Copy B's whole encrypted value (and its data key) onto A's row: it must not open there.
	e.exec(`UPDATE vault.items SET value_ciphertext = s.value_ciphertext, value_nonce = s.value_nonce,
		wrapped_key = s.wrapped_key, wrapped_key_nonce = s.wrapped_key_nonce FROM vault.items s
		WHERE vault.items.id = $1::uuid AND s.id = $2::uuid`, a, b)
	r := o.b.post("/v1/vault/"+a+"/reveal", nil)
	if r.code != 500 || r.errCode() != "INTERNAL" {
		t.Fatalf("a ciphertext moved to another row must not open: %d %s", r.code, r.body)
	}
	noValue(t, "moved ciphertext", r, valA, valB)
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'vault.revealed' AND entity_id = $1`, a) != 0 {
		t.Fatal("a failed reveal must not be audited as a reveal")
	}
	// Renaming the row behind the service's back breaks it as well.
	e.exec(`UPDATE vault.items SET name = name || '-x' WHERE id = $1::uuid`, b)
	if r := o.b.post("/v1/vault/"+b+"/reveal", nil); r.code != 500 {
		t.Fatalf("a row renamed without re-encrypting must not open: %d %s", r.code, r.body)
	}
}

func TestVaultScrubberRedactsARevealedValue(t *testing.T) {
	e := newEnv(t)
	o := e.owner()
	val := secretValue(e) + "-scrub"
	// Insert the row straight into the database with a value sealed by the crypto
	// package, so nothing on the create path has registered the value with the scrubber.
	id, err := crypto.NewID()
	if err != nil {
		t.Fatal(err)
	}
	name := vaultName(e, "scrub")
	sealed, err := crypto.SealItem(e.cfg.VaultMasterKey, id, name, []byte(val), nil)
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO vault.items (id, kind, name, category, value_ciphertext, value_nonce, wrapped_key, wrapped_key_nonce, key_version, created_by, updated_by)
		VALUES ($1::uuid, 'record', $2, 'Logins', $3, $4, $5, $6, $7, $8::uuid, $8::uuid)`,
		id, name, sealed.ValueCiphertext, sealed.ValueNonce, sealed.WrappedKey, sealed.WrappedKeyNonce, sealed.KeyVersion, o.id)
	line := fmt.Sprintf("handler failed with %s inside", val)
	if got := logging.Scrub(line); got != line {
		t.Fatalf("the value must not be known to the scrubber before it is revealed: %q", got)
	}
	if r := o.b.post("/v1/vault/"+id+"/reveal", nil); r.code != 200 || r.str("value") != val {
		t.Fatalf("reveal: %d %s", r.code, r.body)
	}
	if got := logging.Scrub(line); strings.Contains(got, val) || !strings.Contains(got, "[redacted]") {
		t.Fatalf("a revealed value logged by mistake must be redacted: %q", got)
	}
}

func TestVaultRoutesAnswer503WithoutKeys(t *testing.T) {
	e := newEnv(t)
	owner := e.owner()
	admin := e.join(auth.RoleAdmin)
	off := e.withoutVaultKeys()
	for _, c := range []struct {
		who  *person
		path string
		want int
	}{{owner, "/v1/vault", 503}, {owner, "/v1/integrations", 503}, {admin, "/v1/vault", 403}, {admin, "/v1/integrations", 503}} {
		r := off.as(c.who).get(c.path)
		if r.code != c.want || (c.want == 503 && r.errCode() != "VAULT_NOT_CONFIGURED") {
			t.Errorf("%s %s without keys: %d %s", c.who.role, c.path, r.code, r.body)
		}
	}
	if r := off.as(owner).get("/v1/system/status"); r.code != 200 {
		t.Fatalf("everything else keeps working: %d", r.code)
	}
	if r := off.as(owner).get("/v1/auth/config"); r.code != 200 {
		t.Fatalf("auth config keeps working: %d", r.code)
	}
}
