package orders

import "testing"

func TestAddressClean(t *testing.T) {
	good := AddressInput{Name: " Test  Shopper ", Phone: "+91 98765-43210", Line1: "12 New Road", City: "Noida", StateCode: "09",
		Pincode: "201301", Reason: "Shopper asked on WhatsApp", Version: 3}
	tests := []struct {
		name string
		edit func(*AddressInput)
		bad  []string
	}{
		{"fine", func(*AddressInput) {}, nil},
		{"leading zero mobile", func(a *AddressInput) { a.Phone = "09876543210" }, nil},
		{"landline", func(a *AddressInput) { a.Phone = "0161 2345678" }, []string{"phone"}},
		{"no name or street", func(a *AddressInput) { a.Name, a.Line1 = "", "" }, []string{"name", "line1"}},
		{"not English letters", func(a *AddressInput) { a.City = "नोएडा" }, []string{"city"}},
		{"short pincode", func(a *AddressInput) { a.Pincode = "20130" }, []string{"pincode"}},
		{"invoice only state", func(a *AddressInput) { a.StateCode = "97" }, []string{"state_code"}},
		{"unknown state", func(a *AddressInput) { a.StateCode = "25" }, []string{"state_code"}},
		{"no reason", func(a *AddressInput) { a.Reason = " x " }, []string{"reason"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := good
			tt.edit(&in)
			out, bad := in.clean()
			if len(bad) != len(tt.bad) {
				t.Fatalf("bad = %v, want %v", bad, tt.bad)
			}
			for _, k := range tt.bad {
				if bad[k] == "" {
					t.Errorf("no message for %s", k)
				}
			}
			if tt.bad == nil && (out.Phone != "+919876543210" || out.Name != "Test Shopper") {
				t.Errorf("cleaned = %+v", out)
			}
		})
	}
	for _, st := range addressStates() {
		if st.Code == "97" {
			t.Fatal("the address form offers 97")
		}
	}
}
