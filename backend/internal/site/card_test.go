package site

import "testing"

func TestReadCardFacts(t *testing.T) {
	f := ReadCardFacts([]byte(`{"brand":{"name":"NORAVÉ","tagline":""},"contact":{"email":"care@norave.in","phone":"+91 98765 43210"},
		"footer":{"social":[{"network":"amazon","href":"https://www.amazon.in/x"},{"network":"instagram","href":"https://www.instagram.com/norave.india/"}]}}`))
	if f.Brand != "NORAVÉ" || f.Subtext != "" || f.Email != "care@norave.in" || f.Phone != "+91 98765 43210" || f.Instagram != "@norave.india" {
		t.Errorf("published: %+v", f)
	}
	if f := ReadCardFacts(nil); f.Brand == "" || f.Instagram != "" {
		t.Errorf("nothing published reads the starter's brand: %+v", f)
	}
	if f := ReadCardFacts([]byte(`{"footer":{"social":[{"network":"instagram","href":"https://instagram.com/p/abc"}]}}`)); f.Instagram != "" {
		t.Errorf("a post link is not a handle: %q", f.Instagram)
	}
}
