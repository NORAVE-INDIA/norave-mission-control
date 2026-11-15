package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Env != EnvDevelopment || c.Port != 8200 || c.RateLimitPerMin != 120 || !c.IsDev() {
		t.Fatalf("bad defaults: %+v", c)
	}
}

func TestLoadParsesOrigins(t *testing.T) {
	c, err := Load(env(map[string]string{"PORT": "9000", "CORS_ALLOWED_ORIGINS": "http://localhost:3200/, http://127.0.0.1:3200"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 9000 || len(c.CORSOrigins) != 2 || c.CORSOrigins[0] != "http://localhost:3200" {
		t.Fatalf("bad parse: %+v", c)
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"bad env", map[string]string{"APP_ENV": "prod"}, "APP_ENV"},
		{"bad port", map[string]string{"PORT": "abc"}, "PORT"},
		{"port range", map[string]string{"PORT": "70000"}, "PORT"},
		{"bad origin", map[string]string{"CORS_ALLOWED_ORIGINS": "localhost:3100"}, "bad origin"},
		{"origin with path", map[string]string{"CORS_ALLOWED_ORIGINS": "http://a.com/x"}, "bad origin"},
		{"prod needs db", map[string]string{"APP_ENV": "production"}, "DATABASE_URL is required"},
		{"prod needs https", map[string]string{"APP_ENV": "production", "DATABASE_URL": "postgres://x/y", "CORS_ALLOWED_ORIGINS": "http://norave.in"}, "https"},
		{"db scheme", map[string]string{"DATABASE_URL": "mysql://x/y"}, "postgres://"},
		{"rate limit", map[string]string{"RATE_LIMIT_PER_MIN": "0"}, "RATE_LIMIT_PER_MIN"},
		{"staging needs origin secret", map[string]string{"APP_ENV": "staging", "DATABASE_URL": "postgres://x/y"}, "ORIGIN_SECRET"},
		{"origin secret too short", map[string]string{"ORIGIN_SECRET": "short"}, "ORIGIN_SECRET"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(env(tc.env))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error with %q, got %v", tc.want, err)
			}
		})
	}
}

func TestLoadDotEnvMissingFileIsFine(t *testing.T) {
	if err := LoadDotEnv(t.TempDir() + "/nope.env"); err != nil {
		t.Fatal(err)
	}
}

func TestLoadOriginSecret(t *testing.T) {
	secret := strings.Repeat("a", 40)
	e := stagingEnv()
	e["ORIGIN_SECRET"] = secret
	c, err := Load(env(e))
	if err != nil {
		t.Fatal(err)
	}
	if c.OriginSecret != secret {
		t.Fatalf("origin secret not read")
	}
}

// stagingEnv is a complete, valid staging setting set tests start from.
func stagingEnv() map[string]string {
	return map[string]string{
		"APP_ENV": "staging", "DATABASE_URL": "postgres://x/y", "ORIGIN_SECRET": strings.Repeat("o", 40),
		"PUBLIC_BASE_URL": "https://mc.example.com", "SESSION_SECRET": strings.Repeat("s", 40),
		"TOTP_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32)), "TURNSTILE_SECRET_KEY": "secret",
		"VAULT_MASTER_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32)), "STORE_SECRETS_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32)),
		"INTERNAL_HMAC_KEYS": "k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)), "STORE_INTERNAL_URL": "https://store.example.com",
		"STORE_PUBLIC_URL": "https://store.example.com",
	}
}

func TestLoadAuthDevelopmentDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.SessionSecret) < 32 {
		t.Fatalf("development should generate a session secret, got %d characters", len(c.SessionSecret))
	}
	c2, _ := Load(env(map[string]string{}))
	if c.SessionSecret == c2.SessionSecret {
		t.Fatal("generated session secrets must differ per start")
	}
	if c.TurnstileSecret != TurnstileTestSecret {
		t.Fatalf("development turnstile secret should be the always pass test secret")
	}
	if c.PublicBaseURL != "http://localhost:3200" {
		t.Fatalf("development public base url = %q", c.PublicBaseURL)
	}
}

