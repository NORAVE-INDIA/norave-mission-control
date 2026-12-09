package shiprocket

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// TestReturnPickupSendsBothAddresses (5b3): the return is picked up at the shopper's address and delivered to our
// pickup address, Shiprocket picks the courier, and the tracking number is asked for as a return.
func TestReturnPickupSendsBothAddresses(t *testing.T) {
	var mu sync.Mutex
	sent := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		sent[r.URL.Path] = body
		mu.Unlock()
		switch r.URL.Path {
		case "/auth/login":
			_, _ = io.WriteString(w, `{"token":"t1"}`)
		case "/settings/company/pickup":
			_, _ = io.WriteString(w, `{"data":{"shipping_address":[{"pickup_location":"Home","name":"Simran","address":"12 Mill Road","address_2":"Near the park",
				"city":"Noida","state":"Uttar Pradesh","pin_code":201301,"phone":"9876543210","email":"house@example.invalid","is_primary_location":1}]}}`)
		case "/orders/create/return":
			_, _ = io.WriteString(w, `{"order_id":381248157,"shipment_id":380640380,"status":"RETURN PENDING"}`)
		case "/courier/assign/awb":
			_, _ = io.WriteString(w, `{"awb_assign_status":1,"response":{"data":{"awb_code":"RT1490811234567","courier_name":"Delhivery Reverse"}}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := For(srv.URL, "a@b.c", "pw-return")
	ctx := context.Background()
	home, err := c.Pickup(ctx)
	if err != nil || home.Contact != "Simran" || home.Line1 != "12 Mill Road" || home.City != "Noida" || home.Phone != "9876543210" {
		t.Fatalf("pickup address = %+v, %v", home, err)
	}
	got, err := c.CreateReturnOrder(ctx, ReturnOrder{Number: "R-1028", Date: time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC),
		FirstName: "Aarav", LastName: "Mehta", Phone: "9123456789", Line1: "4 Lake View", City: "Pune", State: "Maharashtra", Pincode: "411001",
		To: home, Items: []Item{{Name: "Ranch Boot, M", SKU: "BOOT-M", Units: 1, PricePaise: 149900, HSN: "6403"}},
		Reason: "Exchange for another size", WeightG: 1500, LengthCM: 35, WidthCM: 25, HeightCM: 15})
	if err != nil || got != (Created{OrderID: 381248157, ShipmentID: 380640380}) {
		t.Fatalf("create return = %+v, %v", got, err)
	}
	r := sent["/orders/create/return"]
	for k, want := range map[string]any{"order_id": "R-1028", "pickup_customer_name": "Aarav", "pickup_address": "4 Lake View", "pickup_pincode": "411001",
		"pickup_phone": "9123456789", "shipping_customer_name": "Simran", "shipping_address": "12 Mill Road", "shipping_pincode": "201301",
		"shipping_city": "Noida", "payment_method": "Prepaid", "sub_total": 1499.0, "weight": 1.5} {
		if r[k] != want {
			t.Errorf("%s = %v, want %v", k, r[k], want)
		}
	}
	items, _ := r["order_items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["return_reason"] != "Exchange for another size" {
		t.Errorf("items = %v", r["order_items"])
	}
	awb, err := c.AssignReturnAWB(ctx, got.ShipmentID)
	if err != nil || awb != (AWB{Code: "RT1490811234567", Courier: "Delhivery Reverse"}) {
		t.Fatalf("return awb = %+v, %v", awb, err)
	}
	if a := sent["/courier/assign/awb"]; a["is_return"] != 1.0 || a["courier_id"] != nil {
		t.Errorf("assign = %v, want is_return 1 and Shiprocket's pick", a)
	}
}
