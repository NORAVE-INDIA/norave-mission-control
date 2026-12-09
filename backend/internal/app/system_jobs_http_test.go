package app_test

import (
	"context"
	"regexp"
	"testing"
)

// Phase 13a1: a loud job (recurring costs) and a quiet one (upload clean up) failed. The Jobs card shows both to every
// role, the reason only to owners and admins; the owner gets a loud and a quiet dot, keyed so they can be marked seen;
// an editor gets neither and may not mark them.
func TestSystemJobsHTTP(t *testing.T) {
	c := newCatEnv(t)
	reason := c.name("job broke on purpose")
	t.Cleanup(func() {
		if _, err := c.e.mig.Exec(context.Background(), `DELETE FROM admin.job_runs WHERE reason LIKE $1`, c.e.prefix+"%"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	c.e.exec(`INSERT INTO admin.job_runs (job, started_at, ms, outcome, reason) VALUES
		('recurring_costs', now(), 120, 'failed', $1), ('media_cleanup', now(), 80, 'failed', $1)`, reason)
	// The owner's news starts when they joined: before the runs.
	c.e.exec(`UPDATE admin.staff_users SET created_at = now() - interval '10 days' WHERE id = ANY($1::uuid[])`, []string{c.owner.id, c.editor.id})

	job := func(p *person, name string) map[string]any {
		r := p.b.get("/v1/system/jobs")
		mustCode(t, "the jobs card", r, 200, "")
		for _, x := range r.arr("jobs") {
			if m := x.(map[string]any); m["name"] == name {
				return m
			}
		}
		t.Fatalf("%s is not on the card", name)
		return nil
	}
	if o := job(c.owner, "recurring_costs"); o["last_outcome"] != "failed" || o["last_reason"] != reason || o["failed_day"].(float64) < 1 {
		t.Errorf("the owner sees the failure and why: %v", o)
	}
	if e := job(c.editor, "recurring_costs"); e["last_outcome"] != "failed" || e["last_reason"] != "" {
		t.Errorf("an editor sees the failure, never the technical reason: %v", e)
	}

	key := regexp.MustCompile(`^[0-9a-zA-Z-]{1,64}$`)
	dots := func(p *person) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, it := range p.b.get("/v1/news").arr("items") {
			if m := it.(map[string]any); m["row"] == "recurring_costs" || m["row"] == "media_cleanup" {
				out[m["kind"].(string)] = m
			}
		}
		return out
	}
	got := dots(c.owner)
	loud, quiet := got["job_failed"], got["job_failed_quiet"]
	if loud == nil || loud["row"] != "recurring_costs" || loud["loud"] != true || !key.MatchString(loud["key"].(string)) {
		t.Errorf("a loud dot for the money job: %v", loud)
	}
	if quiet == nil || quiet["row"] != "media_cleanup" || quiet["loud"] != false {
		t.Errorf("a quiet dot for the clean up: %v", quiet)
	}
	if len(dots(c.editor)) != 0 {
		t.Errorf("an editor gets no job dots: %v", dots(c.editor))
	}
	if loud != nil {
		mustCode(t, "an editor may not mark job news", c.editor.b.post("/v1/news/seen", map[string]any{"kind": "job_failed", "keys": []string{loud["key"].(string)}}), 403, "")
		mustCode(t, "the owner marks it seen", c.owner.b.post("/v1/news/seen", map[string]any{"kind": "job_failed", "keys": []string{loud["key"].(string)}}), 200, "")
		if dots(c.owner)["job_failed"] != nil {
			t.Error("seen, the loud dot is gone")
		}
	}
}

// 15f: the store's send run held for a refused key. Owners get a loud dot on the Journeys tab's sending line, editors
// none (they cannot fix the key); marked seen, it is gone for that person.
func TestCampaignsStoppedNews(t *testing.T) {
	c := newCatEnv(t)
	var id int64
	if err := c.e.mig.QueryRow(context.Background(), `INSERT INTO admin.job_runs (job, started_at, ms, outcome, reason)
		VALUES ('store_messages', now(), 40, 'done', 'held: sender_down') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.e.mig.Exec(context.Background(), `DELETE FROM admin.job_runs WHERE id = $1`, id); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	c.e.exec(`UPDATE admin.staff_users SET created_at = now() - interval '10 days' WHERE id = ANY($1::uuid[])`, []string{c.owner.id, c.editor.id})
	stopped := func(p *person) map[string]any {
		for _, it := range p.b.get("/v1/news").arr("items") {
			if m := it.(map[string]any); m["kind"] == "campaigns_stopped" {
				return m
			}
		}
		return nil
	}
	got := stopped(c.owner)
	if got == nil || got["row"] != "journeys" || got["part"] != "sending" || got["loud"] != true || got["tab"] != "/campaigns" {
		t.Fatalf("the owner's dot for stopped emails: %v", got)
	}
	if e := stopped(c.editor); e != nil {
		t.Errorf("an editor gets no stopped dot: %v", e)
	}
	mustCode(t, "the owner marks it seen", c.owner.b.post("/v1/news/seen", map[string]any{"kind": "campaigns_stopped", "keys": []string{got["key"].(string)}}), 200, "")
	if stopped(c.owner) != nil {
		t.Error("seen, the stopped dot is gone")
	}

	// Held for the day's share: a quiet dot for everyone who sees campaigns, but only while an email still waits.
	var held int64
	if err := c.e.mig.QueryRow(context.Background(), `INSERT INTO admin.job_runs (job, started_at, ms, outcome, reason)
		VALUES ('store_messages', now(), 40, 'done', 'held: daily_share') RETURNING id`).Scan(&held); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := c.e.mig.Exec(context.Background(), `DELETE FROM admin.job_runs WHERE id = $1`, held); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	var waiting bool
	if err := c.e.pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM commerce.message_sends WHERE status = 'queued')`).Scan(&waiting); err != nil {
		t.Fatal(err)
	}
	var quiet map[string]any
	for _, it := range c.editor.b.get("/v1/news").arr("items") {
		if m := it.(map[string]any); m["kind"] == "campaigns_held" {
			quiet = m
		}
	}
	if waiting && (quiet == nil || quiet["loud"] != false || quiet["row"] != "journeys") {
		t.Errorf("emails wait, so the editor gets the quiet dot: %v", quiet)
	}
	if !waiting && quiet != nil {
		t.Errorf("nothing waits, so the share used is not news: %v", quiet)
	}
}

// Phase 13a2: every role reads the six services, each with a known state; only those who may open Integrations get
// the way there.
func TestSystemServicesHTTP(t *testing.T) {
	c := newCatEnv(t)
	states := map[string]bool{"ok": true, "problem": true, "not_set_up": true, "unknown": true}
	for _, p := range []*person{c.owner, c.viewer} {
		r := p.b.get("/v1/system/services")
		mustCode(t, "the services card", r, 200, "")
		list := r.arr("services")
		if len(list) != 6 {
			t.Fatalf("six services, got %d", len(list))
		}
		for _, x := range list {
			if m := x.(map[string]any); !states[m["state"].(string)] || m["name"] == "" || m["what"] == "" {
				t.Errorf("a service without a known state: %v", m)
			}
		}
		if want := p == c.owner; r.json["can_fix"] != want {
			t.Errorf("can_fix %v, want %v", r.json["can_fix"], want)
		}
	}
}
