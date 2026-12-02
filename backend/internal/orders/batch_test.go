package orders

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func never() bool { return false }

func TestRefundRound(t *testing.T) {
	todo := []Row{{ID: "a", Number: "NRV-1"}, {ID: "b", Number: "NRV-2"}, {ID: "c", Number: "NRV-3"}}
	clock := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }

	t.Run("refunds every order and notes a failure", func(t *testing.T) {
		got := refundRound(todo, now, time.Second, never, func(id string) error {
			if id == "b" {
				return &httpapi.Problem{Status: http.StatusConflict, Message: "It may be packed already."}
			}
			return nil
		})
		if got.Refunded != 2 || len(got.Failed) != 1 || got.Failed[0].Number != "NRV-2" || got.Failed[0].Message != "It may be packed already." {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("a plain error reads kindly", func(t *testing.T) {
		got := refundRound(todo[:1], now, time.Second, never, func(string) error { return errors.New("boom") })
		if len(got.Failed) != 1 || strings.Contains(got.Failed[0].Message, "boom") {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("stops starting refunds once the budget is spent", func(t *testing.T) {
		calls := 0
		got := refundRound(todo, now, time.Second, never, func(string) error {
			calls++
			clock = clock.Add(2 * time.Second)
			return nil
		})
		if calls != 1 || got.Refunded != 1 {
			t.Fatalf("calls %d, got %+v", calls, got)
		}
	})
	t.Run("stops when the person has gone", func(t *testing.T) {
		calls := 0
		got := refundRound(todo, now, time.Hour, func() bool { return calls > 0 }, func(string) error { calls++; return nil })
		if calls != 1 || got.Refunded != 1 {
			t.Fatalf("calls %d, got %+v", calls, got)
		}
	})
	t.Run("nothing to do", func(t *testing.T) {
		got := refundRound(nil, now, time.Second, never, func(string) error { t.Fatal("no call"); return nil })
		if got.Refunded != 0 || got.Failed == nil {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestBatchReason(t *testing.T) {
	if batchReason("  ok ") != "" {
		t.Fatal("too short must be refused")
	}
	if got := batchReason("maker closed"); got != "Batch called off: maker closed" {
		t.Fatalf("got %q", got)
	}
	long := batchReason(strings.Repeat("é", 1000))
	if utf8.RuneCountInString(long) != 300 {
		t.Fatalf("got %d letters", utf8.RuneCountInString(long))
	}
}

func TestIsLongRoute(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{http.MethodPost, "/v1/orders/abc/cancel", true},
		{http.MethodPost, "/v1/batches/abc/refund-orders", true},
		{http.MethodPost, "/v1/orders/abc/refund-after-left", true},
		{http.MethodPost, "/v1/orders/pack-many", true},
		{http.MethodGet, "/v1/orders/pack-many", false},
		{http.MethodGet, "/v1/orders/abc/cancel", false},
		{http.MethodPost, "/v1/batches/abc/call-off", false},
		{http.MethodPost, "/v1/orders//cancel", false},
		{http.MethodPost, "/v1/orders/abc/refund-orders", false},
	} {
		r, _ := http.NewRequest(c.method, c.path, nil)
		if got := IsLongRoute(r); got != c.want {
			t.Errorf("%s %s = %v", c.method, c.path, got)
		}
	}
}

// TestClip keeps the reason sent to the store within its 300 bytes, never cutting a letter in two (13b-3d).
func TestClip(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{{"abc", 3, "abc"}, {"abcd", 3, "abc"}, {"aé", 2, "a"}, {"", 3, ""}} {
		if got := clip(c.in, c.n); got != c.want {
			t.Errorf("clip(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}
