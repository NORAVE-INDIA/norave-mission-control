package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/delivery"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// Fulfilment (Phase 18, F4b): pack, hold, address, ship, tracking, delivered, came back, send again and keep, each
// asked first; a note and the box are the team's own and change nothing shoppers see. Each preview reads the order
// and refuses, in the screen's words, what the route would refuse, so nothing the person says yes to fails after.

// orderHead is what a step needs about an order.
type orderHead struct {
	Number   string `json:"number"`
	Status   string `json:"status"`
	Version  int    `json:"version"`
	Courier  string `json:"courier"`
	Tracking string `json:"tracking"`
	Hold     *struct {
		Reason string `json:"reason"`
	} `json:"hold"`
	CameBack       *struct{}      `json:"came_back"`
	CancelRequests []cancelAskRow `json:"cancel_requests"`
	// AddressCheck is what the address check before dispatch found (5a1); nil when nothing.
	AddressCheck *struct {
		Problems []string `json:"problems"`
		FineAt   *string  `json:"fine_at"`
	} `json:"address_check"`
	// Booking is the Shiprocket booking (5a2); nil when none.
	Booking *struct {
		Courier     string `json:"courier"`
		PickupError string `json:"pickup_error"`
		Cancellable bool   `json:"cancellable"`
	} `json:"booking"`
}

type cancelAskRow struct {
	State string `json:"state"`
}

func (o orderHead) state() string { return strings.ReplaceAll(o.Status, "_", " ") }

// asked reports an open request from the shopper to cancel.
func (o orderHead) asked() bool {
	return slices.ContainsFunc(o.CancelRequests, func(r cancelAskRow) bool { return r.State == "open" })
}

func readOrder(ctx context.Context, s *Server, id string) (orderHead, error) {
	var o orderHead
	raw, err := s.get(ctx, "/orders/"+id, url.Values{"contact": {"0"}})
	if err != nil {
		return o, err
	}
	return o, json.Unmarshal(raw, &o)
}

// problemWords turns a check's field problem into the plain refusal the agent reads.
func problemWords(err error) error {
	var p *httpapi.Problem
	if !errors.As(err, &p) {
		return err
	}
	if len(p.Fields) == 0 {
		return plainError(p.Message)
	}
	return refused(p.Message, p.Fields)
}

// couriersNow are the couriers in the delivery settings, for the dispatch form's courier and tracking check.
func couriersNow(ctx context.Context, s *Server) ([]delivery.Courier, error) {
	raw, err := s.get(ctx, "/delivery", nil)
	if err != nil {
		return nil, err
	}
	var d struct {
		Couriers []delivery.Courier `json:"couriers"`
	}
	return d.Couriers, json.Unmarshal(raw, &d)
}

// orderStep is one step on one order: its route, whether it sends the version read, what the order must be, the
// body from the call (checked), and the preview sentence.
type orderStep struct {
	path      string
	versioned bool
	ready     func(o orderHead) string
	body      func(ctx context.Context, s *Server, args map[string]any) (map[string]any, error)
	words     func(o orderHead, args map[string]any) string
}

func (st orderStep) preview(ctx context.Context, s *Server, args map[string]any) (string, error) {
	id, err := idArg(args, "id", "order")
	if err != nil {
		return "", err
	}
	o, err := readOrder(ctx, s, id)
	if err != nil {
		return "", err
	}
	if v, ok := intArg(args, "version"); st.versioned && (!ok || v != o.Version) {
		return "", plainError(fmt.Sprintf("%s changed since it was read, or version is missing: read get_order again and send version %d.", o.Number, o.Version))
	}
	if st.ready != nil {
		if why := st.ready(o); why != "" {
			return "", plainError(why)
		}
	}
	if st.body != nil {
		if _, err := st.body(ctx, s, args); err != nil {
			return "", err
		}
	}
	return st.words(o, args), nil
}

