package site

import (
	"reflect"
	"strings"
	"testing"
)

func TestCheckNotice(t *testing.T) {
	tests := []struct {
		name  string
		in    Notice
		want  map[string]any
		field string
		says  string
	}{
		{name: "empty stores nothing", in: Notice{}, want: nil},
		{name: "words and labels", in: Notice{Text: " We count visits. ", Allow: "Allow", Day: "Only today"},
			want: map[string]any{"text": "We count visits.", "allow": "Allow", "day": "Only today"}},
		{name: "only a label", in: Notice{Day: "Today only"}, want: map[string]any{"day": "Today only"}},
		{name: "a link in the words", in: Notice{Text: "Read the [privacy page](/privacy)."}, want: map[string]any{"text": "Read the [privacy page](/privacy)."}},
		{name: "words too long", in: Notice{Text: strings.Repeat("a", maxNoticeText+1)}, field: "notice.text", says: "300"},
		{name: "label too long", in: Notice{Allow: strings.Repeat("a", maxNoticeLabel+1)}, field: "notice.allow", says: "30"},
		{name: "a link that runs code", in: Notice{Text: "[x](javascript:alert(1))"}, field: "notice.text"},
		{name: "control character", in: Notice{Day: "Hi\u0007"}, field: "notice.day", says: "special characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, bad := checkNotice(tt.in)
			if tt.field != "" {
				if bad[tt.field] == "" || !strings.Contains(bad[tt.field], tt.says) {
					t.Fatalf("bad = %v, want %s containing %q", bad, tt.field, tt.says)
				}
				return
			}
			if len(bad) != 0 {
				t.Fatalf("unexpected refusal %v", bad)
			}
			if tt.want == nil {
				if got != nil {
					t.Fatalf("got %v, want nothing", got)
				}
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNoticeOfRoundTrip(t *testing.T) {
	v, _ := checkNotice(Notice{Text: "Hi", Allow: "Yes"})
	got := noticeOf(map[string]any{"notice": v})
	if got != (Notice{Text: "Hi", Allow: "Yes"}) {
		t.Fatalf("got %+v", got)
	}
	if noticeOf(map[string]any{"notice": nil}) != (Notice{}) {
		t.Fatal("a missing notice reads empty")
	}
}
