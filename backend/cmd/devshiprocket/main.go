// Command devshiprocket is a stand-in Shiprocket for a local run (Phase 5a): Shiprocket has no test mode and every
// booking is paid, so a local Mission Control books against this instead, with SHIPROCKET_BASE=http://127.0.0.1:8193
// in backend/.env. It listens only on 127.0.0.1 and refuses to start outside development. Any API user signs in.
//
// Pin codes that start with 9 (army post offices) are reached by no courier, so the address check can be seen. Booking
// (5a2) charges a pretend wallet of ₹2,500 kept in memory; the first pickup ask of a parcel going to a pin code that ends
// in 7 fails, so "Ask for the pickup again" can be seen.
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
	"strconv"
	"strings"
	"sync"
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
			{"pickup_location": "Studio", "pin_code": 110001, "is_primary_location": 1, "name": "Studio desk", "address": "1 Studio Lane",
				"city": "New Delhi", "state": "Delhi", "phone": "9000000000", "email": "studio@example.invalid"}}}})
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
	book(mux, signedIn)
	return mux
}

// shipment is one parcel booked with the stand-in.
type shipment struct {
	order, pincode string
	awb            string
	charged        int64
	asked          int
	isReturn       bool
}

var rates = map[int]struct {
	name  string
	paise int64
}{43: {"Delhivery Surface", 7200}, 12: {"Xpressbees Air", 11850}, 54: {"Ekart Surface", 6400}}

// book adds Shiprocket's booking calls: create an order, take a tracking number, ask for the pickup, the label, cancel
// and the wallet.
func book(mux *http.ServeMux, signedIn func(http.HandlerFunc) http.HandlerFunc) {
	var mu sync.Mutex
	wallet := int64(250000)
	next := int64(5000)
	ships := map[int64]*shipment{}
	read := func(r *http.Request, v any) bool { return json.NewDecoder(r.Body).Decode(v) == nil }
	mux.HandleFunc("POST /orders/create/adhoc", signedIn(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			OrderID string `json:"order_id"`
			Pincode string `json:"billing_pincode"`
		}
		if !read(r, &in) || in.OrderID == "" {
			reply(w, http.StatusUnprocessableEntity, map[string]string{"message": "Order id is required"})
			return
		}
		mu.Lock()
		next++
		id := next
		ships[id] = &shipment{order: in.OrderID, pincode: in.Pincode}
		mu.Unlock()
		slog.Info("Order made in the stand-in Shiprocket", "order", in.OrderID, "shipment", id)
		reply(w, http.StatusOK, map[string]any{"order_id": id, "shipment_id": id, "status": "NEW"})
	}))
	// A return (5b3): picked up at the shopper's pin code, so a pin code ending in 7 fails its first pickup ask, as for orders.
	mux.HandleFunc("POST /orders/create/return", signedIn(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			OrderID string `json:"order_id"`
			Pincode string `json:"pickup_pincode"`
		}
		if !read(r, &in) || in.OrderID == "" {
			reply(w, http.StatusUnprocessableEntity, map[string]string{"message": "Order id is required"})
			return
		}
		mu.Lock()
		next++
		id := next
		ships[id] = &shipment{order: in.OrderID, pincode: in.Pincode, isReturn: true}
		mu.Unlock()
		slog.Info("Return made in the stand-in Shiprocket", "return", in.OrderID, "shipment", id)
		reply(w, http.StatusOK, map[string]any{"order_id": id, "shipment_id": id, "status": "RETURN PENDING"})
	}))
	mux.HandleFunc("POST /courier/assign/awb", signedIn(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Shipment int64 `json:"shipment_id"`
			Courier  int   `json:"courier_id"`
			IsReturn int   `json:"is_return"`
		}
		_ = read(r, &in)
		mu.Lock()
		defer mu.Unlock()
		if sh := ships[in.Shipment]; in.IsReturn == 1 && in.Courier == 0 && sh != nil && sh.isReturn {
			in.Courier = 43 // Shiprocket's pick for a return
		}
		sh, rate := ships[in.Shipment], rates[in.Courier]
		switch {
		case sh == nil || rate.name == "":
			reply(w, http.StatusOK, map[string]any{"awb_assign_status": 0, "response": map[string]any{"data": map[string]any{"awb_assign_error": "Courier or shipment not found"}}})
		case sh.awb != "":
			reply(w, http.StatusBadRequest, map[string]string{"message": "AWB is already assigned"})
		case wallet < rate.paise:
			reply(w, http.StatusOK, map[string]any{"awb_assign_status": 0, "response": map[string]any{"data": map[string]any{"awb_assign_error": "Insufficient wallet balance, please recharge"}}})
		default:
			wallet -= rate.paise
			sh.charged = rate.paise
			sh.awb = "SR" + strconv.FormatInt(in.Shipment, 10) + "IN"
			slog.Info("Tracking number given by the stand-in Shiprocket", "order", sh.order, "courier", rate.name, "tracking", sh.awb, "wallet_left", wallet)
			reply(w, http.StatusOK, map[string]any{"awb_assign_status": 1, "response": map[string]any{"data": map[string]any{"awb_code": sh.awb, "courier_name": rate.name}}})
		}
	}))
	shipmentOf := func(r *http.Request) *shipment {
		var in struct {
			IDs []int64 `json:"shipment_id"`
		}
		if !read(r, &in) || len(in.IDs) != 1 {
			return nil
		}
		return ships[in.IDs[0]]
	}
	mux.HandleFunc("POST /courier/generate/pickup", signedIn(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		sh := shipmentOf(r)
		if sh == nil || sh.awb == "" {
			reply(w, http.StatusBadRequest, map[string]string{"message": "Please assign AWB first"})
			return
		}
		sh.asked++
		if sh.asked == 1 && strings.HasSuffix(sh.pincode, "7") {
			reply(w, http.StatusBadRequest, map[string]string{"message": "Pickup could not be scheduled for today, try again"})
			return
		}
		day := time.Now().Add(24*time.Hour).Format("2006-01-02") + " 11:00:00"
		reply(w, http.StatusOK, map[string]any{"pickup_status": 1, "response": map[string]any{"pickup_scheduled_date": day}})
	}))
	mux.HandleFunc("POST /courier/generate/label", signedIn(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		sh := shipmentOf(r)
		if sh == nil || sh.awb == "" {
			reply(w, http.StatusBadRequest, map[string]string{"message": "Please assign AWB first"})
			return
		}
		reply(w, http.StatusOK, map[string]any{"label_created": 1, "label_url": "http://" + addr + "/label/" + sh.awb})
	}))
	mux.HandleFunc("GET /label/{awb}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = fmt.Fprintf(w, "Stand-in Shiprocket label\n\nTracking number %s\n", r.PathValue("awb"))
	})
	mux.HandleFunc("POST /orders/cancel", signedIn(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs []int64 `json:"ids"`
		}
		_ = read(r, &in)
		mu.Lock()
		defer mu.Unlock()
		for _, id := range in.IDs {
			if sh := ships[id]; sh != nil {
				wallet += sh.charged // Shiprocket gives the charge back
				delete(ships, id)
				slog.Info("Order cancelled in the stand-in Shiprocket", "order", sh.order)
			}
		}
		reply(w, http.StatusOK, map[string]any{"status_code": 200, "message": "Order cancelled"})
	}))
	mux.HandleFunc("GET /account/details/wallet-balance", signedIn(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		reply(w, http.StatusOK, map[string]any{"data": map[string]any{"balance_amount": strconv.FormatFloat(float64(wallet)/100, 'f', 2, 64)}})
	}))
}
