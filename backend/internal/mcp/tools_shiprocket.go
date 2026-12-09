package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// Shiprocket by API (Phase 5a): the address check before dispatch, and (5a2) booking.

var markAddressRightCard = orderCard(Card{
	Name: "mark_address_right", Title: "Say a flagged address is right",
	Does: "Marks a paid or packed order's address as right after the address check asked for a look. " +
		"It stops needing one until the address changes. The check looks for no courier, no house number, a very short address or a made up phone.",
	When:    "Read get_order first: address_check lists what looked wrong. Only once the shopper confirmed it, or it is plainly right; otherwise change_order_address.",
	Returns: "the address marked right.",
	Screen:  "Orders, open the order, Delivery, It is right.",
}, orderStep{path: "address-check/fine",
	ready: func(o orderHead) string {
		if o.AddressCheck == nil || o.AddressCheck.FineAt != nil {
			return o.Number + "'s address has nothing waiting on a look."
		}
		return ""
	},
	words: func(o orderHead, _ map[string]any) string {
		return "Mark the address of " + o.Number + " as right. The check found: " + strings.Join(o.AddressCheck.Problems, " ") +
			" It stops needing a look until the address changes."
	}}, nil)

var getCouriersCard = Card{
	Name: "get_couriers", Title: "Read the couriers for a packed order", Part: "Orders", Kind: Read, Perm: auth.PermOrdersFulfil,
	Does: "Lists every courier Shiprocket offers for a packed order's parcel, with its price, days on the road and rating, " +
		"Shiprocket's pick, and the Shiprocket wallet balance.",
	When:    "Before book_shiprocket. A test order, one on hold or one without its box is refused with why.",
	Returns: "list (id, name, days, rating, rate_paise), recommended (a courier id), wallet_paise, and refused when booking is not possible here.",
	Screen:  "Orders, open a packed order, Pack and dispatch, Book with Shiprocket.",
	Input:   object([]string{"id"}, map[string]any{"id": text("The order's id from list_orders.", 36)}),
	Covers:  []string{"GET /orders/{id}/shiprocket/couriers"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "order")
		if err != nil {
			return nil, err
		}
		return s.get(ctx, "/orders/"+id+"/shiprocket/couriers", nil)
	},
}

var bookShiprocketStep = orderStep{path: "shiprocket/book", versioned: true,
	ready: func(o orderHead) string {
		switch {
		case o.Status != "packed":
			return o.Number + " is " + o.state() + ". Only a packed order is booked."
		case o.Hold != nil:
			return o.Number + " is on hold: " + o.Hold.Reason
		case o.asked():
			return o.Number + "'s shopper asked to cancel. Answer that first."
		}
		return ""
	},
	body: func(_ context.Context, _ *Server, args map[string]any) (map[string]any, error) {
		c, ok := intArg(args, "courier_id")
		if !ok || c < 1 {
			return nil, plainError("courier_id is the id of a courier from get_couriers.")
		}
		return map[string]any{"courier_id": c}, nil
	},
	words: func(o orderHead, _ map[string]any) string {
		return "Book " + o.Number + " with Shiprocket and dispatch it. The courier's price comes out of the Shiprocket wallet, " +
			"the pickup is asked for, and the shopper is emailed the tracking."
	}}

var bookShiprocketCard = withCourier(orderCard(Card{
	Name: "book_shiprocket", Title: "Book a packed order with Shiprocket",
	Does: "Books a packed order with a courier through Shiprocket and dispatches it. The courier's price is charged to the Shiprocket wallet " +
		"and kept as the parcel charge, the pickup is asked for, and the shopper gets the On its way email.",
	When:    "Read get_couriers first and pass one of its ids; Shiprocket's pick is the usual choice. Booking costs money, so name the courier and price to the person.",
	Returns: "the order's status (shipped) and version.",
	Next:    "get_order shows the booking: the pickup day, or ask_pickup_again when the pickup failed.",
	Screen:  "Orders, open a packed order, Pack and dispatch, Book with Shiprocket.",
}, bookShiprocketStep, map[string]any{"courier_id": map[string]any{"type": "integer", "description": "A courier id from get_couriers."}}, "courier_id"))

