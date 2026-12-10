package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// Returns from an app (Phase 5b6): book the return pickup and check in a returned piece, each asked first. Approving
// or refusing is answer_return (tools_fulfil.go); settling, and above all a refund, stays on the screen (how to
// return_settle).

// returnOrder is the part of an order the return tools read: its number and its requests.
type returnOrder struct {
	Number  string                 `json:"number"`
	IsTest  bool                   `json:"is_test"`
	Returns []orders.ReturnRequest `json:"returns"`
}

// readReturn reads one request of an order, as the screen shows it.
func readReturn(ctx context.Context, s *Server, id, number string) (returnOrder, orders.ReturnRequest, error) {
	raw, err := s.get(ctx, "/orders/"+id, url.Values{"contact": {"0"}})
	if err != nil {
		return returnOrder{}, orders.ReturnRequest{}, err
	}
	var o returnOrder
	if err := json.Unmarshal(raw, &o); err != nil {
		return returnOrder{}, orders.ReturnRequest{}, err
	}
	i := slices.IndexFunc(o.Returns, func(r orders.ReturnRequest) bool { return r.Number == number })
	if i < 0 {
		return o, orders.ReturnRequest{}, plainError(o.Number + " has no request " + number + ". get_order lists its returns.")
	}
	return o, o.Returns[i], nil
}

// returnRef reads the order's id and the request's number.
func returnRef(args map[string]any) (id, number string, err error) {
	if id, err = idArg(args, "id", "order"); err != nil {
		return "", "", err
	}
	if number = strings.ToUpper(trimmed(args, "number")); number == "" {
		return "", "", plainError("number is the request's number from get_order, like R-1001.")
	}
	return id, number, nil
}

func pieceWords(p orders.ReturnPiece) string {
	words := []string{p.Name}
	for _, w := range []string{p.Size, p.Colour} {
		if w != "" {
			words = append(words, w)
		}
	}
	return strings.Join(words, ", ")
}

func piecesWords(r orders.ReturnRequest) string {
	out := make([]string, 0, len(r.Pieces))
	for _, p := range r.Pieces {
		out = append(out, pieceWords(p)+fmt.Sprintf(" (%d)", p.Quantity))
	}
	return strings.Join(out, "; ")
}

func stateWords(state string) string { return strings.ReplaceAll(state, "_", " ") }

// shortWords keeps outside words (a courier's answer) to n letters, so a preview quotes them, never carries a page.
func shortWords(w string, n int) string {
	if r := []rune(w); len(r) > n {
		return string(r[:n]) + "…"
	}
	return w
}

var returnPickupPaths = map[string]string{"shiprocket": "pickup", "by_hand": "pickup/by-hand", "again": "pickup/again"}

// bookReturnArgs checks the call: the request, how it is booked, and for one booked by hand its courier and tracking,
// cleaned as the route saves them.
func bookReturnArgs(args map[string]any) (id, number, how string, hand orders.ReturnPickup, err error) {
	if id, number, err = returnRef(args); err != nil {
		return "", "", "", hand, err
	}
	how = trimmed(args, "how")
	if _, ok := returnPickupPaths[how]; !ok {
		return "", "", "", hand, plainError("how is shiprocket, by_hand or again.")
	}
	if how == "by_hand" {
		// The route's own check, so the person never says yes to a pickup it then refuses; its field words, in order.
		if hand, err = byHand(args).Clean(); err != nil {
			var p *httpapi.Problem
			if !errors.As(err, &p) {
				return "", "", "", hand, err
			}
			var words []string
			for _, k := range []string{"courier", "tracking", "pickup_on"} {
				if w := p.Fields[k]; w != "" {
					words = append(words, k+": "+w)
				}
			}
			return "", "", "", hand, plainError(strings.Join(words, " "))
		}
	}
	return id, number, how, hand, nil
}

func byHand(args map[string]any) orders.ReturnPickupInput {
	return orders.ReturnPickupInput{Courier: trimmed(args, "courier"), Tracking: trimmed(args, "tracking"), PickupOn: trimmed(args, "pickup_on")}
}

