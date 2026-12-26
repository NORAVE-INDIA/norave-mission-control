package site

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

func TestCheckApp(t *testing.T) {
	tests := []struct {
		name  string
		in    App
		want  any
		field string
		says  string
	}{
		{name: "off with nothing written stores nothing", in: App{Words: map[string]string{"title": " "}}},
		{name: "on with the store's own words", in: App{On: true}, want: map[string]any{"on": true, "words": map[string]any{}}},
		{name: "off keeps its words for later", in: App{Words: map[string]string{"title": " Close by "}}, want: map[string]any{"on": false, "words": map[string]any{"title": "Close by"}}},
		{name: "too long", in: App{Words: map[string]string{"later": strings.Repeat("a", 25)}}, field: "app.later", says: "24"},
		{name: "letters are counted, not bytes", in: App{Words: map[string]string{"later": strings.Repeat("É", 24)}}, want: map[string]any{"on": false, "words": map[string]any{"later": strings.Repeat("É", 24)}}},
		{name: "control character", in: App{Words: map[string]string{"share": "Tap\x00"}}, field: "app.share", says: "special characters"},
		{name: "a word the card does not have", in: App{On: true, Words: map[string]string{"price": "₹1"}}, field: "app", says: "Reload"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, bad := checkApp(tt.in)
			if tt.field != "" {
				if got != nil || !strings.Contains(bad[tt.field], tt.says) || bad[tt.field] == "" {
					t.Fatalf("got %v, bad %v, want %s containing %q", got, bad, tt.field, tt.says)
				}
				return
			}
			if len(bad) != 0 || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v, bad %v", got, tt.want, bad)
			}
		})
	}
}

// The card is off until someone shows it: a site from before it, an empty one and an odd one all read off.
func TestAppStartsOff(t *testing.T) {
	for _, p := range []map[string]any{{}, {"app": nil}, {"app": "yes"}, {"app": map[string]any{"on": "true"}}} {
		if a := appOf(p); a.On || len(a.Words) != len(appWords) || a.Words["title"] != "" {
			t.Errorf("%v reads %+v", p, a)
		}
	}
	if SiteDefaults.App.On {
		t.Error("the default is on")
	}
}

// Saved, stored as JSON and read back is the same, and it goes through the save, the restore and the history.
func TestAppRoundTrip(t *testing.T) {
	in := App{On: true, Words: map[string]string{"title": "Close by"}}
	parts, bad := checkParts(DraftInput{App: &in})
	if len(bad) != 0 {
		t.Fatal(bad)
	}
	raw, err := json.Marshal(parts)
	if err != nil {
		t.Fatal(err)
	}
	stored := map[string]any{}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	got := appOf(restoredPayload(map[string]any{}, nil, stored))
	if !got.On || got.Words["title"] != "Close by" || got.Words["share"] != "" {
		t.Fatalf("read back %+v", got)
	}
	if (DraftInput{App: &App{}}).empty() {
		t.Error("a save with only the card is not empty")
	}
	was, now := map[string]any{}, map[string]any{}
	partsFlat(map[string]any{}, was)
	partsFlat(stored, now)
	if diff := changedFields(was, now); !reflect.DeepEqual(diff, []string{"app_shown", "app_title"}) {
		t.Errorf("changed fields = %v", diff)
	}
}

// Every line of the card has a plain name in the history, or a change to it would show nothing.
func TestAppFieldsHaveLabels(t *testing.T) {
	labels := map[string]string{}
	for _, f := range publish.SiteFields {
		labels[f.Key] = f.Label
	}
	for _, k := range appKeys() {
		if labels[k] == "" {
			t.Errorf("%s has no label in publish.SiteFields", k)
		}
	}
}
