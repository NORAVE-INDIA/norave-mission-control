package mcp

import (
	"reflect"
	"testing"
)

func TestSetStory(t *testing.T) {
	page := map[string]any{"slug": "hat-size"}
	setStory(page, map[string]any{"slug": "hat-size", "title": "Hat size"})
	if _, ok := page["story"]; ok {
		t.Fatal("a page saved without a story became one")
	}
	setStory(page, map[string]any{"story": true, "excerpt": "How to measure.", "cover_id": "a1", "cover_alt": "A hat"})
	setStory(page, map[string]any{"story": false, "story_date": "2027-01-12"})
	want := map[string]any{"on": false, "date": "2027-01-12", "excerpt": "How to measure.", "cover": map[string]any{"asset_id": "a1", "alt": "A hat"}}
	if !reflect.DeepEqual(page["story"], want) {
		t.Errorf("story %v, want %v", page["story"], want)
	}
	// A new photograph does not keep the old one's description; the same one does.
	setStory(page, map[string]any{"cover_id": "a1"})
	if c := page["story"].(map[string]any)["cover"].(map[string]any); c["alt"] != "A hat" {
		t.Errorf("same cover lost its description: %v", c)
	}
	setStory(page, map[string]any{"cover_id": "b2"})
	if c := page["story"].(map[string]any)["cover"]; !reflect.DeepEqual(c, map[string]any{"asset_id": "b2"}) {
		t.Errorf("new cover %v", c)
	}
}
