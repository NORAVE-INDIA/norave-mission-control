package analytics

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
)

func TestSignAndLink(t *testing.T) {
	key := "abcDEF_-123"
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte("team-device:Simran phone"))
	want := base64.RawURLEncoding.EncodeToString(m.Sum(nil))
	if got := sign(key, "Simran phone"); got != want || strings.ContainsAny(got, "=+/") {
		t.Fatalf("sign = %q, want %q without padding", got, want)
	}
	link := teamURL("https://norave.test", key, "Simran phone")
	u, err := url.Parse(link)
	if err != nil || u.Host != "norave.test" || u.Path != "/api/team-device" {
		t.Fatalf("link %q: %v", link, err)
	}
	if u.Query().Get("label") != "Simran phone" || u.Query().Get("sig") != want {
		t.Fatalf("query %v", u.Query())
	}
	if strings.Contains(link, key) {
		t.Fatal("the key is in the link")
	}
}

func TestLabelRule(t *testing.T) {
	for label, ok := range map[string]bool{
		"Simran phone": true, "a": true, "Harman_laptop-2": true, "Ñandú": false, "Simrán iPhone": false, strings.Repeat("a", 40): true,
		"": false, strings.Repeat("a", 41): false, "a&b": false, "a/b": false, "x\ny": false, "a.b": false,
	} {
		if labelRe.MatchString(label) != ok {
			t.Errorf("label %q: want %v", label, ok)
		}
	}
}

func TestNewKeyShape(t *testing.T) {
	a, _ := newKey()
	b, _ := newKey()
	raw, err := base64.RawURLEncoding.DecodeString(a)
	if err != nil || len(raw) != 32 || a == b {
		t.Fatalf("key %q: %v", a, err)
	}
}
