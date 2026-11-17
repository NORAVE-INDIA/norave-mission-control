package site

import (
	"strings"
	"testing"
)

func TestCheckAnnouncement(t *testing.T) {
	tests := []struct {
		name  string
		in    Announcement
		want  map[string]any // what the payload stores; nil when the bar is empty
		field string         // the field that must be refused, "" when fine
		says  string
	}{
		{name: "empty and off stores nothing", in: Announcement{}, want: nil},
		{
			name: "a line shown on the store", in: Announcement{Text: "Free shipping on every order", On: true},
			want: map[string]any{"text": "Free shipping on every order", "hidden": false},
		},
		{
			name: "a line with a link, kept while switched off", in: Announcement{Text: "New *season* hats", Href: "/products/ranch-hat", On: false},
			want: map[string]any{"text": "New *season* hats", "href": "/products/ranch-hat", "hidden": true},
		},
		{name: "spaces around are taken off", in: Announcement{Text: "  Hello  ", Href: " / ", On: true}, want: map[string]any{"text": "Hello", "href": "/", "hidden": false}},
		{name: "on without words", in: Announcement{On: true}, field: "announcement.text", says: "Write the line"},
		{name: "a link without words", in: Announcement{Href: "/"}, field: "announcement.text", says: "Write the line"},
		{name: "too long", in: Announcement{Text: strings.Repeat("a", maxAnnouncement+1), On: true}, field: "announcement.text", says: "This is 101"},
		{name: "bold letters count as read", in: Announcement{Text: "**" + strings.Repeat("a", maxAnnouncement) + "**", On: true}, want: map[string]any{"text": "**" + strings.Repeat("a", maxAnnouncement) + "**", "hidden": false}},
		{name: "a link inside the line", in: Announcement{Text: "See [hats](/)", On: true}, field: "announcement.text", says: "bold and italic only"},
		{name: "a link that runs code", in: Announcement{Text: "Hi", Href: "javascript:alert(1)", On: true}, field: "announcement.href", says: "page on this store"},
		{name: "another site by slashes", in: Announcement{Text: "Hi", Href: "//evil.test", On: true}, field: "announcement.href", says: "page on this store"},
		{name: "plain http", in: Announcement{Text: "Hi", Href: "http://example.com", On: true}, field: "announcement.href", says: "page on this store"},
		{name: "a control character", in: Announcement{Text: "Hi\u0007", On: true}, field: "announcement.text", says: "special characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, bad := checkAnnouncement(tt.in)
			if tt.field != "" {
				if !strings.Contains(bad[tt.field], tt.says) {
					t.Fatalf("%s = %q, want it to say %q (all: %v)", tt.field, bad[tt.field], tt.says, bad)
				}
				return
			}
			if len(bad) > 0 {
				t.Fatalf("refused: %v", bad)
			}
			if tt.want == nil {
				if got != nil {
					t.Fatalf("stored %v, want nothing", got)
				}
				return
			}
			m, ok := got.(map[string]any)
			if !ok || len(m) != len(tt.want) {
				t.Fatalf("stored %#v, want %#v", got, tt.want)
			}
			for k, v := range tt.want {
				if m[k] != v {
					t.Errorf("%s = %v, want %v", k, m[k], v)
				}
			}
		})
	}
}

func TestAnnouncementOf(t *testing.T) {
	cases := []struct {
		name    string
		payload map[string]any
		want    Announcement
	}{
		{"no key", map[string]any{}, Announcement{}},
		{"null", map[string]any{"announcement": nil}, Announcement{}},
		{"shown", map[string]any{"announcement": map[string]any{"text": "Hi", "href": "/", "hidden": false}}, Announcement{Text: "Hi", Href: "/", On: true}},
		// A bar written before the switch existed has no hidden key, and the store shows it.
		{"older bar without the switch", map[string]any{"announcement": map[string]any{"text": "Hi"}}, Announcement{Text: "Hi", On: true}},
		{"hidden", map[string]any{"announcement": map[string]any{"text": "Hi", "hidden": true}}, Announcement{Text: "Hi"}},
	}
	for _, c := range cases {
		if got := announcementOf(c.payload); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
