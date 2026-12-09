// Command devshiprocket is a stand-in Shiprocket for a local run (Phase 5a): Shiprocket has no test mode and every
// booking is paid, so a local Mission Control books against this instead, with SHIPROCKET_BASE=http://127.0.0.1:8193
// in backend/.env. It listens only on 127.0.0.1 and refuses to start outside development. Any API user signs in.
//
// Pin codes that start with 9 (army post offices) are reached by no courier, so the address check can be seen.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

const addr = "127.0.0.1:8193"

func main() {
	if err := config.LoadDotEnv(".env"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	logging.Init(logging.OptionsFromEnv("SHIP", "33", os.Getenv))
	if env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))); env != "" && env != config.EnvDevelopment {
		slog.Error("The stand-in Shiprocket only runs in development", "app_env", env)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		slog.Error("The stand-in Shiprocket could not listen", "err", err)
		os.Exit(1)
	}
	srv := &http.Server{Handler: routes(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()
	slog.Info("Stand-in Shiprocket ready", "address", "http://"+addr)
	if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("The stand-in Shiprocket stopped", "err", err)
	}
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/login", func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusOK, map[string]string{"token": "stand-in-token"})
	})
	signedIn := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer stand-in-token" {
				reply(w, http.StatusUnauthorized, map[string]string{"message": "Token has expired"})
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("GET /settings/company/pickup", signedIn(func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusOK, map[string]any{"data": map[string]any{"shipping_address": []map[string]any{
			{"pickup_location": "Studio", "pin_code": 110001, "is_primary_location": 1}}}})
	}))
	mux.HandleFunc("GET /courier/serviceability/", signedIn(func(w http.ResponseWriter, r *http.Request) {
		to := r.URL.Query().Get("delivery_postcode")
		if strings.HasPrefix(to, "9") {
			reply(w, http.StatusOK, map[string]any{"status": 404, "message": "Delivery postcode not serviceable"})
			return
		}
		slog.Info("Couriers asked for a pin code", "pincode", to)
		reply(w, http.StatusOK, map[string]any{"status": 200, "data": map[string]any{"recommended_courier_company_id": 43,
			"available_courier_companies": []map[string]any{
				{"courier_company_id": 43, "courier_name": "Delhivery Surface", "estimated_delivery_days": "4", "rating": 4.6, "rate": 72},
				{"courier_company_id": 12, "courier_name": "Xpressbees Air", "estimated_delivery_days": "2", "rating": 4.2, "rate": 118.5},
				{"courier_company_id": 54, "courier_name": "Ekart Surface", "estimated_delivery_days": "5", "rating": 3.9, "rate": 64},
			}}})
	}))
	return mux
}
