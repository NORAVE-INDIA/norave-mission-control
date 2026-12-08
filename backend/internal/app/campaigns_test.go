package app_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// campaignUsage is how the media library names a picture's use as a campaign thumbnail, or "" when it is not.
func (c *catEnv) campaignUsage(asset string) string {
	c.e.t.Helper()
	var label string
	_ = c.e.mig.QueryRow(ctxBackground(), `SELECT label FROM catalog.media_usages WHERE asset_id = $1::uuid AND entity = 'campaign' AND field = 'thumbnail'`, asset).Scan(&label)
	return label
}

// testCampaigns (Phase 15b): who may see and change campaigns, the code made from the title, the thumbnail's media
// usage, two tabs saving one campaign, the prompt, and delete freeing the code and the picture.
func (c *catEnv) testCampaigns(t *testing.T) {
	c.e.t.Cleanup(func() {
		mine := `SELECT id FROM content.campaigns WHERE title LIKE $1::text || '%'`
		c.e.exec(`DELETE FROM catalog.media_usages WHERE entity = 'campaign' AND entity_id IN (`+mine+`)`, c.e.prefix)
		c.e.exec(`DELETE FROM content.campaigns WHERE title LIKE $1::text || '%'`, c.e.prefix)
	})
	title := c.name("Winter Barn")
	pic, pic2 := c.image(71, "A tan belt on a barn door"), c.image(72, "A hat on a fence")
	piece := c.newProduct("campaign belt", c.skuPrefix("CMP"))
	body := map[string]any{"title": title, "offer": "Belts for the cold", "starts_on": "2026-12-10", "ends_on": "2026-12-20", "thumb_asset_id": pic, "product_ids": []string{piece}}

	// Who may do what: finance does not see campaigns; operations and viewers look; owners, admins and editors change.
	mustCode(t, "finance cannot see", c.finance.b.get("/v1/campaigns"), 403, "")
	r := c.viewer.b.get("/v1/campaigns")
	mustCode(t, "viewer reads", r, 200, "")
	if boolAt(r, "can_edit") {
		t.Error("a viewer was told they may edit")
	}
	mustCode(t, "operations reads", c.ops.b.get("/v1/campaigns"), 200, "")
	mustCode(t, "viewer cannot make", c.viewer.b.post("/v1/campaigns", body), 403, "")
	mustCode(t, "operations cannot make", c.ops.b.post("/v1/campaigns", body), 403, "")
	mustCode(t, "no title", c.editor.b.post("/v1/campaigns", map[string]any{"title": " "}), 422, "VALIDATION")
	mustCode(t, "unknown field", c.editor.b.post("/v1/campaigns", map[string]any{"title": "x", "budget": 5}), 400, "")
	mustCode(t, "gone picture", c.editor.b.post("/v1/campaigns", map[string]any{"title": title, "thumb_asset_id": "0193b6e0-0000-7000-8000-00000000dead"}), 422, "VALIDATION")
	mustCode(t, "gone piece", c.editor.b.post("/v1/campaigns", map[string]any{"title": title, "product_ids": []string{"0193b6e0-0000-7000-8000-00000000dead"}}), 422, "VALIDATION")

	// Made by an editor: the code comes from the title, the picture is recorded as used.
	r = c.editor.b.post("/v1/campaigns", body)
	mustCode(t, "make", c.wrote("make campaign", "campaign.created", r), 201, "")
	id, code := r.str("id"), r.str("code")
	if code != c.e.prefix+"winter-barn" || r.num("version") != 1 || len(r.arr("pieces")) != 1 || r.str("thumb_asset_id") != pic {
		t.Fatalf("new campaign: %s", r.body)
	}
	if got := c.campaignUsage(pic); got != "Campaign: "+title+", thumbnail" {
		t.Errorf("thumbnail usage: %q", got)
	}
	// The same title again gets the next free code; a code in use is refused when typed.
	r = c.editor.b.post("/v1/campaigns", map[string]any{"title": title})
	mustCode(t, "make twin", c.wrote("make twin", "campaign.created", r), 201, "")
	twin := r.str("id")
	if r.str("code") != code+"-2" || r.str("state") != "draft" {
		t.Errorf("twin: %s", r.body)
	}
	r = c.editor.b.post("/v1/campaigns", map[string]any{"title": title, "code": code})
	if mustCode(t, "typed code in use", r, 422, "VALIDATION"); r.field("code") == "" {
		t.Errorf("the code field was not named: %s", r.body)
	}

	// A code cleared on the sheet is made from the title again (its own code is free to it), never refused.
	r = c.editor.b.put("/v1/campaigns/"+twin, map[string]any{"version": 1, "title": title, "code": c.e.prefix + "twin-own"})
	mustCode(t, "own code", r, 200, "")
	r = c.editor.b.put("/v1/campaigns/"+twin, map[string]any{"version": 2, "title": title, "code": ""})
	if mustCode(t, "clear code", r, 200, ""); r.str("code") != code+"-2" {
		t.Errorf("cleared code became %q, want %q", r.str("code"), code+"-2")
	}

	// Search by title or code; a viewer sees the card but not the right to change it.
	r = c.viewer.b.get("/v1/campaigns?q=" + code)
	if items := r.arr("items"); len(items) != 2 {
		t.Errorf("search by code found %d", len(items))
	}
	if n := len(c.viewer.b.get("/v1/campaigns?q=%25" + c.e.run).arr("items")); n != 0 {
		t.Errorf("a %% in the search matched %d campaigns", n)
	}

	// Two tabs: the second save on the old version is refused, nothing is lost.
	body["version"], body["title"], body["code"] = 1, title+" Edit", code
	r = c.editor.b.put("/v1/campaigns/"+id, body)
	mustCode(t, "rename", c.wrote("rename", "campaign.updated", r), 200, "")
	if r.num("version") != 2 || r.str("title") != title+" Edit" {
		t.Fatalf("renamed: %s", r.body)
	}
	if got := c.campaignUsage(pic); got != "Campaign: "+title+" Edit, thumbnail" {
		t.Errorf("usage not renamed: %q", got)
	}
	mustCode(t, "old tab", c.admin.b.put("/v1/campaigns/"+id, body), 409, "STALE_VERSION")
	mustCode(t, "code of the twin", c.editor.b.put("/v1/campaigns/"+id, map[string]any{"version": 2, "title": title, "code": code + "-2"}), 422, "VALIDATION")
	mustCode(t, "end before start", c.editor.b.put("/v1/campaigns/"+id, map[string]any{"version": 2, "title": title, "code": code, "starts_on": "2026-12-10", "ends_on": "2026-12-01"}), 422, "VALIDATION")
	// Saving the same again changes nothing and writes no audit row.
	body["version"] = 2
	if r = c.editor.b.put("/v1/campaigns/"+id, body); r.num("version") != 2 {
		t.Errorf("an unchanged save moved the version: %s", r.body)
	}

	// A new picture frees the old one.
	body["thumb_asset_id"] = pic2
	r = c.owner.b.put("/v1/campaigns/"+id, body)
	mustCode(t, "new picture", c.wrote("new picture", "campaign.updated", r), 200, "")
	if c.campaignUsage(pic) != "" || c.campaignUsage(pic2) == "" {
		t.Errorf("usage after a new picture: old %q, new %q", c.campaignUsage(pic), c.campaignUsage(pic2))
	}

	// The prompt by hand; the bot is refused to a viewer before anything is asked.
	mustCode(t, "viewer cannot write", c.viewer.b.post("/v1/campaigns/"+id+"/prompt", map[string]any{"version": 3}), 403, "")
	r = c.editor.b.put("/v1/campaigns/"+id+"/prompt", map[string]any{"version": 3, "prompt": "A tan belt on a barn door. No text anywhere."})
	mustCode(t, "prompt", c.wrote("prompt", "campaign.prompt_edited", r), 200, "")
	if r.str("image_prompt") != "A tan belt on a barn door. No text anywhere." || r.num("version") != 4 {
		t.Errorf("prompt saved: %s", r.body)
	}
	mustCode(t, "prompt on an old version", c.editor.b.put("/v1/campaigns/"+id+"/prompt", map[string]any{"version": 3, "prompt": "x"}), 409, "STALE_VERSION")

	// A campaign whose first day is today is quiet news for everyone who sees Campaigns; one starting later is not yet.
	// News starts the day a person joined, so this test member "joined" a week ago, and is put back after.
	c.e.exec(`UPDATE admin.staff_users SET created_at = now() - interval '7 days' WHERE id = $1::uuid`, c.ops.id)
	defer c.e.exec(`UPDATE admin.staff_users SET created_at = now() WHERE id = $1::uuid`, c.ops.id)
	today := time.Now().In(gst.IST)
	r = c.editor.b.post("/v1/campaigns", map[string]any{"title": title + " Live", "starts_on": today.Format(time.DateOnly)})
	mustCode(t, "make live", r, 201, "")
	live := r.str("id")
	r = c.editor.b.post("/v1/campaigns", map[string]any{"title": title + " Later", "starts_on": today.AddDate(0, 0, 7).Format(time.DateOnly)})
	mustCode(t, "make later", r, 201, "")
	later := r.str("id")
	news := map[string]map[string]any{}
	for _, it := range c.ops.b.get("/v1/news").arr("items") {
		if m := it.(map[string]any); m["kind"] == "campaign_live" {
			news[m["row"].(string)] = m
		}
	}
	if m := news[live]; m == nil || m["tab"] != "/campaigns" || m["loud"] != false || m["line"] != "The campaign "+title+" Live went live" {
		t.Errorf("live campaign news: %v", m)
	}
	if news[later] != nil {
		t.Error("a campaign starting next week is already news")
	}

	// Delete asks for the version read; it frees the picture and the code.
	mustCode(t, "viewer cannot delete", c.viewer.b.call("DELETE", fmt.Sprintf("/v1/campaigns/%s?version=4", id), nil), 403, "")
	mustCode(t, "delete old version", c.editor.b.call("DELETE", fmt.Sprintf("/v1/campaigns/%s?version=3", id), nil), 409, "STALE_VERSION")
	r = c.editor.b.call("DELETE", fmt.Sprintf("/v1/campaigns/%s?version=4", id), nil)
	mustCode(t, "delete", c.wrote("delete", "campaign.deleted", r), 204, "")
	if c.campaignUsage(pic2) != "" {
		t.Error("the deleted campaign still holds its picture")
	}
	mustCode(t, "gone", c.viewer.b.get("/v1/campaigns/"+id), 404, "NOT_FOUND")
	r = c.editor.b.post("/v1/campaigns", map[string]any{"title": title, "code": code})
	mustCode(t, "code free again", c.wrote("code again", "campaign.created", r), 201, "")
	mustCode(t, "twin still here", c.viewer.b.get("/v1/campaigns/"+twin), 200, "")
}
