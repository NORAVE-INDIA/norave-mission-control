// Package config reads every setting once at start up into a typed struct.
// Nothing else in the backend reads environment variables for app settings.
package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
)

// Environment names.
const (
	EnvDevelopment = "development"
	EnvStaging     = "staging"
	EnvProduction  = "production"
)

// Config is the Mission Control API's settings.
type Config struct {
	Env             string
	Port            int
	PublicBaseURL   string
	CORSOrigins     []string
	DatabaseURL     string
	RequestTimeout  time.Duration
	ShutdownTimeout time.Duration
	RateLimitPerMin int
	// OriginSecret is the value our Cloudflare Worker sends in the origin
	// header. Empty in development turns the lock off.
	OriginSecret string
	// SessionSecret signs CSRF tokens (at least 32 characters). In development
	// an empty value becomes a random one per start, so sessions' CSRF tokens
	// stop working after a restart.
	SessionSecret string
	// TOTPKey is the AES-256 key that encrypts 2FA secrets at rest.
	TOTPKey []byte
	// DevSkip2FA (DEV_SKIP_2FA=true) lets a local development run sign in with the
	// password alone: no authenticator screen when joining or signing in, and no
	// fresh code prompts. Refused in every other environment.
	DevSkip2FA bool
	// DevGroqKey (GROQ_API_KEY) is the AI writing key for a local run only. Staging and production read the key from
	// Integrations alone, so a stray environment value never becomes the live key (Phase 2, SEO plan 3c).
	DevGroqKey string
	// DevShiprocketBase (SHIPROCKET_BASE) points a local run at the stand-in Shiprocket (cmd/devshiprocket), so
	// booking is walked without spending the wallet (Phase 5a). Read only in development; elsewhere it is Shiprocket.
	DevShiprocketBase string
	// LooseSignInLimits gives local and staging 100 sign in tries instead of 10 (owner
	// decision 2026-11-12). Always false in production.
	LooseSignInLimits bool
	// TurnstileSecret is the Cloudflare Turnstile secret used to check the sign in widget.
	TurnstileSecret string
	// VaultMasterKey wraps the data keys of Vault records (AES-256, 32 bytes). StoreSecretsKey encrypts
	// the secrets the store reads (the same key is set on the store). Both are required whenever
	// DATABASE_URL is set outside development; in development a missing key switches the Vault and
	// Integrations routes off (they answer 503) and everything else works.
	VaultMasterKey  []byte
	StoreSecretsKey []byte
	// TurnstileSiteKey is the public Turnstile key the sign in page uses when the Vault has none:
	// NEXT_PUBLIC_TURNSTILE_SITE_KEY from the API's own environment, or the test key in development.
	TurnstileSiteKey string
	// Media storage (Cloudflare R2). Optional: when any of the first five is
	// empty the media routes answer 503 and the rest of the app works.
	R2AccountID       string
	R2AccessKeyID     string
	R2SecretAccessKey string
	R2Bucket          string // public media bucket
	R2PrivateBucket   string // private bucket for quarantined uploads
	// MediaPublicBaseURL is the public address in front of media keys.
	MediaPublicBaseURL string
	// InternalKeys are the keys that sign calls to the store (INTERNAL_HMAC_KEYS, first key signs), and
	// StoreInternalURL is the store API base address they go to.
	InternalKeys     []outbox.Key
	StoreInternalURL string
	// StorePublicURL (STORE_PUBLIC_URL) is the address shoppers use for the store. Preview links open on it.
	StorePublicURL string
	// StoreProductionURL is the permanent address printed on cards, independent of preview environments.
	StoreProductionURL string
	// LiveNotifyURL (LIVE_NOTIFY_URL) is norave-live's /notify address and LiveSecret (LIVE_SECRET) its secret (S12g).
	// Both empty: no live notes, screens load as before.
	LiveNotifyURL string
	LiveSecret    string
}

// MediaConfigured reports whether every R2 setting needed for media is present.
func (c Config) MediaConfigured() bool {
	return c.R2AccountID != "" && c.R2AccessKeyID != "" && c.R2SecretAccessKey != "" &&
		c.R2Bucket != "" && c.R2PrivateBucket != "" && c.MediaPublicBaseURL != ""
}

