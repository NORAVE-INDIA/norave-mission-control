// Command api runs the NORAVE Mission Control API.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/app"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if err := run(); err != nil {
		slog.Error("Mission Control API could not start", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	logging.Init(logging.OptionsFromEnv("MC", "35", os.Getenv))
	logging.InstallHTTPTransport()

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	// If a Vault key ever reaches a log line, it is redacted.
	for _, k := range [][]byte{cfg.VaultMasterKey, cfg.StoreSecretsKey} {
		if len(k) > 0 {
			logging.RegisterSecret(base64.StdEncoding.EncodeToString(k))
		}
	}

	for _, k := range cfg.InternalKeys {
		logging.RegisterSecret(base64.StdEncoding.EncodeToString(k.Key))
	}

	var pinger httpapi.Pinger
	var pool *pgxpool.Pool
	if cfg.DatabaseURL == "" {
		slog.Warn("database not configured")
	} else {
		var err error
		pool, err = db.Open(cfg.DatabaseURL, "norave-mc-api")
		if err != nil {
			return err
		}
		defer pool.Close()
		pinger = pool
		if cfg.IsDev() {
			go checkDatabase(pool, db.Name(pool))
		}
		// The built-in AI bots are added or refreshed in the background; a failure leaves the built-in words in use.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err := aiwrite.SeedBots(ctx, pool); err != nil {
				slog.Warn("AI bots were not added", "error", err)
			}
		}()
	}

	started := time.Now()
	deps := httpapi.Deps{
		Env: cfg.Env, Version: version, CORSOrigins: cfg.CORSOrigins,
		RateLimitPerMin: cfg.RateLimitPerMin, RequestTimeout: cfg.RequestTimeout,
		DB: pinger, Started: started, OriginSecret: cfg.OriginSecret,
	}
	if pool == nil {
		// No database means nobody can sign in, so the protected routes stay
		// closed (the router refuses them) and only the health checks answer.
		slog.Warn("Sign in is off because there is no database, every /v1 route will answer 401")
	} else {
		app.Wire(&deps, app.Params{Config: cfg, Pool: pool, Pinger: pinger, Started: started, Version: version, Media: mediaService(cfg, pool)})
	}
	handler := httpapi.NewRouter(deps)

	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		// Above the 55 second limit of the image routes and below Cloud Run's 60.
		WriteTimeout:   58 * time.Second,
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 1 << 16,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		slog.Info("server started", "name", "Mission Control API", "addr", "http://localhost:"+strconv.Itoa(cfg.Port), "env", cfg.Env, "version", version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("listen on port %d: %w", cfg.Port, err)
		}
	case <-ctx.Done():
	}

	start := time.Now()
	slog.Info("server stopping")
	shutCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	slog.Info("server stopped", "duration_ms", time.Since(start).Milliseconds())
	return nil
}

// mediaService builds the media library, or returns nil (the media routes then
// answer 503) when the R2 settings are not all there.
func mediaService(cfg config.Config, pool *pgxpool.Pool) *media.Service {
	if !cfg.MediaConfigured() {
		slog.Warn("Media storage is not set up, the media library is off until R2 settings are added")
		return nil
	}
	store, err := r2.New(r2.Config{AccountID: cfg.R2AccountID, AccessKeyID: cfg.R2AccessKeyID, SecretAccessKey: cfg.R2SecretAccessKey})
	if err != nil {
		slog.Error("Media storage could not be set up", "error", err)
		return nil
	}
	return media.NewService(pool, store, media.Settings{
		PublicBucket: cfg.R2Bucket, PrivateBucket: cfg.R2PrivateBucket, PublicBaseURL: cfg.MediaPublicBaseURL,
	}, nil)
}

// checkDatabase pings once at start up in development so a wrong
// DATABASE_URL shows up straight away in the terminal.
func checkDatabase(pool httpapi.Pinger, name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := time.Now()
	if err := pool.Ping(ctx); err != nil {
		slog.Warn("database unreachable", "error", err)
		return
	}
	slog.Info("database ready", "database", name, "duration_ms", time.Since(start).Milliseconds())
}