func (st orderStep) run(ctx context.Context, s *Server, args map[string]any) (any, error) {
	id, err := idArg(args, "id", "order")
	if err != nil {
		return nil, err
	}
	body := map[string]any{}
	if st.body != nil {
		if body, err = st.body(ctx, s, args); err != nil {
			return nil, err
		}
	}
	if st.versioned {
		body["version"], _ = intArg(args, "version")
	}
	return s.call(ctx, http.MethodPost, "/orders/"+id+"/"+st.path, nil, body)
}

// orderCard makes a one order step's card: Confirm, orders.fulfil, unless the card names another permission.
func orderCard(c Card, st orderStep, more map[string]any, required ...string) Card {
	props := map[string]any{"id": text("The order's id from list_orders.", 36)}
	req := []string{"id"}
	if st.versioned {
		props["version"] = map[string]any{"type": "integer", "description": "The order's version from get_order."}
		req = append(req, "version")
	}
	maps.Copy(props, more)
	c.Part, c.Kind = "Orders", Confirm
	if c.Perm == "" {
		c.Perm = auth.PermOrdersFulfil
	}
	c.Input = object(append(req, required...), props)
	c.Covers = []string{"GET /orders/{id}", "POST /orders/{id}/" + st.path}
	c.Preview, c.Run = st.preview, st.run
	return c
}

// trimmed reads a text argument without the spaces around it.
func trimmed(args map[string]any, key string) string { return strings.TrimSpace(argString(args, key)) }

var holdOrderCard = orderCard(Card{
	Name: "hold_order", Title: "Hold an order",
	Does:    "Holds a paid or packed order so nobody packs or dispatches it until it is released.",
	When:    "Say why in a few words; the reason shows on the order.",
	Returns: "the order on hold.",
	Next:    "release_order once it may go ahead.",
	Screen:  "Orders, open the order, Hold.",
}, orderStep{path: "hold",
	ready: func(o orderHead) string {
		if o.Status != "paid" && o.Status != "packed" {
			return o.Number + " is " + o.state() + ", so it cannot be held."
		}
		if o.Hold != nil {
			return o.Number + " is already on hold."
		}
		return ""
	},
	body: func(_ context.Context, _ *Server, args map[string]any) (map[string]any, error) {
		if n := len([]rune(trimmed(args, "reason"))); n < 3 || n > 300 {
			return nil, plainError("reason says why, in a few words.")
		}
		return map[string]any{"reason": trimmed(args, "reason")}, nil
	},
	words: func(o orderHead, args map[string]any) string {
		return "Hold " + o.Number + " (" + o.state() + "): nobody packs or dispatches it until it is released. Reason: " + trimmed(args, "reason")
	}},
	map[string]any{"reason": text("Why it is held.", 300)}, "reason")

var releaseOrderCard = orderCard(Card{
	Name: "release_order", Title: "Release a held order",
	Does:    "Releases a held order so it can be packed or dispatched again.",
	When:    "Read get_order first.",
	Returns: "the order released.",
	Screen:  "Orders, On hold, open the order, Release.",
}, orderStep{path: "release",
	ready: func(o orderHead) string {
		if o.Hold == nil {
			return o.Number + " is not on hold."
		}
		return ""
	},
	words: func(o orderHead, _ map[string]any) string {
		return "Release " + o.Number + ": it goes back to " + o.state() + " and can be packed or dispatched. It was held for: " + o.Hold.Reason
	}}, nil)

var addressInputs = map[string]any{
	"name":       text("The name on the parcel.", 200),
	"phone":      text("The phone number for the courier.", 30),
	"line1":      text("House and street.", 300),
	"line2":      text("More of the address.", 300),
	"landmark":   text("A landmark.", 200),
	"city":       text("Town or city.", 200),
	"state_code": text("The state's two digit GST code, like 07.", 2),
	"pincode":    text("Six digit PIN code.", 6),
	"note":       text("A note for the courier.", 400),
	"reason":     text("Why it changes, like the shopper wrote in.", 1200),
}

