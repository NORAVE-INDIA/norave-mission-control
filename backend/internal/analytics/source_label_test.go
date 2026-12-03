package analytics

import "testing"

func TestSourceLabelNamesAIAssistants(t *testing.T) {
	for in, want := range map[string]string{"ai": "AI assistants", "AI": "AI assistants", "google": "Google", "": "a typed address"} {
		if got := SourceLabel(in, ""); got != want {
			t.Errorf("SourceLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
