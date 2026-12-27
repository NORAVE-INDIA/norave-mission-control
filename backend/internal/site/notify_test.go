package site

import (
	"reflect"
	"strings"
	"testing"
)

func TestCheckNotify(t *testing.T) {
	tests := []struct {
		name  string
		in    Notify
		want  map[string]any
		field string
		says  string
	}{
		{name: "empty stores nothing", in: Notify{}, want: nil},
		{name: "all three", in: Notify{Button: " Tell me ", Line: "Used only to tell you.", Done: "Thank you."},
			want: map[string]any{"button": "Tell me", "line": "Used only to tell you.", "done": "Thank you."}},
		{name: "a sold out size's words", in: Notify{SizeButton: " Tell me ", SizeLine: "Only this size.", SizeDone: "Thank you."},
			want: map[string]any{"size_button": "Tell me", "size_line": "Only this size.", "size_done": "Thank you."}},
		{name: "size line too long", in: Notify{SizeLine: strings.Repeat("a", maxNotifyLine+1)}, field: "notify.size_line", says: "300"},
		{name: "only the button", in: Notify{Button: "Tell me"}, want: map[string]any{"button": "Tell me"}},
		{name: "a link in the line", in: Notify{Line: "Read the [privacy page](/privacy)."}, want: map[string]any{"line": "Read the [privacy page](/privacy)."}},
		{name: "button too long", in: Notify{Button: strings.Repeat("a", maxNotifyButton+1)}, field: "notify.button", says: "30"},
		{name: "line too long", in: Notify{Line: strings.Repeat("a", maxNotifyLine+1)}, field: "notify.line", says: "300"},
		{name: "done too long", in: Notify{Done: strings.Repeat("a", maxNotifyDone+1)}, field: "notify.done", says: "120"},
		{name: "a link that runs code", in: Notify{Line: "[x](javascript:alert(1))"}, field: "notify.line"},
		{name: "control character", in: Notify{Done: "Hi\u0007"}, field: "notify.done", says: "special characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, bad := checkNotify(tt.in)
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

func TestNotifyOfRoundTrip(t *testing.T) {
	v, _ := checkNotify(Notify{Button: "Tell me", Done: "Thanks", SizeDone: "Soon"})
	if got := notifyOf(map[string]any{"notify": v}); got != (Notify{Button: "Tell me", Done: "Thanks", SizeDone: "Soon"}) {
		t.Fatalf("got %+v", got)
	}
	if notifyOf(map[string]any{"notify": nil}) != (Notify{}) {
		t.Fatal("missing words read empty")
	}
	if in := (DraftInput{Notify: &Notify{}}); in.empty() {
		t.Fatal("a save with only the Notify me words is not empty")
	}
}
