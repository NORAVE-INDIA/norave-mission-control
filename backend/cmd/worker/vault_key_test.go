package main

import (
	"encoding/base64"
	"errors"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
)

// The jobs loader leaves the Vault keys out, so a job that reads the Vault (Razorpay payouts, order alerts) loads the
// master key itself: production on 5 Dec 2026 skipped the payouts check every half hour because it did not.
func TestLoadVaultMasterKey(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

	cfg, err := config.LoadForJobs(env(map[string]string{"APP_ENV": "production", "VAULT_MASTER_KEY": key}))
	if err == nil && len(cfg.VaultMasterKey) != 0 {
		t.Fatal("the jobs loader now reads the Vault key itself; this helper may no longer be needed")
	}
	if err := loadVaultMasterKey(&cfg, env(map[string]string{"VAULT_MASTER_KEY": key})); err != nil || len(cfg.VaultMasterKey) != 32 {
		t.Errorf("with the key set: %v, %d bytes", err, len(cfg.VaultMasterKey))
	}
	var none config.Config
	if err := loadVaultMasterKey(&none, env(map[string]string{})); !errors.Is(err, errNotSetUp) {
		t.Errorf("without the key: %v", err)
	}
	var bad config.Config
	if err := loadVaultMasterKey(&bad, env(map[string]string{"VAULT_MASTER_KEY": "!!!"})); err == nil || errors.Is(err, errNotSetUp) {
		t.Errorf("an unreadable key: %v", err)
	}
}
