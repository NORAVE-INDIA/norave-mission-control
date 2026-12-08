package app_test

import (
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// TestCampaignCalendarHTTP (15e): the Calendar tab's month for every role that sees campaigns; each member's own
// private calendar link, answered once, read by a calendar app with no session, made again (the old one stops),
// ended for good by a change of role or status or a new password, and turned off. Every change of a link is audited.
func TestCampaignCalendarHTTP(t *testing.T) {
	e := newEnv(t)
	owner, viewer, finance := e.join(auth.RoleOwner), e.join(auth.RoleViewer), e.join(auth.RoleFinance)
	t.Cleanup(func() { e.exec(`DELETE FROM content.campaigns WHERE title LIKE $1::text || '%'`, e.prefix) })

	now := e.clk.Now().In(gst.IST)
	month := now.Format("2006-01")
	first := month + "-01"
	title := e.prefix + "Calendar, winter"
	mustCode(t, "make", owner.b.post("/v1/campaigns", map[string]any{"title": title, "starts_on": first, "ends_on": first}), 201, "")
	mustCode(t, "make undated", owner.b.post("/v1/campaigns", map[string]any{"title": e.prefix + "Undated"}), 201, "")

	// The month: the dated campaign is there, the undated one is not.
	r := viewer.b.get("/v1/campaigns/calendar?month=" + month)
	mustCode(t, "viewer month", r, 200, "")
	if !strings.Contains(string(r.body), title) || strings.Contains(string(r.body), e.prefix+"Undated") {
		t.Fatalf("month: %s", r.body)
	}
	if r.str("month") != month {
		t.Fatalf("month = %q", r.str("month"))
	}
	mustCode(t, "this month by default", viewer.b.get("/v1/campaigns/calendar"), 200, "")
	mustCode(t, "a bad month", viewer.b.get("/v1/campaigns/calendar?month=2026-13"), 422, "VALIDATION")
	mustCode(t, "finance does not see campaigns", finance.b.get("/v1/campaigns/calendar"), 403, "")
	mustCode(t, "finance has no link", finance.b.post("/v1/campaigns/calendar/link", nil), 403, "")

	// A link: off at first, then made; the answer holds the link once.
	if r := viewer.b.get("/v1/campaigns/calendar/link"); r.code != 200 || strings.Contains(string(r.body), `"on":true`) {
		t.Fatalf("link before: %d %s", r.code, r.body)
	}
	r = viewer.b.post("/v1/campaigns/calendar/link", nil)
	mustCode(t, "make a link", r, 200, "")
	link := r.str("url")
	if !strings.HasPrefix(link, e.baseURL+"/v1/calendar/") || !strings.HasSuffix(link, ".ics") {
		t.Fatalf("link = %q", link)
	}
	path := strings.TrimPrefix(link, e.baseURL)
	if r := viewer.b.get("/v1/campaigns/calendar/link"); r.str("url") != "" || !strings.Contains(string(r.body), `"on":true`) {
		t.Fatalf("the link must be shown only once: %s", r.body)
	}

	// A calendar app reads it with no session.
	anon := e.newBrowser()
	r = anon.get(path)
	mustCode(t, "read the calendar", r, 200, "")
	body := string(r.body)
	if ct := r.header.Get("Content-Type"); ct != "text/calendar; charset=utf-8" {
		t.Fatalf("content type %q", ct)
	}
	if r.header.Get("Cache-Control") != "private, no-cache" || r.header.Get("ETag") == "" {
		t.Fatalf("cache %q, etag %q", r.header.Get("Cache-Control"), r.header.Get("ETag"))
	}
	// Asked again with its ETag while nothing changed: "not changed", no body.
	if again := anon.call("GET", path, nil, withHeader("If-None-Match", r.header.Get("ETag"))); again.code != 304 || len(again.body) != 0 {
		t.Fatalf("again: %d %q", again.code, again.body)
	}
	wantTitle := strings.ReplaceAll(title, ",", `\,`)
	if !strings.Contains(body, "BEGIN:VCALENDAR\r\n") || !strings.Contains(strings.ReplaceAll(body, "\r\n ", ""), wantTitle) || !strings.Contains(body, "campaigns\r\n") {
		t.Fatalf("calendar:\n%s", body)
	}
	if r := viewer.b.get("/v1/campaigns/calendar/link"); r.str("read_at") == "" {
		t.Fatalf("the read is not noted: %s", r.body)
	}

	// Odd links read as gone.
	for _, bad := range []string{"/v1/calendar/short.ics", strings.TrimSuffix(path, ".ics") + ".txt", strings.TrimSuffix(path, ".ics"), "/v1/calendar/" + strings.Repeat("A", 43) + ".ics"} {
		mustCode(t, "odd link "+bad, anon.get(bad), 404, "NOT_FOUND")
	}

	// Made again: the old link stops at once.
	r = viewer.b.post("/v1/campaigns/calendar/link", nil)
	mustCode(t, "make again", r, 200, "")
	fresh := strings.TrimPrefix(r.str("url"), e.baseURL)
	if fresh == path {
		t.Fatal("the new link is the old one")
	}
	mustCode(t, "the old link", anon.get(path), 404, "NOT_FOUND")
	mustCode(t, "the new link", anon.get(fresh), 200, "")

	// The link follows the member: a change of role or status, or a new password, ends it for good (as it ends
	// connected apps); a new one works again.
	ends := func(label, change string) {
		t.Helper()
		e.exec(change, viewer.id)
		mustCode(t, "after "+label, anon.get(fresh), 404, "NOT_FOUND")
		if r := viewer.b.get("/v1/campaigns/calendar/link"); r.code == 200 && strings.Contains(string(r.body), `"on":true`) {
			t.Fatalf("the link must be off after %s: %s", label, r.body)
		}
	}
	remake := func(label string) {
		t.Helper()
		r := viewer.b.post("/v1/campaigns/calendar/link", nil)
		mustCode(t, "make after "+label, r, 200, "")
		fresh = strings.TrimPrefix(r.str("url"), e.baseURL)
		mustCode(t, "the link after "+label, anon.get(fresh), 200, "")
	}
	ends("the role changed", `UPDATE admin.staff_users SET role = 'finance' WHERE id = $1::uuid`)
	e.exec(`UPDATE admin.staff_users SET role = 'viewer' WHERE id = $1::uuid`, viewer.id)
	mustCode(t, "the role back is not enough", anon.get(fresh), 404, "NOT_FOUND")
	remake("the role changed")
	ends("the member was disabled", `UPDATE admin.staff_users SET status = 'disabled' WHERE id = $1::uuid`)
	e.exec(`UPDATE admin.staff_users SET status = 'active' WHERE id = $1::uuid`, viewer.id)
	mustCode(t, "active again is not enough", anon.get(fresh), 404, "NOT_FOUND")
	remake("the member was disabled")
	ends("a new password", `UPDATE admin.staff_users SET password_changed_at = now() WHERE id = $1::uuid`)
	remake("a new password")

	// Each member has only their own link: turning one off leaves the others.
	r = owner.b.post("/v1/campaigns/calendar/link", nil)
	mustCode(t, "owner's own link", r, 200, "")
	ownerPath := strings.TrimPrefix(r.str("url"), e.baseURL)
	mustCode(t, "turn off", viewer.b.del("/v1/campaigns/calendar/link"), 200, "")
	mustCode(t, "after it was turned off", anon.get(fresh), 404, "NOT_FOUND")
	mustCode(t, "the owner's still works", anon.get(ownerPath), 200, "")
	mustCode(t, "turn off twice", viewer.b.del("/v1/campaigns/calendar/link"), 200, "")

	var made, removed int
	if err := e.pool.QueryRow(ctxBackground(), `SELECT count(*) FILTER (WHERE action = 'campaign.calendar_link_made'),
		count(*) FILTER (WHERE action = 'campaign.calendar_link_removed') FROM admin.audit_log WHERE actor_id = $1::uuid`, viewer.id).Scan(&made, &removed); err != nil {
		t.Fatal(err)
	}
	if made != 5 || removed != 1 {
		t.Fatalf("audit: made %d, removed %d", made, removed)
	}
}
