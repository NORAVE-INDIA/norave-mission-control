package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/purchases"
)

// Purchase orders (Phase 18, F6b3b), through the Purchase orders screen's own routes: a draft to a maker, sent,
// received into stock, closed short or cancelled. A batch's order moves with the batch (Batches), not here.

var poViews = map[string]moneyView{
	"list":        {"/purchase-orders", []string{"state", "vendor", "q", "page", "size"}, "Purchase orders"},
	"one":         {"/purchase-orders/", []string{"id"}, "Purchase orders, open the order"},
	"running_low": {"/purchase-orders/running-low", nil, "Purchase orders, Running low"},
	"form":        {"/purchase-orders/form", []string{"po"}, "Purchase orders, New order"},
}

var getPurchaseOrdersCard = Card{
	Name: "get_purchase_orders", Title: "Read purchase orders", Part: "Expenses", Kind: Read, Perm: auth.PermPurchasesView,
	Does:    "Reads purchase orders to makers: the list, one with its sizes and what came in, the sizes running low, or what a new order can pick.",
	When:    "view list (state, vendor, q, page, size), one (id), running_low, or form (the vendors, batches and sizes an order may name; po for a draft's own). Read an order before changing it and send back its version.",
	Returns: "what the screen shows, amounts in paise; prices are left out for a role that does not see purchase costs.",
	Next:    "save_purchase_order, set_purchase_order_state or receive_purchase_order.",
	Screen:  "Purchase orders.",
	Input: object(nil, map[string]any{
		"view":   map[string]any{"type": "string", "enum": slices.Sorted(maps.Keys(poViews)), "description": "What to read; list when left out."},
		"id":     text("one: the order's id.", 36),
		"state":  map[string]any{"type": "string", "enum": []string{purchases.StateDraft, purchases.StateOrdered, purchases.StateReceived, purchases.StateClosedShort, purchases.StateCancelled}, "description": "list: only orders in this state."},
		"vendor": text("list: only this vendor's orders (their id).", 36),
		"q":      text("list: a number like PO-0007, or words in the vendor's name or the note.", 100),
		"page":   map[string]any{"type": "integer", "minimum": 1, "description": "list: page number, from 1."},
		"size":   map[string]any{"type": "integer", "enum": []int{10, 20, 50, 100}, "description": "list: orders per page."},
		"po":     text("form: the draft's id, so its own sizes are offered too.", 36),
	}),
	Covers: []string{"GET /purchase-orders", "GET /purchase-orders/{id}", "GET /purchase-orders/running-low", "GET /purchase-orders/form"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		name := trimmed(args, "view")
		if name == "" {
			name = "list"
		}
		v, ok := poViews[name]
		if !ok {
			return nil, plainError("view is " + strings.Join(slices.Sorted(maps.Keys(poViews)), ", ") + ".")
		}
		q, err := viewQuery(args, name+" view", v.args)
		if err != nil {
			return nil, err
		}
		if name != "one" {
			return s.get(ctx, v.path, q)
		}
		id, err := idArg(args, "id", "purchase order")
		if err != nil {
			return nil, err
		}
		return s.get(ctx, v.path+id, nil)
	},
}

func readPO(ctx context.Context, s *Server, id string) (purchases.PO, error) {
	var p purchases.PO
	raw, err := s.get(ctx, "/purchase-orders/"+id, nil)
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(raw, &p)
}

// poForm is a new order's fields, or the saved draft with only the changes laid over it.
func poForm(ctx context.Context, s *Server, args map[string]any) (string, purchases.PO, purchases.Input, error) {
	var was purchases.PO
	fields, _ := args["fields"].(map[string]any)
	if len(fields) == 0 {
		return "", was, purchases.Input{}, plainError("Send fields: vendor_id, batch_id, expected_on, note and lines; for a change only what changes.")
	}
	if _, ok := fields["version"]; ok {
		return "", was, purchases.Input{}, plainError("version is set by this tool; leave it out of fields.")
	}
	merged := maps.Clone(fields)
	id := ""
	if argString(args, "id") != "" {
		var err error
		if id, err = idArg(args, "id", "purchase order"); err != nil {
			return "", was, purchases.Input{}, err
		}
		if was, err = readPO(ctx, s, id); err != nil {
			return "", was, purchases.Input{}, err
		}
		switch {
		case !was.CanManage:
			return "", was, purchases.Input{}, plainError("Only owners, admins and finance change purchase orders.")
		case was.State != purchases.StateDraft:
			return "", was, purchases.Input{}, plainError("This order was sent to the maker, so it no longer changes. Cancel it and make a new one.")
		}
		now := purchases.Input{VendorID: was.VendorID, BatchID: was.BatchID, ExpectedOn: was.ExpectedOn, Note: was.Note, Lines: []purchases.LineInput{}}
		for _, l := range was.Lines {
			price := int64(0)
			if l.PricePaise != nil {
				price = *l.PricePaise
			}
			now.Lines = append(now.Lines, purchases.LineInput{VariantID: l.VariantID, Quantity: l.Quantity, PricePaise: price})
		}
		if merged, err = asMap(now); err != nil {
			return "", was, purchases.Input{}, err
		}
		maps.Copy(merged, fields)
		if merged["version"], err = versionOf(args, was.Version, "get_purchase_orders one"); err != nil {
			return "", was, purchases.Input{}, err
		}
	}
	in, err := strictForm[purchases.Input](merged, "purchase order form")
	return id, was, in, err
}