// VaultConfigured reports whether both Vault keys are present.
func (c Config) VaultConfigured() bool {
	return len(c.VaultMasterKey) > 0 && len(c.StoreSecretsKey) > 0
}

// DefaultPrivateBucket is the private bucket used when R2_PRIVATE_BUCKET is not set.
const DefaultPrivateBucket = "norave-private"

// TurnstileTestSecret is Cloudflare's published secret that always passes.
// It is only the development default.
const TurnstileTestSecret = "1x0000000000000000000000000000000AA"

// TurnstileTestSiteKey is Cloudflare's published site key that always passes (development default).
const TurnstileTestSiteKey = "1x00000000000000000000AA"

// IsTurnstileTestSecret is true for Cloudflare's published test secrets (always passes, always fails, token
// already used). They make the robot check do nothing, so production refuses them.
func IsTurnstileTestSecret(s string) bool {
	switch strings.TrimSpace(s) {
	case TurnstileTestSecret, "2x0000000000000000000000000000000AA", "3x0000000000000000000000000000000AA":
		return true
	}
	return false
}

// defaultDevBaseURL is where the Mission Control website runs locally.
const defaultDevBaseURL = "http://localhost:3200"

// defaultDevStoreURL is where the store website runs locally.
const defaultDevStoreURL = "http://localhost:3100"

// minSessionSecret is the shortest session secret accepted.
const minSessionSecret = 32

// totpKeyBytes is the AES-256 key size.
const totpKeyBytes = 32

// minOriginSecret is the shortest origin secret accepted (a 32 byte random
// value encoded is longer than this).
const minOriginSecret = 32

// IsDev reports whether this is a local development run.
func (c Config) IsDev() bool { return c.Env == EnvDevelopment }

// LoadDotEnv loads backend/.env when it exists, without overriding variables
// already set (so PORT from the root dev script wins). Production has no
// .env file and reads only real environment variables.
func LoadDotEnv(path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := godotenv.Load(path); err != nil {
		return fmt.Errorf("load %s: %w", path, err)
	}
	return nil
}

// Load builds the config from getenv (os.Getenv in real runs) and validates it.
func Load(getenv func(string) string) (Config, error) { return load(getenv, modeServer) }

// LoadForJobs is Load without the sign in settings (session secret, 2FA key,
// Turnstile), for jobs that only read the database such as the orphan check.
func LoadForJobs(getenv func(string) string) (Config, error) { return load(getenv, modeJobs) }

// LoadForAdmin is the loader of the operator command line (cmd/admin). It reads
// only APP_ENV, DATABASE_URL and PUBLIC_BASE_URL, in every environment, so the
// tool works from a laptop with just those three. Nothing server only is
// required (no origin secret, CORS list, session secret, 2FA key or Turnstile
// secret), and DATABASE_URL is required in every environment.
func LoadForAdmin(getenv func(string) string) (Config, error) { return load(getenv, modeAdmin) }

type loadMode int

const (
	modeServer loadMode = iota // the API: everything
	modeJobs                   // jobs: no sign in settings
	modeAdmin                  // the operator command line: environment, database and base URL only
)

func load(getenv func(string) string, mode loadMode) (Config, error) {
	c := Config{
		Env:             strings.ToLower(strings.TrimSpace(getenv("APP_ENV"))),
		PublicBaseURL:   strings.TrimRight(strings.TrimSpace(getenv("PUBLIC_BASE_URL")), "/"),
		DatabaseURL:     strings.TrimSpace(getenv("DATABASE_URL")),
		OriginSecret:    strings.TrimSpace(getenv("ORIGIN_SECRET")),
		RequestTimeout:  15 * time.Second,
		ShutdownTimeout: 20 * time.Second,
		RateLimitPerMin: 120,
	}
	if c.Env == "" {
		c.Env = EnvDevelopment
	}
	var errs []error
	if c.PublicBaseURL == "" && c.IsDev() {
		c.PublicBaseURL = defaultDevBaseURL
	}
	switch c.Env {
	case EnvDevelopment, EnvStaging, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be development, staging or production, got %q", c.Env))
	}

	if mode != modeAdmin {
		errs = append(errs, c.loadServer(getenv)...)
		errs = append(errs, c.loadMedia(getenv)...)
		errs = append(errs, c.loadStoreCalls(getenv)...)
	} else if c.DatabaseURL == "" {
		errs = append(errs, fmt.Errorf("DATABASE_URL is required"))
	}
	if c.PublicBaseURL == "" {
		errs = append(errs, fmt.Errorf("PUBLIC_BASE_URL is required outside development"))
	} else if u, err := url.Parse(c.PublicBaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
		errs = append(errs, fmt.Errorf("PUBLIC_BASE_URL must be an origin like https://host[:port]"))
	} else if !c.IsDev() && u.Scheme != "https" {
		errs = append(errs, fmt.Errorf("PUBLIC_BASE_URL must use https outside development"))
	}
	if mode == modeServer {
		errs = append(errs, c.loadAuth(getenv)...)
		errs = append(errs, c.loadVault(getenv)...)
		errs = append(errs, c.loadStorePublic(getenv)...)
		errs = append(errs, c.loadStoreProduction(getenv)...)
	}
	if c.DatabaseURL != "" {
		if u, err := url.Parse(c.DatabaseURL); err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
			errs = append(errs, fmt.Errorf("DATABASE_URL must be a postgres:// URL"))
		}
	}
	return c, errors.Join(errs...)
}

