package site

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The store sends the order emails and keeps Mission Control's default words as its own default. The two must
// stay equal, or a shopper gets words the owner never saw on the screen.
func TestOrderEmailDefaultsMatchTheStore(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "norave-store", "backend", "internal", "checkout", "order_emails.json"))
	if err != nil {
		t.Skip("the store repo is not beside this one")
	}
	var store map[string]EmailTemplate
	if err := json.Unmarshal(raw, &store); err != nil {
		t.Fatal(err)
	}
	if len(store) != len(orderEmailKinds) {
		t.Errorf("the store has %d order emails, Mission Control %d", len(store), len(orderEmailKinds))
	}
	for _, k := range orderEmailKinds {
		s, ok := store[strings.TrimPrefix(k.Key, "order_")]
		if !ok {
			t.Errorf("%s is missing from the store", k.Key)
			continue
		}
		if s.Subject != k.Subject || s.Body != k.Body {
			t.Errorf("%s differs:\nstore %q / %q\nmc    %q / %q", k.Key, s.Subject, s.Body, k.Subject, k.Body)
		}
		if _, bad := checkEmailTemplate(k, EmailTemplate{Subject: k.Subject, Body: k.Body}); len(bad) > 0 {
			t.Errorf("%s default fails the screen's own rules: %v", k.Key, bad)
		}
	}
}
