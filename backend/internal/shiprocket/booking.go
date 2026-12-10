package shiprocket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Booking (Phase 5a2): make Shiprocket's order, take a tracking number with a courier (this charges the wallet), ask
// for the pickup, make the label, and cancel. Answers from Shiprocket's API docs (apidocs.shiprocket.in, 9 Dec 2026).

// Real is true for Shiprocket itself, false for the stand-in on this Mac (cmd/devshiprocket). Real bookings cost money.
func (c *Client) Real() bool { return c.base == DefaultBase }

// Item is one line of the parcel as Shiprocket declares it.
type Item struct {
	Name       string
	SKU        string
	Units      int
	PricePaise int64 // per unit, tax included
	HSN        string
}

// NewOrder is a prepaid order to make in Shiprocket. Shiprocket gets no email, so it can write to nobody.
type NewOrder struct {
	Number, Pickup                       string
	Date                                 time.Time
	FirstName, LastName, Phone           string
	Line1, Line2, City, State, Pincode   string
	Items                                []Item
	DiscountPaise                        int64
	WeightG, LengthCM, WidthCM, HeightCM int
}

// Created is Shiprocket's order and its shipment.
type Created struct{ OrderID, ShipmentID int64 }

func rupees(p int64) float64 { return float64(p) / 100 }

// CreateOrder makes the order in Shiprocket.
func (c *Client) CreateOrder(ctx context.Context, o NewOrder) (Created, error) {
	items := make([]map[string]any, 0, len(o.Items))
	var sub int64
	for _, it := range o.Items {
		items = append(items, map[string]any{"name": it.Name, "sku": it.SKU, "units": it.Units, "selling_price": rupees(it.PricePaise), "hsn": it.HSN})
		sub += it.PricePaise * int64(it.Units)
	}
	body, _ := json.Marshal(map[string]any{
		"order_id": o.Number, "order_date": o.Date.Format("2006-01-02 15:04"), "pickup_location": o.Pickup, "channel_id": "",
		"billing_customer_name": o.FirstName, "billing_last_name": o.LastName, "billing_address": o.Line1, "billing_address_2": o.Line2,
		"billing_city": o.City, "billing_pincode": o.Pincode, "billing_state": o.State, "billing_country": "India", "billing_email": "",
		"billing_phone": o.Phone, "shipping_is_billing": true, "order_items": items, "payment_method": "Prepaid",
		"shipping_charges": 0, "total_discount": rupees(o.DiscountPaise), "sub_total": rupees(sub - o.DiscountPaise),
		"length": o.LengthCM, "breadth": o.WidthCM, "height": o.HeightCM, "weight": float64(o.WeightG) / 1000,
	})
	var out struct {
		OrderID    any    `json:"order_id"`
		ShipmentID any    `json:"shipment_id"`
		Message    string `json:"message"`
	}
	if err := c.call(ctx, http.MethodPost, "/orders/create/adhoc", body, &out); err != nil {
		return Created{}, fmt.Errorf("shiprocket create order: %w", err)
	}
	oid, _ := strconv.ParseInt(numberText(out.OrderID), 10, 64)
	sid, _ := strconv.ParseInt(numberText(out.ShipmentID), 10, 64)
	if oid <= 0 || sid <= 0 {
		return Created{}, &Error{Status: http.StatusUnprocessableEntity, Message: clip(orText(out.Message, "Shiprocket made no order."), 300)}
	}
	return Created{OrderID: oid, ShipmentID: sid}, nil
}

// AWB is the tracking number a courier gave.
type AWB struct {
	Code, Courier string
}

// AssignAWB takes a tracking number with a courier. This is the call that charges the Shiprocket wallet.
func (c *Client) AssignAWB(ctx context.Context, shipmentID int64, courierID int) (AWB, error) {
	return c.assignAWB(ctx, map[string]any{"shipment_id": shipmentID, "courier_id": courierID})
}