// withCourier adds the courier's name, price and days to the booking's preview, from the couriers offered now, so
// the person says yes to what is charged.
func withCourier(c Card) Card {
	c.Covers = append(c.Covers, "GET /orders/{id}/shiprocket/couriers")
	base := c.Preview
	c.Preview = func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		line, err := base(ctx, s, args)
		if err != nil {
			return "", err
		}
		id, _ := idArg(args, "id", "order")
		raw, err := s.get(ctx, "/orders/"+id+"/shiprocket/couriers", nil)
		if err != nil {
			return "", err
		}
		var choice orders.CourierChoice
		if err := json.Unmarshal(raw, &choice); err != nil {
			return "", err
		}
		if choice.Refused != "" {
			return "", plainError(choice.Refused)
		}
		want, _ := intArg(args, "courier_id")
		for _, co := range choice.List {
			if co.ID == want {
				return line + fmt.Sprintf(" Courier: %s, %s, about %d days on the road.", co.Name, rupees(co.RatePaise), co.Days), nil
			}
		}
		return "", plainError("courier_id is not one of the couriers get_couriers lists for this order now.")
	}
	return c
}

var askPickupAgainCard = orderCard(Card{
	Name: "ask_pickup_again", Title: "Ask Shiprocket for a pickup again",
	Does:    "Asks Shiprocket again to collect a booked parcel whose pickup was not booked, and makes its label if it has none.",
	When:    "Only when get_order shows booking.pickup_error.",
	Returns: "ok, or Shiprocket's reason when it still did not book the pickup.",
	Screen:  "Orders, open the order, Pack and dispatch, Ask for the pickup again.",
}, orderStep{path: "shiprocket/pickup",
	ready: func(o orderHead) string {
		if o.Booking == nil || o.Booking.PickupError == "" || o.Booking.Cancellable {
			return o.Number + " has no failed pickup to ask for again."
		}
		return ""
	},
	words: func(o orderHead, _ map[string]any) string {
		return "Ask Shiprocket again to pick up " + o.Number + " (" + o.Booking.Courier + ")."
	}}, nil)

var cancelBookingCard = orderCard(Card{
	Name: "cancel_booking", Title: "Cancel a Shiprocket booking",
	Does:    "Cancels in Shiprocket a booking the order did not leave with, giving the courier's price back to the Shiprocket wallet.",
	When:    "Only when get_order shows booking.cancellable, for example the shopper asked to cancel while it was being booked.",
	Returns: "ok; the order can be booked again or dispatched by hand.",
	Screen:  "Orders, open the order, Pack and dispatch, Cancel the booking.",
}, orderStep{path: "shiprocket/cancel",
	ready: func(o orderHead) string {
		if o.Booking == nil || !o.Booking.Cancellable {
			return o.Number + " has no booking to cancel: a parcel that left with its booking is stopped through Shiprocket."
		}
		return ""
	},
	words: func(o orderHead, _ map[string]any) string {
		return "Cancel the Shiprocket booking of " + o.Number + ". The wallet gets the courier's price back."
	}}, nil)

var bookTogetherCard = Card{
	Name: "book_together", Title: "Book many packed orders with Shiprocket", Part: "Orders", Kind: Confirm, Perm: auth.PermOrdersFulfil,
	Does: "Books packed orders with Shiprocket on batch day, each with Shiprocket's pick of courier for its pin code, and dispatches them. " +
		"Each courier's price comes out of the Shiprocket wallet, each pickup is asked for, and each shopper gets the On its way email.",
	When: "Each order with the version from list_orders or get_order. To choose a courier for one order, use get_couriers and book_shiprocket instead.",
	Returns: "orders: each order booked or why not, a refused one never stops the rest; left: orders not reached in this call, send them again; " +
		"stopped: why no more can be booked now (the wallet, the pickup address, Shiprocket not answering).",
	Rules:  "Booking costs money and the shoppers' emails cannot be called back, so book only what is packed and ready to leave.",
	Next:   "get_order for each booking's pickup day; ask_pickup_again where a pickup failed.",
	Screen: "Orders, Packed, tick the orders, Book with Shiprocket.",
	Input:  object([]string{"orders"}, map[string]any{"orders": orderItems("The packed orders to book.", nil)}),
	Covers: []string{"GET /orders/{id}", "POST /orders/book-many"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, heads, err := chosenOrders(ctx, s, args)
		if err != nil {
			return "", err
		}
		var ok, not []string
		for _, o := range heads {
			if why := bookShiprocketStep.ready(o); why != "" {
				not = append(not, why)
				continue
			}
			ok = append(ok, o.Number)
		}
		if len(ok) == 0 {
			return "", plainError("None of these can be booked. " + strings.Join(not, " "))
		}
		out := "Book " + andList(ok) + " with Shiprocket, each with Shiprocket's pick of courier, and dispatch them. " +
			"Each courier's price comes out of the Shiprocket wallet and each shopper is emailed the tracking."
		if len(not) > 0 {
			out += " Left as they are: " + strings.Join(not, " ")
		}
		return out, nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		items, _, err := chosenOrders(ctx, s, args)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			delete(it, "tracking")
		}
		return s.call(ctx, http.MethodPost, "/orders/book-many", nil, map[string]any{"orders": items})
	},
}
