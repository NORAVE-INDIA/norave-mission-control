package app_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/campaigns"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
)

// emailIn finds one email of a campaign's email list by its subject.
func emailIn(t *testing.T, r *resp, subject string) map[string]any {
	t.Helper()
	for _, it := range r.arr("emails") {
		if m := it.(map[string]any); m["subject"] == subject {
			return m
		}
	}
	t.Fatalf("no email %q in %s", subject, r.body)
	return nil
}

// TestCampaignEmailsHTTP (15d): who may write, test and send a campaign's emails; a draft saved, previewed, tested,
// sent now (handed to the store with only the people who said yes to offers), stopped (the store told), sent later
// and called back, the worker handing over an email whose time came, the send log with hidden addresses, the people
// download behind a fresh code, and a campaign with an email going out refused deletion. Audit rows hold no address.
func TestCampaignEmailsHTTP(t *testing.T) {
	p := newPeopleEnv(t)
	e := p.e
	owner, editor, viewer, finance := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleViewer), e.join(auth.RoleFinance)
	t.Cleanup(func() { e.exec(`DELETE FROM content.campaigns WHERE title LIKE $1::text || '%'`, e.prefix) })

	// yes: said yes to offers with a real address; no: no yes; fake: a yes but an address that cannot get email.
	yesEmail := "test-" + e.run + "-yes@example.com"
	seed := func(phone, email string, offers bool) string {
		t.Helper()
		var id string
		if err := p.store.QueryRow(ctxBackground(), `INSERT INTO commerce.customers (phone, email, full_name, contact_ok, offers_ok, offers_ok_at)
			VALUES (NULLIF($1::text, ''), $2::citext, 'Asha Test', true, $3::boolean, now()) RETURNING id::text`, phone, email, offers).Scan(&id); err != nil {
			t.Fatalf("seed a person: %v", err)
		}
		p.people = append(p.people, id)
		return id
	}
	yes := seed("+919000000011", yesEmail, true)
	no := seed("+919000000012", "test-"+e.run+"-no@example.com", false)
	fake := seed("", "test-"+e.run+"-fake@example.invalid", true)
	for _, who := range []string{yes, no, fake} {
		p.join(who, "product", p.product, time.Now())
	}
	r := owner.b.post("/v1/campaigns", map[string]any{"title": e.prefix + "Mail"})
	mustCode(t, "make", r, 201, "")
	id, version := r.str("id"), int(r.num("version"))
	base := "/v1/campaigns/" + id + "/emails"
	mustCode(t, "add people", owner.b.post("/v1/campaigns/"+id+"/people/lists", map[string]any{"kind": "product", "ref": p.product}), 200, "")

	// Everyone who sees campaigns sees the emails; the reach counts only the yes with a real address.
	r = viewer.b.get(base)
	mustCode(t, "viewer list", r, 200, "")
	if r.num("reach") != 1 || r.num("left_out") != 2 || boolAt(r, "can_edit") || boolAt(r, "can_send") || boolAt(r, "can_see_log") || !boolAt(r, "team_only") {
		t.Errorf("viewer list: %s", r.body)
	}
	if r.str("defaults", "subject") != e.prefix+"Mail" || !strings.HasPrefix(r.str("defaults", "body"), "{first_name},") {
		t.Errorf("defaults: %s", r.body)
	}
	mustCode(t, "finance list", finance.b.get(base), 403, "")
	draft := map[string]any{"subject": "First look", "body": "{first_name}, the new hat is here.", "button_label": "See it", "button_path": "/shop"}
	mustCode(t, "viewer save", viewer.b.post(base, draft), 403, "FORBIDDEN")

	// An editor writes, checks and previews; bad words come back on their field.
	mustCode(t, "label without a path", editor.b.post(base, map[string]any{"subject": "x", "body": "y", "button_label": "Go"}), 422, "VALIDATION")
	r = editor.b.post(base, map[string]any{"subject": "Hi", "body": "{last_name} is not a word we fill"})
	if r.code != 422 || r.field("body") == "" {
		t.Errorf("unknown placeholder: %d %s", r.code, r.body)
	}
	mustCode(t, "outside link", editor.b.post(base, map[string]any{"subject": "x", "body": "y", "button_label": "Go", "button_path": "//evil.example"}), 422, "VALIDATION")
	r = editor.b.post(base, draft)
	mustCode(t, "editor save", r, 201, "")
	em := emailIn(t, r, "First look")
	eid := em["id"].(string)
	if em["state"] != "draft" || boolAt(r, "can_send") {
		t.Errorf("saved draft: %s", r.body)
	}
	draft["subject"] = "First look, again"
	r = editor.b.put(base+"/"+eid, draft)
	mustCode(t, "edit draft", r, 200, "")
	emailIn(t, r, "First look, again")
	r = viewer.b.post(base+"/preview", draft)
	mustCode(t, "viewer preview", r, 200, "")
	if r.str("html") == "" {
		t.Errorf("preview: %s", r.body)
	}
	calls := e.fake.messageCalls()
	if len(calls) == 0 || !strings.Contains(calls[len(calls)-1], `"full_name":"Meher"`) {
		t.Errorf("the preview did not reach the store with the sample name: %v", calls)
	}

	// A test goes to the member's own address only; an email key must be set up first.
	mustCode(t, "viewer test", viewer.b.post(base+"/test", draft), 403, "FORBIDDEN")
	e.mailer.set(false, nil)
	mustCode(t, "no email key", editor.b.post(base+"/test", draft), 409, "EMAIL_NOT_SET_UP")
	e.mailer.set(true, nil)
	sent := e.mailer.count()
	withTo := map[string]any{"subject": draft["subject"], "body": draft["body"], "to": "someone@example.com"}
	mustCode(t, "an address from the request", editor.b.post(base+"/test", withTo), 400, "")
	mustCode(t, "editor test", editor.b.post(base+"/test", draft), 200, "")
	if e.mailer.count() != sent+1 || e.mailer.sent[sent].To != editor.email || !strings.HasPrefix(e.mailer.sent[sent].Subject, "Test: ") {
		t.Errorf("the test went to %d people", e.mailer.count()-sent)
	}

	// Only owners and admins send. Sent now, the store gets the email with only the yes.
	mustCode(t, "editor send", editor.b.post(base+"/"+eid+"/send", map[string]any{}), 403, "FORBIDDEN")
	mustCode(t, "send in the past", owner.b.post(base+"/"+eid+"/send", map[string]any{"send_at": time.Now().Add(-time.Hour)}), 422, "VALIDATION")
	before := len(e.fake.messageCalls())
	r = owner.b.post(base+"/"+eid+"/send", map[string]any{})
	mustCode(t, "send now", r, 200, "")
	if em = emailIn(t, r, "First look, again"); em["state"] != "sent" || em["people"] != float64(1) {
		t.Errorf("sent email: %v", em)
	}
	calls = e.fake.messageCalls()
	if len(calls) != before+1 || !strings.HasPrefix(calls[before], "/internal/v1/messages/email ") {
		t.Fatalf("the store was not handed the email: %v", calls[before:])
	}
	var handed struct {
		ID      string   `json:"id"`
		Channel string   `json:"channel"`
		Code    string   `json:"code"`
		People  []string `json:"people"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(calls[before], "/internal/v1/messages/email ")), &handed); err != nil {
		t.Fatal(err)
	}
	if handed.ID != eid || handed.Channel != "offers" || handed.Code == "" || len(handed.People) != 1 || handed.People[0] != yes {
		t.Errorf("handed over: %+v", handed)
	}
	mustCode(t, "edit a sent email", owner.b.put(base+"/"+eid, draft), 409, "")
	mustCode(t, "delete a sent email", owner.b.del(base+"/"+eid), 409, "")

	// The send log: the store's rows (one sent, one still waiting), addresses partly hidden, for people.manage only.
	if _, err := p.store.Exec(ctxBackground(), `INSERT INTO commerce.campaign_emails (id, campaign_id, channel, subject, body, code) VALUES ($1::uuid, $2::uuid, 'offers', 'x', 'y', 'test-code')`, eid, id); err != nil {
		t.Fatalf("seed the store's email: %v", err)
	}
	t.Cleanup(func() {
		_, _ = p.store.Exec(ctxBackground(), `DELETE FROM commerce.campaign_emails WHERE id = $1::uuid`, eid)
	})
	if _, err := p.store.Exec(ctxBackground(), `INSERT INTO commerce.message_sends (email_id, customer_id, joined_at, status, sent_at) VALUES ($1::uuid, $2::uuid, now(), 'sent', now()), ($1::uuid, $3::uuid, now(), 'queued', NULL)`, eid, yes, no); err != nil {
		t.Fatalf("seed a send: %v", err)
	}
	mustCode(t, "delete the campaign while it goes out", owner.b.del(fmt.Sprintf("/v1/campaigns/%s?version=%d", id, version)), 409, "EMAILS_GOING")
	mustCode(t, "editor log", editor.b.get(base+"/"+eid+"/log"), 403, "FORBIDDEN")
	r = owner.b.get(base + "/" + eid + "/log")
	mustCode(t, "owner log", r, 200, "")
	if r.num("total") != 2 || strings.Contains(string(r.body), yesEmail) || !strings.Contains(string(r.body), "@example.com") {
		t.Errorf("send log: %s", r.body)
	}
	r = owner.b.get(base)
	if em = emailIn(t, r, "First look, again"); em["sent"] != float64(1) || em["waiting"] != float64(1) {
		t.Errorf("sent counts: %s", r.body)
	}

	// Stop while the store is down: the stop holds, the campaign is kept until the store hears, and the worker tells it.
	mustCode(t, "editor stop", editor.b.post(base+"/"+eid+"/stop", nil), 403, "FORBIDDEN")
	before = len(e.fake.messageCalls())
	e.fake.setStatus(503)
	r = owner.b.post(base+"/"+eid+"/stop", nil)
	mustCode(t, "stop", r, 200, "")
	if em = emailIn(t, r, "First look, again"); em["state"] != "stopped" {
		t.Errorf("stopped: %v", em)
	}
	told := `SELECT count(*) FROM content.campaign_emails WHERE id = $1::uuid AND stop_told_at IS NOT NULL`
	if n := e.queryInt(told, eid); n != 0 {
		t.Error("a stop the store never heard was marked as told")
	}
	mustCode(t, "stop twice", owner.b.post(base+"/"+eid+"/stop", nil), 409, "NOT_GOING")
	mustCode(t, "delete the campaign before the store hears the stop", owner.b.del(fmt.Sprintf("/v1/campaigns/%s?version=%d", id, version)), 409, "EMAILS_GOING")
	e.fake.setStatus(0)
	client, err := outbox.NewClient(e.fake.srv.URL, []outbox.Key{{ID: "k1", Key: []byte(testHMACKey)}}, nil, e.clk.Now)
	if err != nil {
		t.Fatal(err)
	}
	if err := campaigns.RunDue(ctxBackground(), e.pool, client.Post); err != nil {
		t.Fatalf("run due for the stop: %v", err)
	}
	if calls = e.fake.messageCalls(); len(calls) != before+1 || !strings.Contains(calls[before], `"call_off":true`) {
		t.Errorf("the store was not told to stop: %v", calls[before:])
	}
	if n := e.queryInt(told, eid); n != 1 {
		t.Error("the stop was not marked as told")
	}

	// Send later, then call back; set again, its time comes and the worker hands it over.
	draft["subject"] = "Second look"
	r = editor.b.post(base, draft)
	mustCode(t, "second draft", r, 201, "")
	sid := emailIn(t, r, "Second look")["id"].(string)
	r = owner.b.post(base+"/"+sid+"/send", map[string]any{"send_at": time.Now().Add(2 * time.Hour)})
	mustCode(t, "send later", r, 200, "")
	if em = emailIn(t, r, "Second look"); em["state"] != "scheduled" {
		t.Errorf("scheduled: %v", em)
	}
	r = owner.b.post(base+"/"+sid+"/call-back", nil)
	mustCode(t, "call back", r, 200, "")
	if em = emailIn(t, r, "Second look"); em["state"] != "draft" {
		t.Errorf("called back: %v", em)
	}
	mustCode(t, "send later again", owner.b.post(base+"/"+sid+"/send", map[string]any{"send_at": time.Now().Add(2 * time.Hour)}), 200, "")
	e.exec(`UPDATE content.campaign_emails SET send_at = now() - interval '1 minute' WHERE id = $1::uuid`, sid)
	mustCode(t, "call back once due", owner.b.post(base+"/"+sid+"/call-back", nil), 409, "")
	if err := campaigns.RunDue(ctxBackground(), e.pool, client.Post); err != nil {
		t.Fatalf("run due: %v", err)
	}
	if n := e.queryInt(`SELECT count(*) FROM content.campaign_emails WHERE id = $1::uuid AND state = 'sent' AND people = 1`, sid); n != 1 {
		t.Error("the worker did not hand over the due email")
	}

	// The people download: owners and admins, behind a fresh code.
	b2 := e.signIn(owner)
	mustCode(t, "download without a fresh code", b2.get("/v1/campaigns/"+id+"/people/export?format=csv"), 403, "STEP_UP_REQUIRED")
	mustCode(t, "editor download", editor.b.get("/v1/campaigns/"+id+"/people/export?format=csv"), 403, "")
	e.stepUp(owner, b2)
	r = b2.get("/v1/campaigns/" + id + "/people/export?format=csv")
	if r.code != 200 || !strings.Contains(string(r.body), "Mobile number") || !strings.Contains(string(r.body), yesEmail) {
		t.Errorf("download: %d %.300s", r.code, r.body)
	}

	// No audit row of the campaign's emails holds a full address.
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1::text AND action LIKE 'campaign.%'
		AND (coalesce(after::text, '') LIKE '%' || $2::text || '%' OR coalesce(after::text, '') LIKE '%' || $3::text || '%')`,
		id, yesEmail, editor.email); n != 0 {
		t.Errorf("%d audit rows hold an address", n)
	}
}
