// Package config reads every setting once at start up into a typed struct.
// Nothing else in the backend reads environment variables for app settings.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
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
}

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
func Load(getenv func(string) string) (Config, error) {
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
	switch c.Env {
	case EnvDevelopment, EnvStaging, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be development, staging or production, got %q", c.Env))
	}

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
	if c.DatabaseURL != "" {
		if u, err := url.Parse(c.DatabaseURL); err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
			errs = append(errs, fmt.Errorf("DATABASE_URL must be a postgres:// URL"))
		}
	}
	return c, errors.Join(errs...)
}

func intOr(s string, def int) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return def, nil
	}
	return strconv.Atoi(s)
}
