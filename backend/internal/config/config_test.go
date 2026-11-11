package config

import (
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
	c, err := Load(env(map[string]string{"APP_ENV": "staging", "DATABASE_URL": "postgres://x/y", "ORIGIN_SECRET": secret}))
	if err != nil {
		t.Fatal(err)
	}
	if c.OriginSecret != secret {
		t.Fatalf("origin secret not read")
	}
}