var savePurchaseOrderCard = Card{
	Name: "save_purchase_order", Title: "Make or change a purchase order", Part: "Expenses", Kind: Confirm, Perm: auth.PermPurchasesManage,
	Does:    "Makes a draft purchase order to a maker, or changes a draft: the vendor, the batch it fills, the day it should be ready, a note and the sizes with pieces and price.",
	When:    "get_purchase_orders form gives the vendors, batches and sizes. A change: id, its version and only the fields that change (lines replace all the lines). A draft is sent with set_purchase_order_state order.",
	Returns: "the order as saved, with its number.",
	Rules:   "Prices are a piece before GST, in paise. Only a draft changes. An order filling a batch names only that product's sizes.",
	Next:    "Say the number and the total; ask whether to send it to the maker.",
	Screen:  "Purchase orders, New order, or open a draft and Edit.",
	Input: object([]string{"fields"}, map[string]any{
		"id":      text("A change: the draft's id.", 36),
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "A change: the version get_purchase_orders one gave."},
		"fields":  map[string]any{"type": "object", "description": "vendor_id, batch_id (or empty), expected_on (YYYY-MM-DD), note, lines (each {variant_id, quantity, price_paise})."},
	}),
	Covers: []string{"GET /purchase-orders/{id}", "POST /purchase-orders", "PUT /purchase-orders/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, was, in, err := poForm(ctx, s, args)
		if err != nil {
			return "", err
		}
		pieces, total := 0, int64(0)
		for _, l := range in.Lines {
			pieces += l.Quantity
			total += int64(l.Quantity) * l.PricePaise
		}
		what := strconv.Itoa(len(in.Lines)) + map[bool]string{true: " size, ", false: " sizes, "}[len(in.Lines) == 1] + strconv.Itoa(pieces) + " pieces, " + rupees(total) + " before GST"
		if in.ExpectedOn != "" {
			what += ", ready by " + dayWords(in.ExpectedOn)
		}
		if id == "" {
			return "Make a draft purchase order: " + what + ". Nothing goes to the maker until it is ordered.", nil
		}
		return "Change the draft " + was.Number + " to " + was.VendorName + ": " + what + ".", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, _, in, err := poForm(ctx, s, args)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return s.call(ctx, http.MethodPost, "/purchase-orders", nil, in)
		}
		return s.call(ctx, http.MethodPut, "/purchase-orders/"+id, nil, in)
	},
}

var poActions = map[string]string{"order": "order", "cancel": "cancel", "close_short": "close-short"}

