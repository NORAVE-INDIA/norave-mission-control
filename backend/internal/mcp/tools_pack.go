package mcp

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// Packing and dispatching many orders at once (Phase 18, F4b), as Pack together and Match tracking do on the screen.

// shipReady says why an order cannot leave now, or "".
func shipReady(o orderHead) string {
	switch {
	case o.Status != "packed":
		return o.Number + " is " + o.state() + "; only a packed order is dispatched."
	case o.Hold != nil:
		return o.Number + " is on hold: release it first (release_order)."
	case o.asked():
		return o.Number + " has a request to cancel: an owner or admin settles it first."
	}
	return ""
}

var boxInput = withDescription("The packed box: its weight and size.", object([]string{"weight_g", "length_cm", "width_cm", "height_cm"}, map[string]any{
	"weight_g":  map[string]any{"type": "integer", "minimum": 1, "description": "The packed box's weight in grams."},
	"length_cm": map[string]any{"type": "integer", "minimum": 1, "description": "Length in cm."},
	"width_cm":  map[string]any{"type": "integer", "minimum": 1, "description": "Width in cm."},
	"height_cm": map[string]any{"type": "integer", "minimum": 1, "description": "Height in cm."},
}))

// withDescription adds a description to a schema.
func withDescription(desc string, schema map[string]any) map[string]any {
	schema["description"] = desc
	return schema
}

// boxArg reads and checks the box.
func boxArg(args map[string]any) (orders.Box, error) {
	m, _ := args["box"].(map[string]any)
	n := func(k string) int { v, _ := intArg(m, k); return v }
	b := orders.Box{WeightG: n("weight_g"), LengthCM: n("length_cm"), WidthCM: n("width_cm"), HeightCM: n("height_cm")}
	return b, problemWords(b.Check())
}

// chosenOrders reads orders: [{id, version, tracking}] and each order as it is now, refusing one that moved.
func chosenOrders(ctx context.Context, s *Server, args map[string]any) ([]map[string]any, []orderHead, error) {
	raw, _ := args["orders"].([]any)
	if len(raw) == 0 || len(raw) > orders.MaxTogether {
		return nil, nil, plainError(fmt.Sprintf("Send orders, 1 to %d, each with its id and version from get_order or list_orders.", orders.MaxTogether))
	}
	items := make([]map[string]any, 0, len(raw))
	heads := make([]orderHead, 0, len(raw))
	for _, it := range raw {
		m, _ := it.(map[string]any)
		id, err := idArg(m, "id", "order")
		if err != nil {
			return nil, nil, err
		}
		v, ok := intArg(m, "version")
		if !ok {
			return nil, nil, plainError("Each order needs its version from get_order or list_orders.")
		}
		o, err := readOrder(ctx, s, id)
		if err != nil {
			return nil, nil, err
		}
		if v != o.Version {
			return nil, nil, plainError(fmt.Sprintf("%s changed since it was read: read it again and send version %d.", o.Number, o.Version))
		}
		items = append(items, map[string]any{"id": id, "version": v, "tracking": trimmed(m, "tracking")})
		heads = append(heads, o)
	}
	return items, heads, nil
}

// orderItems is the schema of a list of orders, each with its id, version and more.
func orderItems(desc string, more map[string]any, required ...string) map[string]any {
	props := map[string]any{"id": text("The order's id.", 36), "version": map[string]any{"type": "integer", "description": "The order's version."}}
	maps.Copy(props, more)
	return map[string]any{"type": "array", "minItems": 1, "maxItems": orders.MaxTogether, "description": desc,
		"items": object(append([]string{"id", "version"}, required...), props)}
}

var packOrdersCard = Card{
	Name: "pack_orders", Title: "Pack orders", Part: "Orders", Kind: Confirm, Perm: auth.PermOrdersFulfil,
	Does:    "Marks one or many paid orders packed into the same kind of box; each gets its GST invoice at once.",
	When:    "Each order with the version from list_orders or get_order. Weigh and measure the packed box first.",
	Returns: "each order packed with its invoice number, or why it was refused; a refused one never stops the rest.",
	Rules:   "An invoice takes the next number in the series and is never deleted, so pack only what is really packed. An order with gift true carries no prices in its box: the invoice goes outside it.",
	Next:    "paper_link for the piece labels, invoices and a gift's card, then ship_orders.",
	Screen:  "Orders, To pack, open the order and Mark packed (or tick many and Pack together).",
	Input:   object([]string{"orders", "box"}, map[string]any{"orders": orderItems("The orders packed.", nil), "box": boxInput}),
	Covers:  []string{"GET /orders/{id}", "POST /orders/pack-many"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		box, err := boxArg(args)
		if err != nil {
			return "", err
		}
		_, heads, err := chosenOrders(ctx, s, args)
		if err != nil {
			return "", err
		}
		var ok, not []string
		for _, o := range heads {
			switch {
			case o.Status != "paid":
				not = append(not, o.Number+" ("+o.state()+")")
			case o.Hold != nil:
				not = append(not, o.Number+" (on hold)")
			case o.asked():
				not = append(not, o.Number+" (asked to cancel)")
			default:
				ok = append(ok, o.Number)
			}
		}
		if len(ok) == 0 {
			return "", plainError("None of these can be packed: " + andList(not) + ".")
		}
		out := fmt.Sprintf("Pack %s into a %d by %d by %d cm box of %d g. Each gets its GST invoice now, numbered in the series.",
			andList(ok), box.LengthCM, box.WidthCM, box.HeightCM, box.WeightG)
		if len(not) > 0 {
			out += " Left as they are: " + andList(not) + "."
		}
		return out, nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		box, err := boxArg(args)
		if err != nil {
			return nil, err
		}
		items, _, err := chosenOrders(ctx, s, args)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			delete(it, "tracking")
		}
		return s.call(ctx, http.MethodPost, "/orders/pack-many", nil, map[string]any{"orders": items, "box": box})
	},
}

