package integrations

import "testing"

func TestHintOfShowsFourRunesOnlyForLongSecrets(t *testing.T) {
	cases := []struct {
		name, value string
		want        *string
	}{
		{"short secret shows nothing", "abcdefgh", nil},
		{"fifteen runes shows nothing", "123456789012345", nil},
		{"sixteen runes shows the last four", "0123456789abcdef", ptr("cdef")},
		{"runes not bytes", "0123456789ab" + "éééé", ptr("éééé")},
		{"sixteen runes of many bytes", "éééééééééééééééé", ptr("éééé")},
		{"eight multi byte runes is still short", "éééééééé", nil},
	}
	for _, c := range cases {
		got := hintOf(c.value)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: hintOf(%q) = %v, want %v", c.name, c.value, deref(got), deref(c.want))
		}
	}
}

func ptr(s string) *string { return &s }

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}