// poToMove reads the order set_purchase_order_state would move and says what happens.
func poToMove(ctx context.Context, s *Server, args map[string]any) (string, string, error) {
	action := trimmed(args, "action")
	route, ok := poActions[action]
	if !ok {
		return "", "", plainError("action is order, cancel or close_short.")
	}
	id, err := idArg(args, "id", "purchase order")
	if err != nil {
		return "", "", err
	}
	p, err := readPO(ctx, s, id)
	if err != nil {
		return "", "", err
	}
	if !p.CanManage {
		return "", "", plainError("Only owners, admins and finance order, cancel or close purchase orders.")
	}
	if _, err := versionOf(args, p.Version, "get_purchase_orders one"); err != nil {
		return "", "", err
	}
	reason := trimmed(args, "reason")
	what := p.Number + " to " + p.VendorName
	switch action {
	case "order":
		switch {
		case p.State != purchases.StateDraft:
			return "", "", plainError("This purchase order was already sent to the maker.")
		case p.ExpectedOn == "":
			return "", "", plainError("Give the day the maker said it will be ready first: save_purchase_order with expected_on.")
		case !p.VendorActive:
			return "", "", plainError(p.VendorName + " is switched off on Vendors. Switch it on with save_vendor, or choose another vendor.")
		case len(p.Lines) == 0:
			return "", "", plainError("Add at least one size first.")
		}
		words := "Send " + what + " to the maker: " + strconv.Itoa(p.Pieces) + " pieces, ready by " + dayWords(p.ExpectedOn) + ". Its sizes are fixed from then on."
		if p.BIS != nil && p.BIS.State != "valid" && p.BIS.State != "ending" && args["bis_ok"] != true {
			words += " The maker has no BIS licence in force today, so footwear on it is refused unless the person says to order anyway (bis_ok true)."
		}
		return "/purchase-orders/" + id + "/" + route, words, nil
	case "cancel":
		switch {
		case p.State != purchases.StateDraft && p.State != purchases.StateOrdered:
			return "", "", plainError("This purchase order has already ended.")
		case p.Received > 0:
			return "", "", plainError("Some pieces came in already, so close it short instead.")
		case reason == "":
			return "", "", plainError("Send reason: why the order is cancelled.")
		}
		return "/purchase-orders/" + id + "/" + route, "Cancel " + what + " (" + reason + "). It stays in the history.", nil
	}
	switch {
	case p.State != purchases.StateOrdered:
		return "", "", plainError("Only an ordered purchase order is closed short.")
	case p.BatchID != "":
		return "", "", plainError("This order fills a batch: it ends with the batch's Arrived, or call the batch off on Batches.")
	case reason == "":
		return "", "", plainError("Send reason: why the rest will not come.")
	}
	return "/purchase-orders/" + id + "/" + route, "Close " + what + " short with " + strconv.Itoa(p.Received) + " of " + strconv.Itoa(p.Pieces) + " pieces in (" + reason + "). The rest is no longer expected.", nil
}

var setPurchaseOrderStateCard = Card{
	Name: "set_purchase_order_state", Title: "Order, cancel or close a purchase order", Part: "Expenses", Kind: Confirm, Perm: auth.PermPurchasesManage,
	Does:    "Sends a draft purchase order to the maker, cancels one, or closes one short when the rest will not come.",
	When:    "get_purchase_orders one gives the id, version and state. Ordering needs the day it should be ready. An order with pieces in is closed short, not cancelled.",
	Returns: "the order as it now stands.",
	Rules:   "Cancelling and closing short need a reason. Footwear from a maker with no BIS licence in force needs bis_ok true, only after the person said to order anyway.",
	Next:    "Say the order's state now.",
	Screen:  "Purchase orders, open the order, Order, Cancel or Close short.",
	Input: object([]string{"id", "version", "action"}, map[string]any{
		"id":      text("The order's id.", 36),
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "The version get_purchase_orders one gave."},
		"action":  map[string]any{"type": "string", "enum": slices.Sorted(maps.Keys(poActions)), "description": "What to do."},
		"reason":  text("cancel and close_short: why.", 300),
		"bis_ok":  map[string]any{"type": "boolean", "description": "order: true only when the person said to order footwear from a maker with no BIS licence in force."},
	}),
	Covers: []string{"GET /purchase-orders/{id}", "POST /purchase-orders/{id}/order", "POST /purchase-orders/{id}/cancel", "POST /purchase-orders/{id}/close-short"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, words, err := poToMove(ctx, s, args)
		return words, err
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		path, _, err := poToMove(ctx, s, args)
		if err != nil {
			return nil, err
		}
		v, _ := intArg(args, "version")
		return s.call(ctx, http.MethodPost, path, nil, map[string]any{"version": v, "reason": trimmed(args, "reason"), "bis_ok": args["bis_ok"] == true})
	},
}