func TestLoadAuthRules(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]string)
		want   string
	}{
		{"session secret required", func(m map[string]string) { delete(m, "SESSION_SECRET") }, "SESSION_SECRET is required"},
		{"session secret short", func(m map[string]string) { m["SESSION_SECRET"] = "short" }, "at least 32"},
		{"totp key required with database", func(m map[string]string) { delete(m, "TOTP_ENCRYPTION_KEY") }, "TOTP_ENCRYPTION_KEY is required"},
		{"totp key not base64", func(m map[string]string) { m["TOTP_ENCRYPTION_KEY"] = "!!!" }, "base64"},
		{"totp key wrong size", func(m map[string]string) {
			m["TOTP_ENCRYPTION_KEY"] = base64.StdEncoding.EncodeToString(make([]byte, 16))
		}, "exactly 32"},
		{"turnstile required", func(m map[string]string) { delete(m, "TURNSTILE_SECRET_KEY") }, "TURNSTILE_SECRET_KEY is required"},
		{"public base url required", func(m map[string]string) { delete(m, "PUBLIC_BASE_URL") }, "PUBLIC_BASE_URL is required"},
		{"public base url https", func(m map[string]string) { m["PUBLIC_BASE_URL"] = "http://mc.example.com" }, "https"},
		{"public base url path", func(m map[string]string) { m["PUBLIC_BASE_URL"] = "https://mc.example.com/app" }, "origin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := stagingEnv()
			tc.mutate(e)
			_, err := Load(env(e))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error with %q, got %v", tc.want, err)
			}
		})
	}
	c, err := Load(env(stagingEnv()))
	if err != nil {
		t.Fatalf("complete staging env should load: %v", err)
	}
	if len(c.TOTPKey) != 32 || c.TurnstileSecret != "secret" {
		t.Fatalf("auth settings not read: %+v", c)
	}
}

func TestLoadForJobsSkipsAuthSettings(t *testing.T) {
	if _, err := LoadForJobs(env(map[string]string{"DATABASE_URL": "postgres://x/y"})); err != nil {
		t.Fatalf("a database only job must not need the 2FA key: %v", err)
	}
	if _, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x/y"})); err == nil {
		t.Fatal("Load must demand the 2FA key whenever DATABASE_URL is set")
	}
}

// The admin command line must work with only APP_ENV, DATABASE_URL and
// PUBLIC_BASE_URL, in every environment.
func TestLoadForAdminNeedsOnlyThreeSettings(t *testing.T) {
	db := "postgres://u:p@host/db"
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"development", map[string]string{"APP_ENV": "development", "DATABASE_URL": db}},
		{"staging", map[string]string{"APP_ENV": "staging", "DATABASE_URL": db, "PUBLIC_BASE_URL": "https://staging.example.com"}},
		{"production", map[string]string{"APP_ENV": "production", "DATABASE_URL": db, "PUBLIC_BASE_URL": "https://mc.example.com/"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(env(tc.env)); tc.name != "development" && err == nil {
				t.Fatal("the server loader should still want its other settings outside development")
			}
			c, err := LoadForAdmin(env(tc.env))
			if err != nil {
				t.Fatalf("LoadForAdmin with only the three settings: %v", err)
			}
			if c.DatabaseURL != db || c.Env != tc.name || c.PublicBaseURL == "" || strings.HasSuffix(c.PublicBaseURL, "/") {
				t.Fatalf("bad config: %+v", c)
			}
		})
	}
}

func TestLoadForAdminStillChecksItsThreeSettings(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"bad env", map[string]string{"APP_ENV": "prod", "DATABASE_URL": "postgres://x/y"}, "APP_ENV"},
		{"no database", map[string]string{"APP_ENV": "development"}, "DATABASE_URL is required"},
		{"no database in production", map[string]string{"APP_ENV": "production", "PUBLIC_BASE_URL": "https://mc.example.com"}, "DATABASE_URL is required"},
		{"database scheme", map[string]string{"APP_ENV": "development", "DATABASE_URL": "mysql://x/y"}, "postgres://"},
		{"production needs a base url", map[string]string{"APP_ENV": "production", "DATABASE_URL": "postgres://x/y"}, "PUBLIC_BASE_URL is required"},
		{"production base url needs https", map[string]string{"APP_ENV": "production", "DATABASE_URL": "postgres://x/y", "PUBLIC_BASE_URL": "http://mc.example.com"}, "https"},
		{"base url with a path", map[string]string{"APP_ENV": "development", "DATABASE_URL": "postgres://x/y", "PUBLIC_BASE_URL": "http://localhost:3200/app"}, "PUBLIC_BASE_URL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LoadForAdmin(env(tc.env)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error with %q, got %v", tc.want, err)
			}
		})
	}
}

func TestLoadForAdminIgnoresServerOnlySettings(t *testing.T) {
	// Settings the API would reject do not stop the command line.
	c, err := LoadForAdmin(env(map[string]string{
		"APP_ENV": "production", "DATABASE_URL": "postgres://x/y", "PUBLIC_BASE_URL": "https://mc.example.com",
		"PORT": "abc", "RATE_LIMIT_PER_MIN": "0", "CORS_ALLOWED_ORIGINS": "http://insecure", "ORIGIN_SECRET": "short",
		"SESSION_SECRET": "short", "TOTP_ENCRYPTION_KEY": "not base64",
	}))
	if err != nil {
		t.Fatalf("server only settings must not matter: %v", err)
	}
	if c.SessionSecret != "" || c.TOTPKey != nil || c.TurnstileSecret != "" {
		t.Fatalf("sign in settings must not be read: %+v", c)
	}
}

