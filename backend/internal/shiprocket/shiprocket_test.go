package shiprocket

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// fake is a Shiprocket that answers the given bodies by path, signing in with token "t1" then "t2".
func fake(t *testing.T, bodies map[string]string, refuseFirst bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var logins atomic.Int32
	var refused atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			n := logins.Add(1)
			_, _ = w.Write([]byte(`{"token":"t` + strconv.Itoa(int(n)) + `"}`))
			return
		}
		if refuseFirst && !refused.Swap(true) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer t") {
			t.Errorf("no token on %s", r.URL.Path)
		}
		body, ok := bodies[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Pincode not serviceable","status_code":404}`))
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &logins
}

func TestPickupTakesThePrimaryAddressAndSignsInOnce(t *testing.T) {
	srv, logins := fake(t, map[string]string{"/settings/company/pickup": `{"data":{"shipping_address":[
		{"pickup_location":"Old","pin_code":"110001","is_primary_location":0},
		{"pickup_location":"Home","pin_code":141001,"is_primary_location":1}]}}`}, false)
	c := For(srv.URL, "a@b.c", "pw-pickup")
	for range 2 {
		p, err := c.Pickup(context.Background())
		if err != nil || p.Name != "Home" || p.Pincode != "141001" {
			t.Fatalf("pickup = %+v, %v", p, err)
		}
	}
	if logins.Load() != 1 {
		t.Fatalf("signed in %d times, want 1", logins.Load())
	}
}

func TestPickupWithNoAddress(t *testing.T) {
	srv, _ := fake(t, map[string]string{"/settings/company/pickup": `{"data":{"shipping_address":[]}}`}, false)
	if _, err := For(srv.URL, "a@b.c", "pw-none").Pickup(context.Background()); !errors.Is(err, ErrNoPickup) {
		t.Fatalf("err = %v, want ErrNoPickup", err)
	}
}

func TestCouriersReadsTheListAndSignsInAgainAfterA401(t *testing.T) {
	srv, logins := fake(t, map[string]string{"/courier/serviceability/": `{"status":200,"data":{"recommended_courier_company_id":43,
		"available_courier_companies":[
		{"courier_company_id":43,"courier_name":"Delhivery Surface","estimated_delivery_days":"4","rating":4.9,"rate":54.5},
		{"courier_company_id":0,"courier_name":"Broken"},
		{"courier_company_id":12,"courier_name":"Xpressbees","estimated_delivery_days":3,"rating":4.1,"rate":70}]}}`}, true)
	got, err := For(srv.URL, "a@b.c", "pw-couriers").Couriers(context.Background(), "141001", "560001", 750)
	if err != nil {
		t.Fatal(err)
	}
	if got.Recommended != 43 || len(got.List) != 2 {
		t.Fatalf("couriers = %+v", got)
	}
	if d := got.List[0]; d.Name != "Delhivery Surface" || d.Days != 4 || d.RatePaise != 5450 || d.Rating != 4.9 {
		t.Fatalf("first = %+v", d)
	}
	if got.List[1].Days != 3 || got.List[1].RatePaise != 7000 {
		t.Fatalf("second = %+v", got.List[1])
	}
	if logins.Load() != 2 {
		t.Fatalf("signed in %d times, want 2 (once more after the 401)", logins.Load())
	}
}

func TestCouriersNoneIsAnEmptyListNotAnError(t *testing.T) {
	// A 404 answer, and a 200 answer whose own status says 404: both mean no courier reaches the pin code.
	srv, _ := fake(t, map[string]string{}, false)
	if got, err := For(srv.URL, "a@b.c", "pw-404").Couriers(context.Background(), "141001", "999999", 500); err != nil || len(got.List) != 0 {
		t.Fatalf("404: %+v, %v", got, err)
	}
	srv2, _ := fake(t, map[string]string{"/courier/serviceability/": `{"status":404,"message":"Delivery postcode not serviceable"}`}, false)
	if got, err := For(srv2.URL, "a@b.c", "pw-inner").Couriers(context.Background(), "141001", "999999", 500); err != nil || len(got.List) != 0 {
		t.Fatalf("inner 404: %+v, %v", got, err)
	}
}

func TestCouriersShiprocketDownIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			_, _ = w.Write([]byte(`{"token":"t1"}`))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	if _, err := For(srv.URL, "a@b.c", "pw-down").Couriers(context.Background(), "141001", "560001", 500); err == nil {
		t.Fatal("want an error when Shiprocket does not answer")
	}
}

// A bare 404 is a wrong address (Shiprocket's own "404 Not Found"), never "no courier": that would flag every order.
func TestCouriersBare404IsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			_, _ = w.Write([]byte(`{"token":"t1"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"404 Not Found","status_code":404}`))
	}))
	defer srv.Close()
	if _, err := For(srv.URL, "a@b.c", "pw-bare").Couriers(context.Background(), "141001", "560001", 500); err == nil {
		t.Fatal("a bare 404 must be an error")
	}
}