// loadServer reads the settings only a running server needs: port, rate limit,
// CORS origins, the origin secret and (outside development) the database URL.
func (c *Config) loadServer(getenv func(string) string) []error {
	var errs []error
	port, err := intOr(getenv("PORT"), 8200)
	if err != nil || port < 1 || port > 65535 {
		errs = append(errs, fmt.Errorf("PORT must be a number from 1 to 65535"))
	}
	c.Port = port

	if n, err := intOr(getenv("RATE_LIMIT_PER_MIN"), 120); err != nil || n < 1 {
		errs = append(errs, fmt.Errorf("RATE_LIMIT_PER_MIN must be a positive number"))
	} else {
		c.RateLimitPerMin = n
	}

	for _, o := range strings.Split(getenv("CORS_ALLOWED_ORIGINS"), ",") {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o == "" {
			continue
		}
		u, err := url.Parse(o)
		if err != nil || u.Scheme == "" || u.Host == "" || u.Path != "" {
			errs = append(errs, fmt.Errorf("CORS_ALLOWED_ORIGINS has a bad origin %q (use scheme://host[:port])", o))
			continue
		}
		c.CORSOrigins = append(c.CORSOrigins, o)
	}

	if c.OriginSecret != "" && len(c.OriginSecret) < minOriginSecret {
		errs = append(errs, fmt.Errorf("ORIGIN_SECRET must be at least %d characters", minOriginSecret))
	}
	if !c.IsDev() {
		if c.OriginSecret == "" {
			errs = append(errs, fmt.Errorf("ORIGIN_SECRET is required outside development"))
		}
		if c.DatabaseURL == "" {
			errs = append(errs, fmt.Errorf("DATABASE_URL is required outside development"))
		}
		for _, o := range c.CORSOrigins {
			if !strings.HasPrefix(o, "https://") {
				errs = append(errs, fmt.Errorf("CORS origin %q must use https outside development", o))
			}
		}
	}
	return errs
}

func intOr(s string, def int) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return def, nil
	}
	return strconv.Atoi(s)
}