func TestLoadMediaSettings(t *testing.T) {
	full := map[string]string{
		"R2_ACCOUNT_ID": "acct", "R2_ACCESS_KEY_ID": "key", "R2_SECRET_ACCESS_KEY": "secret", "R2_BUCKET": "norave-media",
		"MEDIA_PUBLIC_BASE_URL": "https://pub.example.dev/",
	}
	c, err := Load(env(full))
	if err != nil {
		t.Fatal(err)
	}
	if !c.MediaConfigured() || c.R2PrivateBucket != DefaultPrivateBucket || c.MediaPublicBaseURL != "https://pub.example.dev" || c.R2Bucket != "norave-media" {
		t.Fatalf("media settings: %+v", c)
	}
	own := map[string]string{"R2_PRIVATE_BUCKET": "other-private"}
	for k, v := range full {
		own[k] = v
	}
	if c, err := Load(env(own)); err != nil || c.R2PrivateBucket != "other-private" {
		t.Fatalf("private bucket: %+v %v", c, err)
	}
	// Any missing piece switches media off without stopping the app.
	for _, drop := range []string{"R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY", "R2_BUCKET", "MEDIA_PUBLIC_BASE_URL"} {
		partial := map[string]string{}
		for k, v := range full {
			if k != drop {
				partial[k] = v
			}
		}
		c, err := Load(env(partial))
		if err != nil {
			t.Fatalf("without %s: %v", drop, err)
		}
		if c.MediaConfigured() {
			t.Errorf("media must be off without %s", drop)
		}
	}
	if c, err := Load(env(map[string]string{})); err != nil || c.MediaConfigured() {
		t.Fatalf("no media settings at all: %+v %v", c, err)
	}
	for _, bad := range []string{"not a url", "ftp://x.dev", "https://x.dev/?q=1", "pub.dev"} {
		if _, err := Load(env(map[string]string{"MEDIA_PUBLIC_BASE_URL": bad})); err == nil || !strings.Contains(err.Error(), "MEDIA_PUBLIC_BASE_URL") {
			t.Errorf("%q should be refused, got %v", bad, err)
		}
	}
	// Jobs read the same settings, the operator command line does not need them.
	if c, err := LoadForJobs(env(full)); err != nil || !c.MediaConfigured() {
		t.Fatalf("jobs: %+v %v", c, err)
	}
}

func TestLoadVaultKeys(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]string)
		want   string
	}{
		{"master key required with database", func(m map[string]string) { delete(m, "VAULT_MASTER_KEY") }, "VAULT_MASTER_KEY is required"},
		{"store key required with database", func(m map[string]string) { delete(m, "STORE_SECRETS_KEY") }, "STORE_SECRETS_KEY is required"},
		{"master key not base64", func(m map[string]string) { m["VAULT_MASTER_KEY"] = "!!!" }, "VAULT_MASTER_KEY must be base64"},
		{"store key wrong size", func(m map[string]string) {
			m["STORE_SECRETS_KEY"] = base64.StdEncoding.EncodeToString(make([]byte, 16))
		}, "STORE_SECRETS_KEY must be base64"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := stagingEnv()
			tc.mutate(e)
			if _, err := Load(env(e)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error with %q, got %v", tc.want, err)
			}
		})
	}
	c, err := Load(env(stagingEnv()))
	if err != nil || !c.VaultConfigured() {
		t.Fatalf("complete staging env should have the Vault on: %v", err)
	}
}

func TestLoadVaultDevelopmentDefaults(t *testing.T) {
	c, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x/y", "TOTP_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32))}))
	if err != nil {
		t.Fatalf("development without Vault keys must still load: %v", err)
	}
	if c.VaultConfigured() {
		t.Fatal("no keys, Vault must be off")
	}
	if c.TurnstileSiteKey != TurnstileTestSiteKey {
		t.Fatalf("development site key = %q", c.TurnstileSiteKey)
	}
	e := stagingEnv()
	e["NEXT_PUBLIC_TURNSTILE_SITE_KEY"] = "0xREAL"
	if c, _ := Load(env(e)); c.TurnstileSiteKey != "0xREAL" {
		t.Fatal("site key from the environment must win")
	}
}

// Loose sign in limits are for a local run only: staging is on the public internet like production.
func TestLooseSignInLimitsOnlyOnALocalRun(t *testing.T) {
	for _, tc := range []struct {
		env  string
		want bool
	}{{EnvDevelopment, true}, {EnvStaging, false}, {EnvProduction, false}} {
		c := Config{Env: tc.env}
		_ = c.loadAuth(env(map[string]string{"APP_ENV": tc.env}))
		if c.LooseSignInLimits != tc.want {
			t.Fatalf("%s: LooseSignInLimits = %v, want %v", tc.env, c.LooseSignInLimits, tc.want)
		}
	}
}