// receiveLines reads receive_purchase_order's counts against the order: each size once, on the order, and more than
// is left only when the person said so.
func receiveLines(ctx context.Context, s *Server, args map[string]any) (string, purchases.PO, []purchases.ReceiveLine, error) {
	var p purchases.PO
	id, err := idArg(args, "id", "purchase order")
	if err != nil {
		return "", p, nil, err
	}
	raw, _ := args["lines"].([]any)
	if len(raw) == 0 {
		return "", p, nil, plainError("Send lines: each size that came in, {variant_id, quantity}.")
	}
	if p, err = readPO(ctx, s, id); err != nil {
		return "", p, nil, err
	}
	switch {
	case !p.CanReceive:
		return "", p, nil, plainError("Only owners, admins and operations bring pieces into stock.")
	case p.BatchID != "":
		return "", p, nil, plainError("This order fills a batch, so its pieces come in with the batch's batch_arrived.")
	case p.State != purchases.StateOrdered:
		return "", p, nil, plainError("Only an ordered purchase order takes pieces in.")
	}
	lines := make([]purchases.ReceiveLine, 0, len(raw))
	seen := map[string]bool{}
	for _, r := range raw {
		m, _ := r.(map[string]any)
		vid := strings.ToLower(argString(m, "variant_id"))
		n, ok := intArg(m, "quantity")
		i := slices.IndexFunc(p.Lines, func(l purchases.Line) bool { return l.VariantID == vid })
		switch {
		case i < 0 || seen[vid]:
			return "", p, nil, plainError("Each size once, and only sizes on the order; get_purchase_orders one lists them.")
		case !ok || n < 1:
			return "", p, nil, plainError("quantity is the pieces that came in, 1 or more.")
		case n > p.Lines[i].Quantity-p.Lines[i].Received && args["over"] != true:
			return "", p, nil, plainError("Only " + strconv.Itoa(max(p.Lines[i].Quantity-p.Lines[i].Received, 0)) + " more of " + p.Lines[i].ProductName + " " + p.Lines[i].Size + " were ordered. Check the count; send over true only if the person says to take them in anyway.")
		}
		seen[vid] = true
		lines = append(lines, purchases.ReceiveLine{VariantID: vid, Quantity: n})
	}
	return id, p, lines, nil
}

var receivePurchaseOrderCard = Card{
	Name: "receive_purchase_order", Title: "Bring a purchase order's pieces into stock", Part: "Expenses", Kind: Confirm, Perm: auth.PermPurchasesView,
	Does:    "Brings pieces that came from a maker into stock against an ordered purchase order, part or all; once every piece is in, the order is received.",
	When:    "After counting what came. get_purchase_orders one lists the sizes with what was ordered and what is in. A batch's order comes in with batch_arrived instead.",
	Returns: "the order as it now stands.",
	Rules:   "Owners, admins and operations bring pieces in. More than was ordered needs over true, only after the person said to take them in anyway.",
	Next:    "Say what is in stock now and what is still to come.",
	Screen:  "Purchase orders, open the order, Receive.",
	Input: object([]string{"id", "lines"}, map[string]any{
		"id": text("The order's id.", 36),
		"lines": map[string]any{"type": "array", "minItems": 1, "maxItems": 200, "description": "Each size that came in.", "items": object([]string{"variant_id", "quantity"}, map[string]any{
			"variant_id": text("The size's id from the order's lines.", 36),
			"quantity":   map[string]any{"type": "integer", "minimum": 1, "description": "Pieces that came in."},
		})},
		"over": map[string]any{"type": "boolean", "description": "true only when the person said to take in more than was ordered."},
	}),
	Covers: []string{"GET /purchase-orders/{id}", "POST /purchase-orders/{id}/receive"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, p, lines, err := receiveLines(ctx, s, args)
		if err != nil {
			return "", err
		}
		parts := make([]string, 0, len(lines))
		for _, l := range lines {
			i := slices.IndexFunc(p.Lines, func(x purchases.Line) bool { return x.VariantID == l.VariantID })
			parts = append(parts, strconv.Itoa(l.Quantity)+" of "+p.Lines[i].ProductName+" "+strings.TrimSpace(p.Lines[i].Size+" "+p.Lines[i].Colour))
		}
		return "Bring into stock on " + p.Number + " from " + p.VendorName + ": " + strings.Join(parts, ", ") + ". Shoppers can buy them at once.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, _, lines, err := receiveLines(ctx, s, args)
		if err != nil {
			return nil, err
		}
		// shortcut: a fresh key per confirmed run, as each confirm_key runs once; a lost answer is checked by reading the order again.
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
		h := hex.EncodeToString(b)
		key := h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
		return s.call(ctx, http.MethodPost, "/purchase-orders/"+id+"/receive", nil, purchases.ReceiveInput{Key: key, Lines: lines, Over: args["over"] == true})
	},
}