func (c *Client) assignAWB(ctx context.Context, req map[string]any) (AWB, error) {
	body, _ := json.Marshal(req)
	var out struct {
		Status   int `json:"awb_assign_status"`
		Response struct {
			Data struct {
				Code    string `json:"awb_code"`
				Courier string `json:"courier_name"`
				Error   string `json:"awb_assign_error"`
			} `json:"data"`
		} `json:"response"`
		Message string `json:"message"`
	}
	if err := c.call(ctx, http.MethodPost, "/courier/assign/awb", body, &out); err != nil {
		return AWB{}, fmt.Errorf("shiprocket tracking number: %w", err)
	}
	code := strings.TrimSpace(out.Response.Data.Code)
	if out.Status != 1 || code == "" {
		return AWB{}, &Error{Status: http.StatusUnprocessableEntity, Message: clip(orText(out.Response.Data.Error, orText(out.Message, "No tracking number was given.")), 300)}
	}
	return AWB{Code: clip(code, 40), Courier: clip(out.Response.Data.Courier, 80)}, nil
}

// AskPickup asks the courier to collect the parcel. It answers the pickup day ("2026-12-10"), "" when Shiprocket gave
// none, and nil when the pickup was already asked for.
func (c *Client) AskPickup(ctx context.Context, shipmentID int64) (string, error) {
	body, _ := json.Marshal(map[string]any{"shipment_id": []int64{shipmentID}})
	var out struct {
		Status   int `json:"pickup_status"`
		Response struct {
			Date string `json:"pickup_scheduled_date"`
		} `json:"response"`
		Message string `json:"message"`
	}
	err := c.call(ctx, http.MethodPost, "/courier/generate/pickup", body, &out)
	var refused *Error
	if errors.As(err, &refused) && strings.Contains(strings.ToLower(refused.Message), "already") {
		return "", nil // "Already in Pickup Queue": asked before, nothing more to do
	}
	if err != nil {
		return "", fmt.Errorf("shiprocket pickup: %w", err)
	}
	if out.Status != 1 {
		return "", &Error{Status: http.StatusUnprocessableEntity, Message: clip(orText(out.Message, "The pickup was not booked."), 300)}
	}
	if d := strings.TrimSpace(out.Response.Date); len(d) >= 10 {
		if _, perr := time.Parse("2006-01-02", d[:10]); perr == nil {
			return d[:10], nil
		}
	}
	return "", nil
}

// Label makes the shipping label and answers its link (a PDF).
func (c *Client) Label(ctx context.Context, shipmentID int64) (string, error) {
	body, _ := json.Marshal(map[string]any{"shipment_id": []int64{shipmentID}})
	var out struct {
		Created int    `json:"label_created"`
		URL     string `json:"label_url"`
		Message string `json:"message"`
	}
	if err := c.call(ctx, http.MethodPost, "/courier/generate/label", body, &out); err != nil {
		return "", fmt.Errorf("shiprocket label: %w", err)
	}
	u, err := url.Parse(strings.TrimSpace(out.URL))
	if out.Created != 1 || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || len(out.URL) > 1000 {
		return "", &Error{Status: http.StatusUnprocessableEntity, Message: clip(orText(out.Message, "No label was made."), 300)}
	}
	return u.String(), nil
}

// Cancel cancels Shiprocket's order; the wallet gets the charge back.
func (c *Client) Cancel(ctx context.Context, orderID int64) error {
	body, _ := json.Marshal(map[string]any{"ids": []int64{orderID}})
	if err := c.call(ctx, http.MethodPost, "/orders/cancel", body, nil); err != nil {
		return fmt.Errorf("shiprocket cancel: %w", err)
	}
	return nil
}

// Wallet is the money left in the Shiprocket wallet, in paise.
func (c *Client) Wallet(ctx context.Context) (int64, error) {
	var out struct {
		Data struct {
			Balance any `json:"balance_amount"`
		} `json:"data"`
	}
	if err := c.call(ctx, http.MethodGet, "/account/details/wallet-balance", nil, &out); err != nil {
		return 0, fmt.Errorf("shiprocket wallet: %w", err)
	}
	f, err := strconv.ParseFloat(numberText(out.Data.Balance), 64)
	if err != nil {
		return 0, errors.New("shiprocket wallet: no balance in the answer")
	}
	return int64(math.Round(f * 100)), nil
}

func orText(s, or string) string {
	if strings.TrimSpace(s) == "" {
		return or
	}
	return s
}