var changeAddressCard = orderCard(Card{
	Name: "change_order_address", Title: "Change an order's address",
	Does:    "Changes where a paid order goes, before it is packed.",
	When:    "Send the whole new address and why. Only before packing.",
	Returns: "the order with its new version.",
	Rules:   "The place of supply on the invoice follows the new state.",
	Screen:  "Orders, open the order, Change the address.",
}, orderStep{path: "address", versioned: true,
	ready: func(o orderHead) string {
		if o.Status != "paid" {
			return o.Number + " is " + o.state() + ". The address is changed only before packing."
		}
		return ""
	},
	body: func(_ context.Context, _ *Server, args map[string]any) (map[string]any, error) {
		body := map[string]any{}
		for k := range addressInputs {
			body[k] = trimmed(args, k)
		}
		in := orders.AddressInput{Name: trimmed(args, "name"), Phone: trimmed(args, "phone"), Line1: trimmed(args, "line1"), Line2: trimmed(args, "line2"),
			Landmark: trimmed(args, "landmark"), City: trimmed(args, "city"), StateCode: trimmed(args, "state_code"), Pincode: trimmed(args, "pincode"),
			Note: trimmed(args, "note"), Reason: trimmed(args, "reason"), Version: 1}
		if err := in.Check(); err != nil {
			return nil, problemWords(err)
		}
		return body, nil
	},
	words: func(o orderHead, args map[string]any) string {
		var parts []string
		for _, k := range []string{"name", "line1", "line2", "landmark", "city", "pincode"} {
			if v := trimmed(args, k); v != "" {
				parts = append(parts, v)
			}
		}
		return "Send " + o.Number + " to " + strings.Join(parts, ", ") + " (state " + trimmed(args, "state_code") + "). Reason: " + trimmed(args, "reason")
	}},
	addressInputs, "name", "phone", "line1", "city", "state_code", "pincode", "reason")

var trackingInputs = map[string]any{
	"courier":  text("The courier's name as in the delivery settings.", 80),
	"tracking": text("The tracking number.", 30),
}

// trackingBody checks a courier and tracking number like the dispatch form.
func trackingBody(ctx context.Context, s *Server, args map[string]any) (map[string]any, error) {
	list, err := couriersNow(ctx, s)
	if err != nil {
		return nil, err
	}
	if err := orders.CourierProblem(list, trimmed(args, "courier"), trimmed(args, "tracking")); err != nil {
		return nil, problemWords(err)
	}
	return map[string]any{"courier": trimmed(args, "courier"), "tracking": trimmed(args, "tracking")}, nil
}

var correctTrackingCard = orderCard(Card{
	Name: "correct_tracking", Title: "Correct the tracking",
	Does:    "Corrects the courier or tracking number of an order on its way. The shopper is emailed the right one.",
	When:    "Only for a number typed wrong; a parcel that came back goes out again with send_again.",
	Returns: "the order with its new version.",
	Screen:  "Orders, open the order, Correct the tracking.",
}, orderStep{path: "tracking", versioned: true,
	ready: func(o orderHead) string {
		if o.Status != "shipped" {
			return o.Number + " is " + o.state() + "; only an order on its way has tracking to correct."
		}
		return ""
	},
	body: func(ctx context.Context, s *Server, args map[string]any) (map[string]any, error) {
		if len([]rune(trimmed(args, "reason"))) < 3 {
			return nil, plainError("reason says what was wrong, in a few words.")
		}
		body, err := trackingBody(ctx, s, args)
		if err != nil {
			return nil, err
		}
		body["reason"] = trimmed(args, "reason")
		return body, nil
	},
	words: func(o orderHead, args map[string]any) string {
		return fmt.Sprintf("Change %s's tracking from %s %s to %s %s. The shopper is emailed the right one. Reason: %s",
			o.Number, o.Courier, o.Tracking, trimmed(args, "courier"), trimmed(args, "tracking"), trimmed(args, "reason"))
	}},
	map[string]any{"courier": trackingInputs["courier"], "tracking": trackingInputs["tracking"], "reason": text("What was wrong.", 1200)},
	"courier", "tracking", "reason")

