package db

import (
	"context"
	"os"
	"testing"

	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// TestVaultStoreAccess checks the line between the Vault and the store against
// the shared Neon dev branch (gated like TestDatabase): the store role cannot
// read a business record or an integration test result, it can read the store
// secrets Mission Control writes, and it opens them with the shared key.
// Rows are named test_<hex> and removed through the migrator.
func TestVaultStoreAccess(t *testing.T) {
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		t.Skip("set NORAVE_DB_TESTS=1 to run the database tests (they use the shared Neon dev branch)")
	}
	_ = godotenv.Load("../.env")
	key, err := crypto.ParseKey(os.Getenv("STORE_SECRETS_KEY"))
	if err != nil {
		t.Skip("STORE_SECRETS_KEY is not set in backend/.env")
	}
	mc := connect(t, "DATABASE_URL", "mc_api")
	mig := connect(t, "MIGRATION_DATABASE_URL", "mc_migrator")
	store := connect(t, "PEER_DATABASE_URL", "store_api")
	ctx := context.Background()

	t.Run("store_role_cannot_read_business_records", func(t *testing.T) {
		wantDenied(t, store, `SELECT id FROM vault.items LIMIT 1`)
		wantDenied(t, store, `SELECT value_ciphertext FROM vault.items LIMIT 1`)
		wantDenied(t, store, `SELECT * FROM vault.integration_tests LIMIT 1`)
		wantDenied(t, store, `INSERT INTO vault.items (id, kind, name, value_ciphertext, value_nonce, wrapped_key, wrapped_key_nonce)
			VALUES ($1::uuid, 'record', 'x', '\x00', '\x000000000000000000000000', '\x00', '\x000000000000000000000000')`, randUUID())
		wantDenied(t, store, `INSERT INTO vault.store_secrets (name, ciphertext, nonce) VALUES ('test_nope', '\x00', '\x000000000000000000000000')`)
		wantDenied(t, store, `UPDATE vault.store_secrets SET ciphertext = '\x00'`)
	})

	t.Run("mission_control_writes_and_the_store_decrypts", func(t *testing.T) {
		name := "test_" + randHex(6)
		t.Cleanup(func() {
			if _, err := mig.Exec(ctx, `DELETE FROM vault.store_secrets WHERE name = $1`, name); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		})
		plain := "plain-" + randHex(8)
		ct, nonce, err := crypto.SealStoreSecret(key, name, []byte(plain))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := mc.Exec(ctx, `INSERT INTO vault.store_secrets (name, ciphertext, nonce, key_version) VALUES ($1, $2, $3, $4)`, name, ct, nonce, crypto.KeyVersion); err != nil {
			t.Fatalf("mc_api writes a store secret: %v", err)
		}
		var gotCT, gotNonce []byte
		if err := store.QueryRow(ctx, `SELECT ciphertext, nonce FROM vault.store_secrets WHERE name = $1`, name).Scan(&gotCT, &gotNonce); err != nil {
			t.Fatalf("store_api reads a store secret: %v", err)
		}
		got, err := crypto.OpenStoreSecret(key, name, gotCT, gotNonce)
		if err != nil || string(got) != plain {
			t.Fatalf("the store must decrypt what Mission Control wrote: %q %v", got, err)
		}
		if _, err := crypto.OpenStoreSecret(key, name+"x", gotCT, gotNonce); err == nil {
			t.Fatal("a store secret must not open under another name")
		}
	})
}
