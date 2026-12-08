package app_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestCampaignPeopleHTTP (15c): who may add people to a campaign, adding a Notify me list and a file with its preview,
// people already there, removing one person or a group, copying from another campaign, and a person removed from
// People or a campaign deleted taking its people with it. Audit rows never hold an address.
func TestCampaignPeopleHTTP(t *testing.T) {
	p := newPeopleEnv(t)
	e := p.e
	owner, editor, viewer, finance := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleViewer), e.join(auth.RoleFinance)
	t.Cleanup(func() { e.exec(`DELETE FROM content.campaigns WHERE title LIKE $1::text || '%'`, e.prefix) })

	emailA, emailC := "test-"+e.run+"-a@example.invalid", "test-"+e.run+"-c@example.invalid"
	a := p.person("+919000000001", emailA, true)
	b := p.person("+919000000002", "", false)
	c := p.person("", emailC, true)
	for _, who := range []string{a, b, c} {
		p.join(who, "product", p.product, time.Now())
	}

	r := owner.b.post("/v1/campaigns", map[string]any{"title": e.prefix + "Import"})
	mustCode(t, "make", r, 201, "")
	x, version := r.str("id"), int(r.num("version"))
	r = owner.b.post("/v1/campaigns", map[string]any{"title": e.prefix + "Copy"})
	mustCode(t, "make second", r, 201, "")
	y := r.str("id")
	base := "/v1/campaigns/" + x + "/people"

	// Everyone who sees campaigns sees the counts; only owners and admins add people or see who they are.
	r = editor.b.get(base + "/summary")
	mustCode(t, "editor counts", r, 200, "")
	if boolAt(r, "can_manage") {
		t.Error("an editor was told they may add people")
	}
	mustCode(t, "viewer counts", viewer.b.get(base+"/summary"), 200, "")
	mustCode(t, "finance counts", finance.b.get(base+"/summary"), 403, "")
	mustCode(t, "editor list", editor.b.get(base), 403, "FORBIDDEN")
	mustCode(t, "editor add", editor.b.post(base+"/lists", map[string]any{"kind": "product", "ref": p.product}), 403, "FORBIDDEN")
	mustCode(t, "editor file", upload(editor.b, base+"/file/preview", "a.csv", "email\n"+emailA), 403, "FORBIDDEN")
	mustCode(t, "gone campaign", owner.b.get("/v1/campaigns/0193b6e0-0000-7000-8000-00000000dead/people/summary"), 404, "NOT_FOUND")

	// The Notify me list offers only the people who said yes.
	r = owner.b.get(base + "/sources")
	mustCode(t, "sources", r, 200, "")
	var list map[string]any
	for _, it := range r.arr("items") {
		if m := it.(map[string]any); m["ref"] == p.product {
			list = m
		}
	}
	if list == nil || list["people"] != float64(2) || list["label"] != "Notify me: Test People Hat "+e.run {
		t.Fatalf("product list in sources: %v", list)
	}
	mustCode(t, "bad kind", owner.b.post(base+"/lists", map[string]any{"kind": "everyone"}), 422, "VALIDATION")
	mustCode(t, "self copy", owner.b.post(base+"/lists", map[string]any{"kind": "campaign", "ref": x}), 422, "VALIDATION")
	r = owner.b.post(base+"/lists", map[string]any{"kind": "product", "ref": p.product})
	mustCode(t, "add list", r, 200, "")
	if r.num("added") != 2 || r.num("audience", "total") != 2 {
		t.Fatalf("add list: %s", r.body)
	}
	r = owner.b.post(base+"/lists", map[string]any{"kind": "product", "ref": p.product})
	if r.code != 200 || r.num("added") != 0 || r.num("already") != 2 {
		t.Errorf("add list twice: %d %s", r.code, r.body)
	}

	// A file: a, already here; Ravi twice, joined; b by number, a NORAVÉ person; a line with nothing to read.
	ravi := "test-" + e.run + "-ravi@example.invalid"
	file := "name,email,phone\nAsha," + strings.ToUpper(emailA) + ",\nRavi," + ravi + ",90000 00099\nRavi again,,+91 90000 00099\n,,9000000002\nno contact here,,\n"
	r = upload(owner.b, base+"/file/preview", "Wedding guests.csv", file)
	mustCode(t, "preview", r, 200, "")
	if r.num("found") != 3 || r.num("joined") != 1 || r.num("norave_people") != 2 || r.num("already") != 1 || r.num("new") != 2 ||
		r.num("unread_total") != 1 || r.str("file_name") != "Wedding guests.csv" {
		t.Errorf("preview: %s", r.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM content.campaign_people WHERE campaign_id = $1::uuid`, x); n != 2 {
		t.Errorf("the preview saved something: %d rows", n)
	}
	mustCode(t, "excel", upload(owner.b, base+"/file/preview", "guests.xlsx", "PK\x03\x04"), 422, "FILE_UNREADABLE")
	r = upload(owner.b, base+"/file", "Wedding guests.csv", file)
	mustCode(t, "import", r, 200, "")
	if r.num("added") != 2 || r.num("audience", "total") != 4 || len(r.arr("audience", "groups")) != 2 {
		t.Fatalf("import: %s", r.body)
	}

	// The list hides addresses and finds a name; one person and one group come off.
	r = owner.b.get(base + "?q=ravi")
	mustCode(t, "search", r, 200, "")
	if r.num("total") != 1 {
		t.Fatalf("search ravi: %s", r.body)
	}
	got := r.arr("items")[0].(map[string]any)
	if got["email"] != "t•••@example.invalid" || got["phone"] != "+91 90••• ••099" || got["norave_person"] != false {
		t.Errorf("ravi: %v", got)
	}
	mustCode(t, "editor remove", editor.b.del(base+"/"+got["id"].(string)), 403, "FORBIDDEN")
	r = owner.b.del(base + "/" + got["id"].(string))
	if r.code != 200 || r.num("total") != 3 {
		t.Errorf("remove ravi: %d %s", r.code, r.body)
	}
	mustCode(t, "remove twice", owner.b.del(base+"/"+got["id"].(string)), 404, "NOT_FOUND")
	r = owner.b.del(base + "?source=product&ref=" + p.product)
	if r.code != 200 || r.num("total") != 1 {
		t.Errorf("remove group: %d %s", r.code, r.body)
	}

	// Another campaign copies the person left (b), then b is removed from People and leaves both.
	r = owner.b.post("/v1/campaigns/"+y+"/people/lists", map[string]any{"kind": "campaign", "ref": x})
	if r.code != 200 || r.num("added") != 1 {
		t.Fatalf("copy: %d %s", r.code, r.body)
	}
	e.stepUp(owner, owner.b)
	mustCode(t, "remove person", owner.b.del("/v1/people/"+b), 204, "")
	if n := e.queryInt(`SELECT count(*) FROM content.campaign_people WHERE customer_id = $1::uuid`, b); n != 0 {
		t.Errorf("a removed person is still on %d campaigns", n)
	}

	// A merge moves the campaign links to the account kept: d (a number, no account) is on both campaigns, the account
	// only on x, so x keeps one link and y's link moves.
	d := p.person("+919000000003", "", false)
	var acc string
	if err := p.store.QueryRow(ctxBackground(), `INSERT INTO commerce.customers (email, contact_ok, signed_up_at) VALUES ($1::citext, true, now()) RETURNING id::text`,
		"test-"+e.run+"-acc@example.invalid").Scan(&acc); err != nil {
		t.Fatalf("seed an account: %v", err)
	}
	p.people = append(p.people, acc)
	mustCode(t, "file d and acc", upload(owner.b, base+"/file", "two.txt", "9000000003\ntest-"+e.run+"-acc@example.invalid\n"), 200, "")
	mustCode(t, "file d", upload(owner.b, "/v1/campaigns/"+y+"/people/file", "one.txt", "9000000003\n"), 200, "")
	mustCode(t, "merge", owner.b.post("/v1/people/"+d+"/merge", map[string]any{"into": acc}), 200, "")
	if n := e.queryInt(`SELECT count(*) FROM content.campaign_people WHERE customer_id = $1::uuid`, d); n != 0 {
		t.Errorf("the merged record is still on %d campaigns", n)
	}
	if n := e.queryInt(`SELECT count(*) FROM content.campaign_people WHERE customer_id = $1::uuid AND campaign_id = ANY($2::uuid[])`, acc, []string{x, y}); n != 2 {
		t.Errorf("the account is on %d of the two campaigns, want 2", n)
	}

	// Someone a file brought in who shops later becomes a link the next time people are added, so forgetting reaches
	// them; the daily job does the same for every campaign.
	late := "test-" + e.run + "-late@example.invalid"
	mustCode(t, "file late", upload(owner.b, "/v1/campaigns/"+y+"/people/file", "late.txt", late+"\n"), 200, "")
	lateID := p.person("", late, false)
	mustCode(t, "add after", owner.b.post("/v1/campaigns/"+y+"/people/lists", map[string]any{"kind": "product", "ref": p.product}), 200, "")
	if n := e.queryInt(`SELECT count(*) FROM content.campaign_people WHERE campaign_id = $1::uuid AND customer_id = $2::uuid AND email IS NULL`, y, lateID); n != 1 {
		t.Errorf("the late shopper is linked %d times, want 1", n)
	}
	if n := e.queryInt(`SELECT count(*) FROM content.campaign_people WHERE email = $1::citext`, late); n != 0 {
		t.Errorf("the late shopper's email is still kept %d times", n)
	}

	// Deleting the campaign takes its people with it.
	mustCode(t, "add again", owner.b.post(base+"/lists", map[string]any{"kind": "product", "ref": p.product}), 200, "")
	mustCode(t, "delete", owner.b.call("DELETE", fmt.Sprintf("/v1/campaigns/%s?version=%d", x, version), nil), 204, "")
	if n := e.queryInt(`SELECT count(*) FROM content.campaign_people WHERE campaign_id = $1::uuid`, x); n != 0 {
		t.Errorf("a deleted campaign kept %d people", n)
	}

	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action IN ('campaign.people_added', 'campaign.people_removed')`, x); n != 6 {
		t.Errorf("audit rows: %d, want 6", n)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = ANY($1::text[]) AND (after::text LIKE '%example.invalid%' OR before::text LIKE '%example.invalid%')`, []string{x, y}); n != 0 {
		t.Errorf("%d audit rows hold an address", n)
	}
}