var markDeliveredCard = orderCard(Card{
	Name: "mark_delivered", Title: "Mark an order delivered",
	Does:    "Marks an order on its way as delivered on a day, when the courier's own scan did not.",
	When:    "delivered_on is the day it arrived, like 2027-01-12, not after today.",
	Returns: "the order delivered.",
	Screen:  "Orders, open the order, Delivered.",
}, orderStep{path: "deliver", versioned: true,
	ready: func(o orderHead) string {
		switch {
		case o.Status != "shipped":
			return o.Number + " is " + o.state() + "; only an order on its way is marked delivered."
		case o.CameBack != nil:
			return o.Number + " came back to us. Send it again (send_again), or take back the mark (undo_came_back)."
		}
		return ""
	},
	body: func(_ context.Context, s *Server, args map[string]any) (map[string]any, error) {
		if !pastOrToday(trimmed(args, "delivered_on"), s.Now()) {
			return nil, plainError("delivered_on is the day it arrived, like 2027-01-12, not after today.")
		}
		return map[string]any{"delivered_on": trimmed(args, "delivered_on")}, nil
	},
	words: func(o orderHead, args map[string]any) string {
		return "Mark " + o.Number + " delivered on " + day(trimmed(args, "delivered_on")) + "."
	}},
	map[string]any{"delivered_on": text("The day it arrived, like 2027-01-12.", 10)}, "delivered_on")

// pastOrToday reports whether day (2027-01-12) is a real day no later than today in IST, the team's calendar.
func pastOrToday(day string, now time.Time) bool {
	d, err := time.Parse(time.DateOnly, day)
	return err == nil && d.Format(time.DateOnly) <= now.In(ist).Format(time.DateOnly)
}

var markCameBackCard = orderCard(Card{
	Name: "mark_came_back", Title: "Mark a parcel come back",
	Does:    "Marks that a parcel on its way came back to us: refused, nobody at home, a wrong address or something else.",
	When:    "note is needed for other. Then send_again with a new tracking number, or an owner refunds it on the screen.",
	Returns: "the mark.",
	Screen:  "Orders, open the order, Came back to us.",
}, orderStep{path: "came-back",
	ready: func(o orderHead) string {
		switch {
		case o.Status != "shipped":
			return "Only a parcel on its way can come back to us; " + o.Number + " is " + o.state() + "."
		case o.CameBack != nil:
			return o.Number + " is already marked as come back."
		}
		return ""
	},
	body: func(_ context.Context, _ *Server, args map[string]any) (map[string]any, error) {
		in := orders.CameBackInput{Reason: trimmed(args, "reason"), Note: trimmed(args, "note")}
		if err := in.Check(); err != nil {
			return nil, problemWords(err)
		}
		return map[string]any{"reason": in.Reason, "note": in.Note}, nil
	},
	words: func(o orderHead, args map[string]any) string {
		return "Mark " + o.Number + " (tracking " + o.Tracking + ") as come back to us: " + orders.CameBackReasons[trimmed(args, "reason")] + "."
	}},
	map[string]any{
		"reason": map[string]any{"type": "string", "enum": slices.Sorted(maps.Keys(orders.CameBackReasons)), "description": "Why it came back."},
		"note":   text("What happened; needed for other.", 300),
	}, "reason")

var undoCameBackCard = orderCard(Card{
	Name: "undo_came_back", Title: "Take back a came back mark",
	Does:    "Takes back a came back mark made by mistake: the parcel is on its way as before.",
	When:    "Only when the parcel did not really come back.",
	Returns: "the order on its way.",
	Screen:  "Orders, open the order, Take back the mark.",
}, orderStep{path: "came-back/undo",
	ready: func(o orderHead) string {
		if o.CameBack == nil {
			return o.Number + " is not marked as come back."
		}
		return ""
	},
	words: func(o orderHead, _ map[string]any) string {
		return "Take back the came back mark on " + o.Number + ": it is on its way again with tracking " + o.Tracking + "."
	}}, nil)