var shipOrdersCard = Card{
	Name: "ship_orders", Title: "Dispatch orders", Part: "Orders", Kind: Confirm, Perm: auth.PermOrdersFulfil,
	Does:    "Dispatches packed orders with their tracking numbers: one order with any courier from the delivery settings, or many with Shiprocket. Each shopper is emailed the tracking at once.",
	When:    "Each order with its version and tracking number. courier and charge_rupees only for one order; without a courier it goes with Shiprocket.",
	Returns: "the order on its way, or for many each order dispatched or why not.",
	Rules:   "The shopper's On its way email goes at once and cannot be called back; a wrong number is fixed with correct_tracking.",
	Next:    "paper_link handover for the courier's sheet.",
	Screen:  "Orders, Packed, open the order and Dispatch (or Match tracking from the Shiprocket file).",
	Input: object([]string{"orders"}, map[string]any{
		"orders":        orderItems("The orders dispatched, each with its tracking number.", map[string]any{"tracking": text("Its tracking number.", 30)}, "tracking"),
		"courier":       text("The courier's name as in the delivery settings, for one order.", 80),
		"charge_rupees": map[string]any{"type": "number", "minimum": 0, "description": "What the courier charged for this parcel, in rupees, for one order."},
	}),
	Covers: []string{"GET /orders/{id}", "GET /delivery", "POST /orders/{id}/ship", "POST /orders/dispatch-many"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		items, heads, err := shipCheck(ctx, s, args)
		if err != nil {
			return "", err
		}
		courier := trimmed(args, "courier")
		if courier == "" {
			courier = orders.ShiprocketCourier
		}
		lines := make([]string, 0, len(heads))
		for i, o := range heads {
			lines = append(lines, o.Number+" (tracking "+items[i]["tracking"].(string)+")")
		}
		charge := ""
		if p, ok := paiseArg(args, "charge_rupees"); ok {
			charge = ", the courier charged " + rupees(p)
		}
		return "Dispatch " + andList(lines) + " with " + courier + charge + ". Each shopper is emailed the tracking at once.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		items, _, err := shipCheck(ctx, s, args)
		if err != nil {
			return nil, err
		}
		if courier := trimmed(args, "courier"); courier != "" {
			it := items[0]
			body := map[string]any{"courier": courier, "tracking": it["tracking"], "version": it["version"]}
			if p, ok := paiseArg(args, "charge_rupees"); ok {
				body["charge_paise"] = p
			}
			return s.call(ctx, http.MethodPost, "/orders/"+it["id"].(string)+"/ship", nil, body)
		}
		return s.call(ctx, http.MethodPost, "/orders/dispatch-many", nil, map[string]any{"orders": items})
	},
}

// shipCheck reads the orders to dispatch and refuses, before anyone is asked, what the dispatch would refuse.
func shipCheck(ctx context.Context, s *Server, args map[string]any) ([]map[string]any, []orderHead, error) {
	items, heads, err := chosenOrders(ctx, s, args)
	if err != nil {
		return nil, nil, err
	}
	courier := trimmed(args, "courier")
	_, charged := args["charge_rupees"]
	if (courier != "" || charged) && len(items) > 1 {
		return nil, nil, plainError("courier and charge_rupees go with one order; many orders go with Shiprocket, so leave both out.")
	}
	if charged && courier == "" {
		return nil, nil, plainError("charge_rupees goes with a courier: name the courier, Shiprocket too.")
	}
	if charged {
		if p, ok := paiseArg(args, "charge_rupees"); !ok || p > orders.MaxCharge {
			return nil, nil, plainError("charge_rupees is what the courier charged, up to ₹1,00,000.")
		}
	}
	if courier == "" {
		courier = orders.ShiprocketCourier
	}
	list, err := couriersNow(ctx, s)
	if err != nil {
		return nil, nil, err
	}
	var bad []string // every order's problem at once, so a long list is fixed in one go
	for i, o := range heads {
		if why := shipReady(o); why != "" {
			bad = append(bad, why)
		} else if err := orders.CourierProblem(list, courier, items[i]["tracking"].(string)); err != nil {
			bad = append(bad, o.Number+": "+problemWords(err).Error())
		}
	}
	if len(bad) > 0 {
		return nil, nil, plainError(strings.Join(bad, " "))
	}
	return items, heads, nil
}
