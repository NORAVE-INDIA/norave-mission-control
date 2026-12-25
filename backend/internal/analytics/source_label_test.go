package analytics

import "testing"

func TestSourceLabel(t *testing.T) {
	for in, want := range map[string]string{
		"ai": "AI assistants", "AI": "AI assistants", "google": "Google", "bing": "Bing", "duckduckgo": "DuckDuckGo", "yahoo": "Yahoo",
		"pinterest": "Pinterest", "Pinterest": "Pinterest", "other": "another site", "": "a typed address",
	} {
		if got := SourceLabel(in, ""); got != want {
			t.Errorf("SourceLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