// Cloudflare's test secrets switch the sign in check off, so production refuses them; staging may still use one.
func TestProductionRefusesTurnstileTestSecrets(t *testing.T) {
	for _, secret := range []string{TurnstileTestSecret, "2x0000000000000000000000000000000AA", " 3x0000000000000000000000000000000AA "} {
		if !IsTurnstileTestSecret(secret) {
			t.Fatalf("%q should be a test secret", secret)
		}
		c := Config{Env: EnvProduction}
		errs := c.loadAuth(env(map[string]string{"APP_ENV": EnvProduction, "TURNSTILE_SECRET_KEY": secret}))
		found := false
		for _, err := range errs {
			found = found || strings.Contains(err.Error(), "test secret")
		}
		if !found {
			t.Fatalf("production accepted the test secret %q: %v", secret, errs)
		}
	}
	if IsTurnstileTestSecret("0x4AAAAAAA-real-secret") {
		t.Fatal("a real secret is not a test secret")
	}
	e := stagingEnv()
	e["TURNSTILE_SECRET_KEY"] = TurnstileTestSecret
	if _, err := Load(env(e)); err != nil {
		t.Fatalf("staging may still run on the test secret: %v", err)
	}
}

func TestDevSkip2FAOnlyInDevelopment(t *testing.T) {
	c, err := Load(env(map[string]string{"DEV_SKIP_2FA": "true"}))
	if err != nil || !c.DevSkip2FA {
		t.Fatalf("development should allow it, got on=%v err=%v", c.DevSkip2FA, err)
	}
	for _, e := range []string{"staging", "production"} {
		_, err := Load(env(map[string]string{"APP_ENV": e, "DEV_SKIP_2FA": "true"}))
		if err == nil || !strings.Contains(err.Error(), "DEV_SKIP_2FA") {
			t.Fatalf("%s must refuse DEV_SKIP_2FA, got %v", e, err)
		}
	}
	if _, err := Load(env(map[string]string{"DEV_SKIP_2FA": "maybe"})); err == nil {
		t.Fatal("a value that is not true or false must be refused")
	}
	c, _ = Load(env(map[string]string{}))
	if c.DevSkip2FA {
		t.Fatal("it must be off unless set")
	}
}

func TestLoadStoreCalls(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	cases := []struct {
		name   string
		change func(m map[string]string)
		want   string
	}{
		{"keys required with database", func(m map[string]string) { delete(m, "INTERNAL_HMAC_KEYS") }, "INTERNAL_HMAC_KEYS is required"},
		{"store address required with database", func(m map[string]string) { delete(m, "STORE_INTERNAL_URL") }, "STORE_INTERNAL_URL is required"},
		{"short key", func(m map[string]string) {
			m["INTERNAL_HMAC_KEYS"] = "k1:" + base64.StdEncoding.EncodeToString(make([]byte, 16))
		}, "exactly 32 bytes"},
		{"bad key id", func(m map[string]string) { m["INTERNAL_HMAC_KEYS"] = "K_1:" + key }, "id:base64key"},
		{"http outside development", func(m map[string]string) { m["STORE_INTERNAL_URL"] = "http://store.example.com" }, "must use https"},
		{"path in address", func(m map[string]string) { m["STORE_INTERNAL_URL"] = "https://store.example.com/x" }, "origin"},
		{"public address required", func(m map[string]string) { delete(m, "STORE_PUBLIC_URL") }, "STORE_PUBLIC_URL is required"},
		{"public address https", func(m map[string]string) { m["STORE_PUBLIC_URL"] = "http://store.example.com" }, "STORE_PUBLIC_URL must use https"},
		{"public address path", func(m map[string]string) { m["STORE_PUBLIC_URL"] = "https://store.example.com/x" }, "STORE_PUBLIC_URL must be an origin"},
	}
	for _, c := range cases {
		e := stagingEnv()
		c.change(e)
		if _, err := Load(env(e)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
	e := stagingEnv()
	e["INTERNAL_HMAC_KEYS"] = "k2:" + key + ",k1:" + key
	cfg, err := Load(env(e))
	if err != nil || len(cfg.InternalKeys) != 2 || cfg.InternalKeys[0].ID != "k2" {
		t.Fatalf("two keys, first signs: %v %+v", err, cfg.InternalKeys)
	}
	dev := map[string]string{"APP_ENV": "development"}
	if cfg, err := Load(env(dev)); err != nil || len(cfg.InternalKeys) != 0 {
		t.Errorf("development without keys must load: %v", err)
	}
}
