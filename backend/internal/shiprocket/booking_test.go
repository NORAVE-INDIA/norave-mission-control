package shiprocket

import (
	"context"
	"errors"
	"testing"
)

func TestBookingStepsReadShiprocketsAnswers(t *testing.T) {
	srv, _ := fake(t, map[string]string{
		"/orders/create/adhoc":            `{"order_id":281248157,"shipment_id":"280640380","status":"NEW"}`,
		"/courier/assign/awb":             `{"awb_assign_status":1,"response":{"data":{"awb_code":"19041424751540","courier_name":"Delhivery Surface"}}}`,
		"/courier/generate/pickup":        `{"pickup_status":1,"response":{"pickup_scheduled_date":"2026-12-10 11:00:00"}}`,
		"/courier/generate/label":         `{"label_created":1,"label_url":"https://kr-shipmultichannel.s3.amazonaws.com/l.pdf"}`,
		"/account/details/wallet-balance": `{"data":{"balance_amount":"1234.56"}}`,
		"/orders/cancel":                  `{"status_code":200}`,
	}, false)
	c := For(srv.URL, "a@b.c", "pw-book")
	ctx := context.Background()
	got, err := c.CreateOrder(ctx, NewOrder{Number: "NRV-1001", Items: []Item{{Name: "Hat", Units: 1, PricePaise: 349900}}})
	if err != nil || got != (Created{OrderID: 281248157, ShipmentID: 280640380}) {
		t.Fatalf("create = %+v, %v", got, err)
	}
	awb, err := c.AssignAWB(ctx, got.ShipmentID, 43)
	if err != nil || awb != (AWB{Code: "19041424751540", Courier: "Delhivery Surface"}) {
		t.Fatalf("awb = %+v, %v", awb, err)
	}
	if day, err := c.AskPickup(ctx, got.ShipmentID); err != nil || day != "2026-12-10" {
		t.Fatalf("pickup = %q, %v", day, err)
	}
	if u, err := c.Label(ctx, got.ShipmentID); err != nil || u != "https://kr-shipmultichannel.s3.amazonaws.com/l.pdf" {
		t.Fatalf("label = %q, %v", u, err)
	}
	if p, err := c.Wallet(ctx); err != nil || p != 123456 {
		t.Fatalf("wallet = %d, %v", p, err)
	}
	if err := c.Cancel(ctx, got.OrderID); err != nil {
		t.Fatal(err)
	}
	if c.Real() {
		t.Fatal("a test server is not the real Shiprocket")
	}
}

func TestBookingRefusalsAreShiprocketsWords(t *testing.T) {
	srv, _ := fake(t, map[string]string{
		"/courier/assign/awb":      `{"awb_assign_status":0,"response":{"data":{"awb_assign_error":"Insufficient wallet balance"}}}`,
		"/courier/generate/label":  `{"label_created":1,"label_url":"javascript:alert(1)"}`,
		"/courier/generate/pickup": `{"pickup_status":0,"message":"Pickup not possible"}`,
	}, false)
	c := For(srv.URL, "a@b.c", "pw-refuse")
	ctx := context.Background()
	var refused *Error
	if _, err := c.AssignAWB(ctx, 1, 43); !errors.As(err, &refused) || refused.Message != "Insufficient wallet balance" {
		t.Fatalf("awb error = %v", err)
	}
	if _, err := c.Label(ctx, 1); !errors.As(err, &refused) {
		t.Fatalf("a label link that is not a web address must be refused, got %v", err)
	}
	if _, err := c.AskPickup(ctx, 1); !errors.As(err, &refused) || refused.Message != "Pickup not possible" {
		t.Fatalf("pickup error = %v", err)
	}
}
