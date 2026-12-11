package config

import "testing"

func TestCardProductionURL(t *testing.T) {
	c, err := Load(env(map[string]string{"STORE_PUBLIC_URL": "http://localhost:3100"}))
	if err != nil || c.StoreProductionURL != "https://norave.in" || c.StorePublicURL != "http://localhost:3100" {
		t.Fatalf("printed address must be independent of preview: %v", err)
	}
	c, err = Load(env(map[string]string{"STORE_PRODUCTION_URL": "https://shop.example.com/"}))
	if err != nil || c.StoreProductionURL != "https://shop.example.com" {
		t.Fatalf("override: %v", err)
	}
	for _, bad := range []string{"http://norave.in", "https://localhost:3100", "https://norave.in/path", "https://user@norave.in", "https://norave.in?x=y"} {
		if _, err := Load(env(map[string]string{"STORE_PRODUCTION_URL": bad})); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