var bookReturnPickupCard = Card{
	Name: "book_return_pickup", Title: "Book the pickup of a return or exchange", Part: "Orders", Kind: Confirm, Perm: auth.PermOrdersFulfil,
	Does: "Books the courier pickup of an approved return or exchange, with Shiprocket or as one booked by hand. " +
		"Shiprocket picks the courier and charges its wallet; by hand saves the courier and tracking number; again asks Shiprocket for a pickup it did not book. " +
		"The shopper is emailed the pickup and can no longer call the request off.",
	When: "get_order lists the order's returns with their number, state and pickup. Book one that is approved. A test order never goes to Shiprocket: " +
		"use by_hand. Use again only when the request's pickup has a pickup_error. Booking with Shiprocket costs money, so say so to the person.",
	Returns: "the pickup: courier, tracking, pickup_on, and pickup_error when Shiprocket did not book the pickup itself.",
	Next:    "Once the parcel reaches us, check_return_piece checks each piece in.",
	Screen:  "Orders, Return requests, open the order, Book the return pickup (or Booked by hand, or Ask for the pickup again).",
	Input: object([]string{"id", "number", "how"}, map[string]any{
		"id":        text("The order's id from list_orders.", 36),
		"number":    text("The request's number from get_order, like R-1001.", 12),
		"how":       map[string]any{"type": "string", "enum": []string{"shiprocket", "by_hand", "again"}, "description": "shiprocket books it, by_hand saves one booked outside, again asks Shiprocket again."},
		"courier":   text("For by_hand: the courier's name.", 80),
		"tracking":  text("For by_hand: the pickup's tracking number, 6 to 30 letters and numbers.", 30),
		"pickup_on": text("For by_hand, when known: the day it comes, like 2026-12-14.", 10),
	}),
	Covers: []string{"GET /orders/{id}", "POST /orders/{id}/returns/{number}/pickup", "POST /orders/{id}/returns/{number}/pickup/by-hand", "POST /orders/{id}/returns/{number}/pickup/again"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, number, how, hand, err := bookReturnArgs(args)
		if err != nil {
			return "", err
		}
		o, r, err := readReturn(ctx, s, id, number)
		if err != nil {
			return "", err
		}
		shiprocketTracking := r.Pickup != nil && r.Pickup.Shiprocket && r.Pickup.Tracking != ""
		var words string
		switch {
		case r.Pickup != nil && r.Pickup.Busy:
			return "", plainError("Someone is booking the pickup of " + number + " now. Wait a moment, then read get_order again.")
		case how == "again" && r.State != "approved" && r.State != "pickup_booked":
			return "", plainError(number + " is " + stateWords(r.State) + ", so it is no longer waiting for its pickup.")
		case how == "again":
			if !shiprocketTracking || r.Pickup.PickupError == "" {
				return "", plainError(number + " has no failed Shiprocket pickup to ask for again.")
			}
			words = "Ask Shiprocket again to collect " + number + " on " + o.Number + " (" + r.Pickup.Courier + "). Shiprocket's last answer, quoted: \"" + shortWords(r.Pickup.PickupError, 200) + "\"." +
				" Once Shiprocket books it, the shopper is emailed the pickup day."
		case r.State != "approved":
			return "", plainError(number + " is " + stateWords(r.State) + ", so its pickup is not booked now. Only an approved request is booked.")
		case how == "shiprocket" && o.IsTest:
			return "", plainError(o.Number + " is a test order and never goes to Shiprocket. Use how by_hand instead.")
		case how == "shiprocket":
			words = "Book the return pickup of " + number + " on " + o.Number + " with Shiprocket: " + piecesWords(r) + ". Shiprocket picks the courier and its price comes out of the Shiprocket wallet. " +
				"The shopper is emailed the pickup day and tracking number and can no longer call it off."
			if shiprocketTracking {
				words = "Finish the Shiprocket booking of " + number + " on " + o.Number + " (tracking " + r.Pickup.Tracking + "), stopped half way: nothing is booked or charged twice. " +
					"The shopper is emailed the pickup day and tracking number and can no longer call it off."
			}
			if s.Env != "production" {
				words += " This is not the live Mission Control: a real Shiprocket booking is made only there, so here it books with the stand-in Shiprocket or is refused."
			}
		case shiprocketTracking:
			return "", plainError(number + " already has a Shiprocket pickup, tracking number " + r.Pickup.Tracking + ". Use how shiprocket to finish that booking.")
		default:
			words = "Save the pickup of " + number + " on " + o.Number + " as booked by hand: " + hand.Courier + ", tracking " + hand.Tracking
			if hand.PickupOn != "" {
				words += ", coming " + hand.PickupOn
			}
			words += ". The shopper is emailed it and can no longer call it off."
		}
		if o.IsTest {
			words += " This is a test order."
		}
		return words, nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, number, how, _, err := bookReturnArgs(args)
		if err != nil {
			return nil, err
		}
		var body any
		if how == "by_hand" {
			body = byHand(args)
		}
		return s.call(ctx, http.MethodPost, "/orders/"+id+"/returns/"+url.PathEscape(number)+"/"+returnPickupPaths[how], nil, body)
	},
}

