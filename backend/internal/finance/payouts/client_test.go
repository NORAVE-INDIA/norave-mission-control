package payouts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func instant(context.Context, time.Duration) error { return nil }

// Phase 10a: the recon is read page by page until a short page, with the keys as basic auth.
func TestReconPages(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		if user != "rzp_live_x" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		calls = append(calls, r.URL.Query().Get("skip"))
		skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
		n := 1000
		if skip >= 1000 {
			n = 3
		}
		items := make([]map[string]any, n)
		for i := range items {
			items[i] = map[string]any{"entity_id": fmt.Sprintf("pay_%d", skip+i), "type": "payment", "amount": 100, "settled": true}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"entity": "collection", "count": n, "items": items})
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, KeyID: "rzp_live_x", Secret: "secret", Wait: instant}
	rows, err := c.Recon(context.Background(), 2026, 12)
	if err != nil || len(rows) != 1003 || len(calls) != 2 || calls[1] != "1000" {
		t.Errorf("pages: %d rows, calls %v, %v", len(rows), calls, err)
	}
	c.Secret = "wrong"
	if _, err := c.Recon(context.Background(), 2026, 12); !errors.Is(err, ErrRefused) {
		t.Errorf("wrong keys: %v", err)
	}
}

// A 429 is waited out and tried again; a server error, a garbled answer or no answer is "could not be reached".
func TestClientTrouble(t *testing.T) {
	tries := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("year") {
		case "2026":
			tries++
			if tries == 1 {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_, _ = w.Write([]byte(`{"items":[]}`))
		case "2025":
			w.WriteHeader(http.StatusBadGateway)
		default:
			_, _ = w.Write([]byte(`<html>not json`))
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, KeyID: "k", Secret: "s", Wait: instant}
	if _, err := c.Recon(context.Background(), 2026, 1); err != nil || tries != 2 {
		t.Errorf("a 429 then an answer: %v after %d tries", err, tries)
	}
	if _, err := c.Recon(context.Background(), 2025, 1); !errors.Is(err, ErrUnreachable) {
		t.Errorf("a 502: %v", err)
	}
	if _, err := c.Recon(context.Background(), 2024, 1); !errors.Is(err, ErrUnreachable) {
		t.Errorf("a garbled answer: %v", err)
	}
	srv.Close()
	if _, err := c.Recon(context.Background(), 2026, 1); !errors.Is(err, ErrUnreachable) {
		t.Errorf("no answer: %v", err)
	}
}

// Months are Razorpay's, in IST: just after midnight on 1 January IST is January, and December before it.
func TestMonths(t *testing.T) {
	got := months(time.Date(2026, 12, 31, 19, 0, 0, 0, time.UTC)) // 00:30 on 1 Jan 2027 in IST
	if got[0] != [2]int{2027, 1} || got[1] != [2]int{2026, 12} {
		t.Errorf("months: %v", got)
	}
}