// loadAuth reads the sign in settings: session secret, 2FA key and Turnstile secret.
func (c *Config) loadAuth(getenv func(string) string) []error {
	var errs []error
	// Only a local run: staging is on the public internet, so it keeps the production limits.
	c.LooseSignInLimits = c.Env == EnvDevelopment

	if v := strings.TrimSpace(getenv("DEV_SKIP_2FA")); v != "" {
		on, err := strconv.ParseBool(v)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("DEV_SKIP_2FA must be true or false"))
		case on && !c.IsDev():
			errs = append(errs, fmt.Errorf("DEV_SKIP_2FA is only allowed when APP_ENV is development"))
		default:
			c.DevSkip2FA = on
		}
	}

	if c.IsDev() {
		c.DevGroqKey = strings.TrimSpace(getenv("GROQ_API_KEY"))
		c.DevShiprocketBase = strings.TrimSpace(getenv("SHIPROCKET_BASE"))
	}

	c.SessionSecret = strings.TrimSpace(getenv("SESSION_SECRET"))
	switch {
	case c.SessionSecret == "" && c.IsDev():
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			errs = append(errs, fmt.Errorf("could not create a development session secret: %w", err))
		} else {
			c.SessionSecret = base64.RawURLEncoding.EncodeToString(b)
			slog.Warn("Sessions reset on every restart because SESSION_SECRET is empty")
		}
	case c.SessionSecret == "":
		errs = append(errs, fmt.Errorf("SESSION_SECRET is required outside development"))
	case len(c.SessionSecret) < minSessionSecret:
		errs = append(errs, fmt.Errorf("SESSION_SECRET must be at least %d characters", minSessionSecret))
	}

	if raw := strings.TrimSpace(getenv("TOTP_ENCRYPTION_KEY")); raw != "" {
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(key) != totpKeyBytes {
			errs = append(errs, fmt.Errorf("TOTP_ENCRYPTION_KEY must be base64 of exactly %d bytes", totpKeyBytes))
		} else {
			c.TOTPKey = key
		}
	} else if c.DatabaseURL != "" {
		errs = append(errs, fmt.Errorf("TOTP_ENCRYPTION_KEY is required when DATABASE_URL is set (run scripts/dev-secrets.sh)"))
	}

	c.TurnstileSecret = strings.TrimSpace(getenv("TURNSTILE_SECRET_KEY"))
	if c.TurnstileSecret == "" {
		if c.IsDev() {
			c.TurnstileSecret = TurnstileTestSecret
		} else {
			errs = append(errs, fmt.Errorf("TURNSTILE_SECRET_KEY is required outside development"))
		}
	}
	if c.Env == EnvProduction && IsTurnstileTestSecret(c.TurnstileSecret) {
		errs = append(errs, fmt.Errorf("TURNSTILE_SECRET_KEY is a Cloudflare test secret, which turns the sign in check off; production needs the real one"))
	}
	return errs
}

// loadMedia reads the R2 settings. All of them are optional, but a public base
// URL that is set must be a clean http(s) origin or path prefix.
func (c *Config) loadMedia(getenv func(string) string) []error {
	c.R2AccountID = strings.TrimSpace(getenv("R2_ACCOUNT_ID"))
	c.R2AccessKeyID = strings.TrimSpace(getenv("R2_ACCESS_KEY_ID"))
	c.R2SecretAccessKey = strings.TrimSpace(getenv("R2_SECRET_ACCESS_KEY"))
	c.R2Bucket = strings.TrimSpace(getenv("R2_BUCKET"))
	c.R2PrivateBucket = strings.TrimSpace(getenv("R2_PRIVATE_BUCKET"))
	if c.R2PrivateBucket == "" {
		c.R2PrivateBucket = DefaultPrivateBucket
	}
	c.MediaPublicBaseURL = strings.TrimRight(strings.TrimSpace(getenv("MEDIA_PUBLIC_BASE_URL")), "/")
	if c.MediaPublicBaseURL != "" {
		u, err := url.Parse(c.MediaPublicBaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
			return []error{fmt.Errorf("MEDIA_PUBLIC_BASE_URL must be an address like https://host[/path]")}
		}
		if !c.IsDev() && u.Scheme != "https" {
			return []error{fmt.Errorf("MEDIA_PUBLIC_BASE_URL must use https outside development")}
		}
	}
	return nil
}

// LoadVault reads the Vault keys for a job that needs them (jobs skip them otherwise), for example to read the
// email settings saved in Integrations.
func (c *Config) LoadVault(getenv func(string) string) error {
	return errors.Join(c.loadVault(getenv)...)
}

// loadVault reads the two Vault keys and the fallback Turnstile site key.
func (c *Config) loadVault(getenv func(string) string) []error {
	var errs []error
	for _, k := range []struct {
		name string
		dst  *[]byte
	}{{"VAULT_MASTER_KEY", &c.VaultMasterKey}, {"STORE_SECRETS_KEY", &c.StoreSecretsKey}} {
		raw := strings.TrimSpace(getenv(k.name))
		switch {
		case raw != "":
			key, err := base64.StdEncoding.DecodeString(raw)
			if err != nil || len(key) != totpKeyBytes {
				errs = append(errs, fmt.Errorf("%s must be base64 of exactly %d bytes", k.name, totpKeyBytes))
			} else {
				*k.dst = key
			}
		case c.DatabaseURL != "" && !c.IsDev():
			errs = append(errs, fmt.Errorf("%s is required when DATABASE_URL is set outside development", k.name))
		case c.IsDev():
			slog.Warn("The Vault and Integrations are off because a key is missing", "setting", k.name)
		}
	}
	c.TurnstileSiteKey = strings.TrimSpace(getenv("NEXT_PUBLIC_TURNSTILE_SITE_KEY"))
	if c.TurnstileSiteKey == "" && c.IsDev() {
		c.TurnstileSiteKey = TurnstileTestSiteKey
	}
	return errs
}

