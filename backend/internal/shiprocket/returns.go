package shiprocket

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// Return pickups (Phase 5b3): a return order picked up at the shopper's address and delivered to our pickup address,
// then a tracking number asked for as a return with Shiprocket's pick of courier. Fields from Shiprocket's API docs
// (apidocs.shiprocket.in, "Create a return order"), read 9 Dec 2026.

// ReturnOrder is a return to make in Shiprocket: the shopper's address it is picked up from, our address it goes to,
// the pieces coming back and the box.
type ReturnOrder struct {
	Number                               string // the request's number, R-1028
	Date                                 time.Time
	FirstName, LastName, Phone           string
	Line1, Line2, City, State, Pincode   string
	To                                   Pickup
	Items                                []Item
	Reason                               string
	WeightG, LengthCM, WidthCM, HeightCM int
}

// CreateReturnOrder makes the return order in Shiprocket. Shiprocket gets no shopper email, so it writes to nobody.
func (c *Client) CreateReturnOrder(ctx context.Context, o ReturnOrder) (Created, error) {
	items := make([]map[string]any, 0, len(o.Items))
	var sub int64
	for _, it := range o.Items {
		items = append(items, map[string]any{"name": it.Name, "sku": it.SKU, "units": it.Units, "selling_price": rupees(it.PricePaise),
			"hsn": it.HSN, "return_reason": o.Reason})
		sub += it.PricePaise * int64(it.Units)
	}
	body, _ := json.Marshal(map[string]any{
		"order_id": o.Number, "order_date": o.Date.Format("2006-01-02"), "channel_id": "",
		"pickup_customer_name": o.FirstName, "pickup_last_name": o.LastName, "pickup_address": o.Line1, "pickup_address_2": o.Line2,
		"pickup_city": o.City, "pickup_state": o.State, "pickup_country": "India", "pickup_pincode": o.Pincode, "pickup_email": "",
		"pickup_phone":           o.Phone,
		"shipping_customer_name": o.To.Contact, "shipping_last_name": "", "shipping_address": o.To.Line1, "shipping_address_2": o.To.Line2,
		"shipping_city": o.To.City, "shipping_state": o.To.State, "shipping_country": "India", "shipping_pincode": o.To.Pincode,
		"shipping_email": o.To.Email, "shipping_phone": o.To.Phone,
		"order_items": items, "payment_method": "Prepaid", "total_discount": 0, "sub_total": rupees(sub),
		"length": o.LengthCM, "breadth": o.WidthCM, "height": o.HeightCM, "weight": float64(o.WeightG) / 1000,
	})
	var out struct {
		OrderID    any    `json:"order_id"`
		ShipmentID any    `json:"shipment_id"`
		Message    string `json:"message"`
	}
	if err := c.call(ctx, http.MethodPost, "/orders/create/return", body, &out); err != nil {
		return Created{}, fmt.Errorf("shiprocket create return: %w", err)
	}
	oid, _ := strconv.ParseInt(numberText(out.OrderID), 10, 64)
	sid, _ := strconv.ParseInt(numberText(out.ShipmentID), 10, 64)
	if oid <= 0 || sid <= 0 {
		return Created{}, &Error{Status: http.StatusUnprocessableEntity, Message: clip(orText(out.Message, "Shiprocket made no return."), 300)}
	}
	return Created{OrderID: oid, ShipmentID: sid}, nil
}

// AssignReturnAWB takes the return's tracking number with Shiprocket's pick of courier. This charges the wallet.
func (c *Client) AssignReturnAWB(ctx context.Context, shipmentID int64) (AWB, error) {
	return c.assignAWB(ctx, map[string]any{"shipment_id": shipmentID, "is_return": 1})
}
