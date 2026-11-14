package site

import (
	"fmt"
	"strings"
	"testing"
)

func TestCheckRedirects(t *testing.T) {
	tests := []struct {
		name string
		in   []Redirect
		bad  map[string]string // field -> part of the message
	}{
		{"none", nil, nil},
		{"a renamed product", []Redirect{{" /products/old-belt/ ", "/products/classic-leather-belt"}}, nil},
		{"to an outside page", []Redirect{{"/amazon", "https://www.amazon.in/stores/NORAVE"}}, nil},
		{"the home page", []Redirect{{"/", "/contact"}}, map[string]string{"redirects.0.from": "home page cannot"}},
		{"not a path", []Redirect{{"products/x", "/contact"}}, map[string]string{"redirects.0.from": "old address on this store"}},
		{"with a query", []Redirect{{"/x?a=1", "/contact"}}, map[string]string{"redirects.0.from": "old address on this store"}},
		{"another host", []Redirect{{"//evil.test/x", "/contact"}}, map[string]string{"redirects.0.from": "old address on this store"}},
		{"bad target", []Redirect{{"/x", "javascript:alert(1)"}}, map[string]string{"redirects.0.to": "page on this store"}},
		{"to itself", []Redirect{{"/x", "/x/"}}, map[string]string{"redirects.0.to": "cannot lead to itself"}},
		{"twice", []Redirect{{"/x", "/a"}, {"/x/", "/b"}}, map[string]string{"redirects.1.from": "twice"}},
		{"a chain", []Redirect{{"/a", "/b"}, {"/b", "/c"}}, map[string]string{"redirects.0.to": "/b is itself redirected"}},
		{"a circle", []Redirect{{"/a", "/b"}, {"/b", "/a"}}, map[string]string{"redirects.0.to": "itself redirected", "redirects.1.to": "itself redirected"}},
		{"too many", func() []Redirect {
			rs := make([]Redirect, maxRedirects+1)
			for i := range rs {
				rs[i] = Redirect{fmt.Sprintf("/old-%d", i), "/contact"}
			}
			return rs
		}(), map[string]string{"redirects": "100 redirects"}},
		{"to itself with a query", []Redirect{{"/products/old", "/products/old?ref=1"}}, map[string]string{"redirects.0.to": "cannot lead to itself"}},
		{"a chain through a fragment", []Redirect{{"/a", "/b#x"}, {"/b", "/c"}}, map[string]string{"redirects.0.to": "/b is itself redirected"}},
		{"case and slashes", []Redirect{{"/Products//Old/", "/a"}, {"/products/old", "/b"}}, map[string]string{"redirects.1.from": "twice"}},
		{"an empty row", []Redirect{{" ", ""}, {"/x", "/contact"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, bad := checkRedirects(tt.in)
			for f, says := range tt.bad {
				if !strings.Contains(bad[f], says) {
					t.Errorf("%s = %q, want it to say %q (all: %v)", f, bad[f], says, bad)
				}
			}
			if tt.bad == nil && len(bad) > 0 {
				t.Errorf("unexpected refusals %v", bad)
			}
			if tt.name == "a renamed product" && out[0].(map[string]any)["from"] != "/products/old-belt" {
				t.Errorf("the old address should be trimmed, got %v", out[0])
			}
		})
	}
}

func TestRedirectsOfAndFlat(t *testing.T) {
	rs := redirectsOf(map[string]any{"redirects": []any{map[string]any{"from": "/a", "to": "/b"}}})
	if len(rs) != 1 || rs[0] != (Redirect{"/a", "/b"}) {
		t.Fatalf("redirectsOf = %v", rs)
	}
	out := map[string]any{}
	redirectsFlat(rs, out)
	if out["redirects"] != "/a to /b" {
		t.Errorf("flat = %v", out)
	}
	if len(redirectsOf(map[string]any{})) != 0 {
		t.Error("a site without redirects has none")
	}
}