// loadStoreCalls reads the signing keys and the store address. Both are optional in development (the dispatcher
// then leaves calls pending), required together with DATABASE_URL elsewhere.
func (c *Config) loadStoreCalls(getenv func(string) string) []error {
	var errs []error
	if raw := strings.TrimSpace(getenv("INTERNAL_HMAC_KEYS")); raw != "" {
		keys, err := outbox.ParseKeys(raw)
		if err != nil {
			errs = append(errs, err)
		}
		c.InternalKeys = keys
	}
	c.StoreInternalURL = strings.TrimRight(strings.TrimSpace(getenv("STORE_INTERNAL_URL")), "/")
	if c.StoreInternalURL != "" {
		u, err := url.Parse(c.StoreInternalURL)
		switch {
		case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "":
			errs = append(errs, fmt.Errorf("STORE_INTERNAL_URL must be an origin like https://host[:port]"))
		case !c.IsDev() && u.Scheme != "https":
			errs = append(errs, fmt.Errorf("STORE_INTERNAL_URL must use https outside development"))
		}
	}
	c.LiveNotifyURL = strings.TrimSpace(getenv("LIVE_NOTIFY_URL"))
	c.LiveSecret = strings.TrimSpace(getenv("LIVE_SECRET"))
	if c.LiveNotifyURL != "" || c.LiveSecret != "" {
		u, err := url.Parse(c.LiveNotifyURL)
		switch {
		case err != nil || u.Host == "" || (u.Scheme != "https" && (!c.IsDev() || u.Scheme != "http")):
			errs = append(errs, fmt.Errorf("LIVE_NOTIFY_URL must be the https address of norave-live's /notify"))
		case len(c.LiveSecret) < 32:
			errs = append(errs, fmt.Errorf("LIVE_SECRET must be at least 32 characters when LIVE_NOTIFY_URL is set"))
		}
	}
	if c.DatabaseURL != "" && !c.IsDev() {
		if len(c.InternalKeys) == 0 {
			errs = append(errs, fmt.Errorf("INTERNAL_HMAC_KEYS is required when DATABASE_URL is set outside development"))
		}
		if c.StoreInternalURL == "" {
			errs = append(errs, fmt.Errorf("STORE_INTERNAL_URL is required when DATABASE_URL is set outside development"))
		}
	}
	return errs
}

// loadStorePublic reads STORE_PUBLIC_URL, the store's public origin that preview links open on. Development
// defaults to the local store; every other environment must set it, over https.
func (c *Config) loadStorePublic(getenv func(string) string) []error {
	c.StorePublicURL = strings.TrimRight(strings.TrimSpace(getenv("STORE_PUBLIC_URL")), "/")
	if c.StorePublicURL == "" && c.IsDev() {
		c.StorePublicURL = defaultDevStoreURL
	}
	if c.StorePublicURL == "" {
		return []error{fmt.Errorf("STORE_PUBLIC_URL is required outside development")}
	}
	u, err := url.Parse(c.StorePublicURL)
	switch {
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil:
		return []error{fmt.Errorf("STORE_PUBLIC_URL must be an origin like https://host[:port]")}
	case !c.IsDev() && u.Scheme != "https":
		return []error{fmt.Errorf("STORE_PUBLIC_URL must use https outside development")}
	}
	return nil
}

func (c *Config) loadStoreProduction(getenv func(string) string) []error {
	c.StoreProductionURL = strings.TrimRight(strings.TrimSpace(getenv("STORE_PRODUCTION_URL")), "/")
	if c.StoreProductionURL == "" {
		c.StoreProductionURL = "https://norave.in"
	}
	u, err := url.Parse(c.StoreProductionURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Port() != "" || u.Hostname() == "localhost" {
		return []error{fmt.Errorf("STORE_PRODUCTION_URL must be the production https origin without a path or port")}
	}
	return nil
}