var sendAgainCard = orderCard(Card{
	Name: "send_again", Title: "Send a parcel again",
	Does:    "Sends a parcel that came back out again, with its new courier and tracking number. The shopper is emailed it.",
	When:    "After mark_came_back. The same courier and number settle the mark without a new email.",
	Returns: "the order on its way.",
	Screen:  "Orders, open the order, Send again.",
}, orderStep{path: "send-again", versioned: true,
	ready: func(o orderHead) string {
		if o.CameBack == nil {
			return o.Number + " is not marked as come back to us. Use correct_tracking instead."
		}
		return ""
	},
	body: trackingBody,
	words: func(o orderHead, args map[string]any) string {
		return "Send " + o.Number + " again with " + trimmed(args, "courier") + ", tracking " + trimmed(args, "tracking") + ". The shopper is emailed it."
	}},
	trackingInputs, "courier", "tracking")

var keepOrderCard = orderCard(Card{
	Name: "keep_order", Title: "The shopper kept the order", Perm: auth.PermOrdersRefund,
	Does:    "Settles a shopper's request to cancel as kept, after speaking with them: the order goes ahead and the shopper is emailed.",
	When:    "Only after the shopper agreed. Cancelling and refunding stays on the screen (how_to).",
	Returns: "whether it was kept.",
	Screen:  "Orders, Cancellation requests, open the order, They kept it.",
}, orderStep{path: "keep",
	ready: func(o orderHead) string {
		if !o.asked() {
			return o.Number + " has no open request to cancel."
		}
		return ""
	},
	body: func(_ context.Context, _ *Server, args map[string]any) (map[string]any, error) {
		if len([]rune(trimmed(args, "note"))) > 300 {
			return nil, plainError("note is up to 300 letters.")
		}
		return map[string]any{"note": trimmed(args, "note")}, nil
	},
	words: func(o orderHead, _ map[string]any) string {
		return "Settle the request to cancel " + o.Number + " as kept: the order goes ahead and the shopper is emailed that it does."
	}},
	map[string]any{"note": text("What was agreed with the shopper.", 300)})

// returnHead is the part of an order answer_return reads: its number and its return and exchange requests (5b2).
type returnHead struct {
	Number  string `json:"number"`
	IsTest  bool   `json:"is_test"`
	Returns []struct {
		Number   string `json:"number"`
		State    string `json:"state"`
		Exchange bool   `json:"exchange"`
	} `json:"returns"`
}

// answerReturnArgs checks the call: the order, the request's number, approve or refuse, and a reason to refuse.
func answerReturnArgs(args map[string]any) (id, number, action string, err error) {
	if id, err = idArg(args, "id", "order"); err != nil {
		return "", "", "", err
	}
	number, action = strings.ToUpper(trimmed(args, "number")), trimmed(args, "action")
	if action != "approve" && action != "refuse" {
		return "", "", "", plainError("action is approve or refuse.")
	}
	if n := len([]rune(trimmed(args, "reason"))); action == "refuse" && (n == 0 || n > orders.MaxRefuseReason) {
		return "", "", "", plainError(fmt.Sprintf("reason says why it is refused, in words the shopper reads, up to %d letters.", orders.MaxRefuseReason))
	}
	return id, number, action, nil
}