// checkReturnArgs checks the call: the request, the piece's line, fine or not, how many, and why one is not fine.
func checkReturnArgs(args map[string]any) (id, number string, in orders.ReturnCheckInput, err error) {
	if id, number, err = returnRef(args); err != nil {
		return "", "", in, err
	}
	in = orders.ReturnCheckInput{Line: strings.ToLower(trimmed(args, "line")), Outcome: trimmed(args, "outcome"), Why: trimmed(args, "why"), Note: trimmed(args, "note")}
	in.Quantity, _ = intArg(args, "quantity")
	switch {
	case in.Line == "":
		return "", "", in, plainError("line is the piece's line from get_order, under returns, pieces.")
	case in.Outcome != "fine" && in.Outcome != "not_fine":
		return "", "", in, plainError("outcome is fine or not_fine.")
	case in.Quantity < 1 || in.Quantity > 10:
		return "", "", in, plainError("quantity is how many of the piece, 1 to 10.")
	case in.Outcome == "fine":
		in.Why, in.Note = "", ""
	case orders.ReturnCheckWhys[in.Why] == "":
		return "", "", in, plainError("why is worn, tags_off, damaged or other, for a piece that is not fine.")
	case len([]rune(in.Note)) > 300:
		return "", "", in, plainError("note is up to 300 letters.")
	case in.Why == "other" && len([]rune(in.Note)) < 3:
		return "", "", in, plainError("note says what is wrong, in a few words, when why is other.")
	}
	return id, number, in, nil
}

var checkReturnPieceCard = Card{
	Name: "check_return_piece", Title: "Check in a returned piece", Part: "Orders", Kind: Confirm, Perm: auth.PermOrdersFulfil,
	Does: "Checks in pieces of a return or exchange that came back: fine ones go back in stock, noted Returned; " +
		"ones not fine (worn, tags taken off, damaged, something else) stay out of stock with why and a note. The first check tells the store the request is with us.",
	When: "With the piece in hand. get_order lists the order's returns, each piece with its line and how many are left to check. " +
		"A photo of a piece that is not fine is added only on the screen. A check is never changed after: a mistake is put right with adjust_stock.",
	Returns: "the request's state and how many of that piece are still to check.",
	Next:    "Once every piece is checked in, the request is settled on the screen (how_to_in_mission_control: settle a return).",
	Screen:  "Orders, Return requests, scan the returned piece or open the order and choose Check this piece.",
	Input: object([]string{"id", "number", "line", "outcome", "quantity"}, map[string]any{
		"id":       text("The order's id from list_orders.", 36),
		"number":   text("The request's number from get_order, like R-1001.", 12),
		"line":     text("The piece's line from get_order, under returns, pieces.", 36),
		"outcome":  map[string]any{"type": "string", "enum": []string{"fine", "not_fine"}, "description": "fine goes back in stock; not_fine stays out."},
		"quantity": map[string]any{"type": "integer", "minimum": 1, "maximum": 10, "description": "How many of this piece, at most the ones left to check."},
		"why":      map[string]any{"type": "string", "enum": []string{"worn", "tags_off", "damaged", "other"}, "description": "For not_fine: what is wrong with it."},
		"note":     text("For not_fine: a note for the team; needed when why is other.", 300),
	}),
	Covers: []string{"GET /orders/{id}", "POST /orders/{id}/returns/{number}/checks"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, number, in, err := checkReturnArgs(args)
		if err != nil {
			return "", err
		}
		o, r, err := readReturn(ctx, s, id, number)
		if err != nil {
			return "", err
		}
		if !orders.ReturnComingBack(r.State) {
			return "", plainError(number + " is " + stateWords(r.State) + ", so it is not coming back to us and its pieces are not checked in.")
		}
		i := slices.IndexFunc(r.Pieces, func(p orders.ReturnPiece) bool { return p.Line == in.Line })
		if i < 0 {
			return "", plainError(number + " has no piece on line " + in.Line + ". get_order lists its pieces.")
		}
		p := r.Pieces[i]
		if int32(in.Quantity) > p.Left { //nolint:gosec // 1 to 10, checked above
			return "", plainError(fmt.Sprintf("Only %d of %s on %s are still to check.", p.Left, pieceWords(p), number))
		}
		words := fmt.Sprintf("%d of %s on %s (%s) are still to check. Check in %d of them as ", p.Left, pieceWords(p), number, o.Number, in.Quantity)
		if in.Outcome == "fine" {
			words += "fine: they go back in stock, noted Returned."
		} else {
			words += "not fine (" + orders.ReturnCheckWhys[in.Why] + "): they stay out of stock"
			if in.Note != "" {
				words += " with the note \"" + in.Note + "\""
			}
			words += "."
		}
		if r.State != "arrived" {
			words += " The store is told the request is with us."
		}
		words += " A check is never changed after."
		if o.IsTest {
			words += " This is a test order."
		}
		return words, nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, number, in, err := checkReturnArgs(args)
		if err != nil {
			return nil, err
		}
		// One key per confirmed check, as the screen keeps one per tap: the confirm key already runs it once.
		if in.Key, err = newKey(); err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/orders/"+id+"/returns/"+url.PathEscape(number)+"/checks", nil, in)
	},
}