var answerReturnCard = Card{
	Name: "answer_return", Title: "Answer a return or exchange", Part: "Orders", Kind: Confirm, Perm: auth.PermOrdersFulfil,
	Does:    "Approves a shopper's request to return or exchange pieces of a delivered order, or refuses it with a reason the shopper reads and is emailed. A size held for an exchange goes back on sale when refused.",
	When:    "get_order lists the order's returns with their number and state; list_orders with status returns lists the orders that have one. Approve one that is asked; refuse one that is asked or approved. Write the reason calmly, never blaming the shopper.",
	Returns: "the request's new state.",
	Next:    "The return pickup is booked from the order once it is approved.",
	Screen:  "Orders, Return requests, open the order, Approve or Refuse.",
	Input: object([]string{"id", "number", "action"}, map[string]any{
		"id":     text("The order's id from list_orders.", 36),
		"number": text("The request's number from get_order, like R-1001.", 12),
		"action": map[string]any{"type": "string", "enum": []string{"approve", "refuse"}, "description": "approve, or refuse with a reason."},
		"reason": text("Why it is refused, in words the shopper reads. Needed to refuse.", orders.MaxRefuseReason),
	}),
	Covers: []string{"GET /orders/{id}", "POST /orders/{id}/returns/{number}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, number, action, err := answerReturnArgs(args)
		if err != nil {
			return "", err
		}
		raw, err := s.get(ctx, "/orders/"+id, url.Values{"contact": {"0"}})
		if err != nil {
			return "", err
		}
		var o returnHead
		if err := json.Unmarshal(raw, &o); err != nil {
			return "", err
		}
		i := slices.IndexFunc(o.Returns, func(r struct {
			Number   string `json:"number"`
			State    string `json:"state"`
			Exchange bool   `json:"exchange"`
		}) bool {
			return r.Number == number
		})
		if i < 0 {
			return "", plainError(o.Number + " has no request " + number + ". get_order lists its returns.")
		}
		r := o.Returns[i]
		if (action == "approve" && r.State != "asked") || (action == "refuse" && r.State != "asked" && r.State != "approved") {
			return "", plainError(number + " is " + strings.ReplaceAll(r.State, "_", " ") + ", so it cannot be " + map[string]string{"approve": "approved", "refuse": "refused"}[action] + " now.")
		}
		words := "Approve " + number + " on " + o.Number + ". The shopper sees it approved on their order page."
		if action == "refuse" {
			words = "Refuse " + number + " on " + o.Number + ". The shopper is emailed this reason: \"" + trimmed(args, "reason") + "\""
			if r.Exchange {
				words += " The size held for the exchange goes back on sale."
			}
		}
		if o.IsTest {
			words += " This is a test order."
		}
		return words, nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, number, action, err := answerReturnArgs(args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/orders/"+id+"/returns/"+url.PathEscape(number), nil, map[string]any{"action": action, "reason": trimmed(args, "reason")})
	},
}

var addOrderNoteCard = Card{
	Name: "add_order_note", Title: "Add a team note", Part: "Orders", Kind: Direct, Perm: auth.PermOrdersFulfil,
	Does:    "Adds a note for the team on an order. Shoppers never see it.",
	When:    "For what the team should know about this order.",
	Returns: "whether it was added.",
	Screen:  "Orders, open the order, Notes.",
	Input:   object([]string{"id", "body"}, map[string]any{"id": text("The order's id.", 36), "body": text("The note.", 1000)}),
	Covers:  []string{"POST /orders/{id}/notes"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "order")
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/orders/"+id+"/notes", nil, map[string]any{"body": trimmed(args, "body")})
	},
}

var setBoxCard = Card{
	Name: "set_box", Title: "Correct the box or e-way bill", Part: "Orders", Kind: Direct, Perm: auth.PermOrdersFulfil,
	Does:    "Corrects a packed order's box weight and size, or types its e-way bill number. Shoppers never see either.",
	When:    "box for a box measured wrong at packing; eway_number when the invoice is over the e-way bill limit, before it ships.",
	Returns: "what was saved.",
	Screen:  "Orders, open the order, Box (or E-way bill).",
	Input: object([]string{"id"}, map[string]any{
		"id":          text("The order's id.", 36),
		"box":         boxInput,
		"eway_number": text("The e-way bill number.", 40),
	}),
	Covers: []string{"PUT /orders/{id}/box", "PUT /orders/{id}/eway"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "order")
		if err != nil {
			return nil, err
		}
		_, hasBox := args["box"]
		eway := trimmed(args, "eway_number")
		if !hasBox && eway == "" {
			return nil, plainError("Send box, eway_number or both.")
		}
		out := map[string]any{}
		if hasBox {
			box, err := boxArg(args)
			if err != nil {
				return nil, err
			}
			if out["box"], err = s.call(ctx, http.MethodPut, "/orders/"+id+"/box", nil, box); err != nil {
				return nil, err
			}
		}
		if eway != "" {
			if out["eway"], err = s.call(ctx, http.MethodPut, "/orders/"+id+"/eway", nil, map[string]string{"number": eway}); err != nil {
				if hasBox {
					return nil, plainError("The box was saved; the e-way bill number was not: " + err.Error())
				}
				return nil, err
			}
		}
		return out, nil
	},
}
