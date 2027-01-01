package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// Stock and barcodes (Phase 18, F3). Changing a barcode once it is set is the screens' fresh code step, so the tool
// is an Approval: the person approves it on the NORAVÉ page with their code.

// barcodeReasons are the Barcodes page's own words for each reason.
var barcodeReasons = map[string]string{"moved_to_gs1": "Moved to GS1", "printed_wrong": "Label printed wrong", "supplier": "Supplier code", "other": "Other"}

var changeBarcodeCard = Card{
	Name: "change_barcode", Title: "Change a barcode", Part: "Stock", Kind: Approval, Perm: auth.PermBarcodesReplace,
	Does:    "Changes or retires the barcode of one size once it is set: a new code, NORAVÉ's own code, or none.",
	When:    "variant_id is the size's id (get_product sizes). last4 is the last four digits of the code it has now, so the right size changes. Send code for a new code, inhouse true for NORAVÉ's own, or retire true for none.",
	Returns: "the size's barcode as it now stands.",
	Rules:   "Printed labels with the old code stop matching; say so, so new ones are printed.",
	Next:    "Give the person the page to open; once they approved it there, call again with confirm_key.",
	Screen:  "Barcodes, find the size, Change barcode.",
	Input: object([]string{"variant_id", "reason", "last4"}, map[string]any{
		"variant_id": text("The size's id.", 36),
		"reason":     map[string]any{"type": "string", "enum": []string{"moved_to_gs1", "printed_wrong", "supplier", "other"}, "description": "Why it changes."},
		"note":       text("A short note for the history.", 200),
		"last4":      map[string]any{"type": "string", "pattern": "^[0-9]{4}$", "description": "The last four digits of the code the size has now."},
		"code":       text("The new code, for example a GS1 code of 13 digits.", 40),
		"inhouse":    map[string]any{"type": "boolean", "description": "true gives NORAVÉ's own code instead."},
		"retire":     map[string]any{"type": "boolean", "description": "true takes the code away and leaves none."},
	}),
	Covers: []string{"GET /variants/{id}/barcodes", "GET /barcodes", "POST /variants/{id}/barcode/change"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, err := idArg(args, "variant_id", "size")
		if err != nil {
			return "", err
		}
		if args["retire"] != true && args["inhouse"] != true && argString(args, "code") == "" {
			return "", plainError("Say what the size gets instead: code for a new code, inhouse true for NORAVÉ's own, or retire true for none.")
		}
		name, err := barcodeSize(ctx, s, id)
		if err != nil {
			return "", err
		}
		to := "the code " + argString(args, "code")
		switch {
		case args["retire"] == true:
			to = "no barcode"
		case args["inhouse"] == true:
			to = "NORAVÉ's own code"
		}
		why := barcodeReasons[argString(args, "reason")]
		if why == "" {
			return "", plainError("reason must be one this tool lists.")
		}
		return "Change the barcode of " + name + ", the one ending " + argString(args, "last4") + ", to " + to + ". Reason: " + why + ". Labels printed with the old code stop matching.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "variant_id", "size")
		if err != nil {
			return nil, err
		}
		retire, _ := args["retire"].(bool)
		inhouse, _ := args["inhouse"].(bool)
		return s.call(ctx, http.MethodPost, "/variants/"+id+"/barcode/change", nil, map[string]any{
			"reason": argString(args, "reason"), "note": argString(args, "note"), "last4": argString(args, "last4"),
			"code": argString(args, "code"), "inhouse": inhouse, "retire": retire,
		})
	},
}

// barcodeSize names a size by its product, size and current code, from the Barcodes page's own list.
func barcodeSize(ctx context.Context, s *Server, variantID string) (string, error) {
	raw, err := s.get(ctx, "/variants/"+variantID+"/barcodes", nil)
	if err != nil {
		return "", err
	}
	var h struct {
		Items []struct {
			Code   string `json:"code"`
			Kind   string `json:"kind"`
			Status string `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return "", err
	}
	for _, it := range h.Items {
		if it.Status != "active" {
			continue
		}
		raw, err := s.get(ctx, "/barcodes", url.Values{"tab": {it.Kind}, "q": {it.Code}})
		if err != nil {
			return "", err
		}
		var page struct {
			Items []struct {
				VariantID   string `json:"variant_id"`
				ProductName string `json:"product_name"`
				Size        string `json:"size"`
			} `json:"items"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return "", err
		}
		for _, r := range page.Items {
			if r.VariantID == variantID {
				return r.ProductName + ", " + r.Size, nil
			}
		}
	}
	return "", plainError("This size has no barcode yet, so there is nothing to change; a size with none is given one on the Barcodes page.")
}

var findBarcodeCard = Card{
	Name: "find_barcode", Title: "Find a barcode", Part: "Stock", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Finds the size a barcode belongs to, as the scanner does: the product, size, SKU and whether the code is still in use.",
	When:    "Use it when the person reads out or scans a code.",
	Returns: "the code, its kind (NORAVÉ's own or GS1), whether it is active or retired, and its size and product.",
	Screen:  "Barcodes, search the code.",
	Input:   object([]string{"code"}, map[string]any{"code": text("The barcode, digits only.", 40)}),
	Covers:  []string{"GET /barcodes/{code}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		code := strings.TrimSpace(argString(args, "code"))
		if code == "" {
			return nil, plainError("code is the barcode to look up.")
		}
		return s.get(ctx, "/barcodes/"+url.PathEscape(code), nil)
	},
}

var getBarcodesCard = Card{
	Name: "get_barcodes", Title: "Read barcodes", Part: "Stock", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Reads the Barcodes page: every size with its code, by tab, or one size's barcode history.",
	When:    "tab none lists the sizes still without a code, for assign_barcode. variant_id gives one size's history instead.",
	Returns: "a page of sizes with their codes and the counts per tab, or one size's codes old and new.",
	Screen:  "Barcodes.",
	Input: object(nil, map[string]any{
		"tab":        map[string]any{"type": "string", "enum": []string{"all", "none", "inhouse", "gs1", "replaced"}, "description": "Which sizes: all, none (no code yet), inhouse, gs1 or replaced."},
		"q":          text("A product name, SKU or code to search for.", 100),
		"page":       map[string]any{"type": "integer", "minimum": 1, "description": "Which page, from 1."},
		"size":       map[string]any{"type": "integer", "enum": []int{10, 20, 50, 100}, "description": "Sizes per page."},
		"variant_id": text("One size's id, for its barcode history.", 36),
	}),
	Covers: []string{"GET /barcodes", "GET /variants/{id}/barcodes"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if argString(args, "variant_id") != "" {
			id, err := idArg(args, "variant_id", "size")
			if err != nil {
				return nil, err
			}
			return s.get(ctx, "/variants/"+id+"/barcodes", nil)
		}
		q := url.Values{}
		if t := argString(args, "tab"); t != "" && t != "all" {
			q.Set("tab", t)
		}
		if v := argString(args, "q"); v != "" {
			q.Set("q", v)
		}
		for _, k := range []string{"page", "size"} {
			if n, ok := intArg(args, k); ok {
				q.Set(k, strconv.Itoa(n))
			}
		}
		return s.get(ctx, "/barcodes", q)
	},
}

var assignBarcodeCard = Card{
	Name: "assign_barcode", Title: "Give barcodes", Part: "Stock", Kind: Confirm, Perm: auth.PermBarcodesAssign,
	Does:    "Gives barcodes to sizes of one product that have none: the codes given, or NORAVÉ's own codes for one size or every size still without one.",
	When:    "Send codes for codes printed on the pieces (each size with its code), or inhouse true for NORAVÉ's own; variant_id with inhouse gives just that size one. A size that already has a code is never changed here; that is change_barcode.",
	Returns: "the codes given.",
	Rules:   "Labels are printed from Mission Control once the sizes have codes.",
	Screen:  "Products, open the product, Sizes, Barcode; or Barcodes, No barcode tab.",
	Input: object([]string{"product_id"}, map[string]any{
		"product_id": productIDInput,
		"inhouse":    map[string]any{"type": "boolean", "description": "true gives NORAVÉ's own codes."},
		"variant_id": text("With inhouse: just this size.", 36),
		"codes": map[string]any{"type": "array", "minItems": 1, "maxItems": 100, "items": object([]string{"variant_id", "code"}, map[string]any{
			"variant_id": text("The size's id from get_product.", 36),
			"code":       text("The code printed for it, for example a GS1 code of 13 digits.", 40),
		}), "description": "Each size with the code it gets."},
	}),
	Covers: []string{"GET /products/{id}", "POST /products/{id}/barcodes", "POST /products/{id}/barcodes/inhouse", "POST /variants/{id}/barcode"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		return words(assignStep(ctx, s, args, false))
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		return assignStep(ctx, s, args, true)
	},
}

// assignStep words a barcode assignment for the preview, or makes it.
func assignStep(ctx context.Context, s *Server, args map[string]any, do bool) (any, error) {
	id, err := idArg(args, "product_id", "product")
	if err != nil {
		return nil, err
	}
	p, _, err := readProduct(ctx, s, id)
	if err != nil {
		return nil, err
	}
	codes, _ := args["codes"].([]any)
	inhouse, _ := args["inhouse"].(bool)
	switch {
	case inhouse && len(codes) > 0:
		return nil, plainError("Send codes or inhouse true, not both.")
	case inhouse && argString(args, "variant_id") != "":
		size, err := idArg(args, "variant_id", "size")
		if err != nil {
			return nil, err
		}
		name, err := sizeOf(p, size)
		if err != nil {
			return nil, err
		}
		if do {
			return done(s.call(ctx, http.MethodPost, "/variants/"+size+"/barcode", nil, map[string]any{"inhouse": true}))
		}
		return "Give " + p.Name + ", " + name + " NORAVÉ's own barcode.", nil
	case inhouse:
		var none []string
		for _, v := range p.Variants {
			if v.Barcode == nil {
				none = append(none, v.ID)
			}
		}
		if len(none) == 0 {
			return nil, plainError("Every size of " + p.Name + " has a barcode already; change_barcode changes one.")
		}
		if do {
			return done(s.call(ctx, http.MethodPost, "/products/"+id+"/barcodes/inhouse", nil, map[string]any{}))
		}
		return "Give " + p.Name + ", " + p.sizeWords(none) + " NORAVÉ's own code. Sizes with a code keep it.", nil
	case len(codes) == 0:
		return nil, plainError("Send codes (each size with its code) or inhouse true for NORAVÉ's own.")
	}
	sizes := make([]map[string]any, 0, len(codes))
	lines := make([]string, 0, len(codes))
	for _, c := range codes {
		m, _ := c.(map[string]any)
		size, err := idArg(m, "variant_id", "size")
		if err != nil {
			return nil, err
		}
		name, err := sizeOf(p, size)
		if err != nil {
			return nil, err
		}
		code := strings.TrimSpace(argString(m, "code"))
		sizes = append(sizes, map[string]any{"variant_id": size, "code": code})
		lines = append(lines, name+" gets "+code)
	}
	if do {
		return done(s.call(ctx, http.MethodPost, "/products/"+id+"/barcodes", nil, map[string]any{"sizes": sizes}))
	}
	return "Give " + p.Name + " these barcodes: " + andList(lines) + ". A size that already has one stops the whole save.", nil
}

// sizeOf names a size of the product, refusing one that is not its own so a preview never names the wrong piece.
func sizeOf(p productHead, size string) (string, error) {
	if name := p.sizeWords([]string{size}); name != "no size of it" {
		return name, nil
	}
	return "", plainError("A variant_id is not a size of this product; read get_product for its sizes.")
}

// stockReasons are the stock dialog's own words for each reason.
var stockReasons = map[string]string{catalog.ReasonRestock: "Restock", catalog.ReasonAdjustment: "Adjustment"}

var adjustStockCard = Card{
	Name: "adjust_stock", Title: "Adjust stock", Part: "Stock", Kind: Confirm, Everyday: true, Adds: true, Perm: auth.PermStockAdjust,
	Does:    "Adds, removes or sets the stock of one size, with a reason kept in its stock history.",
	When:    "mode add with reason restock for new pieces; adjustment for anything else (damaged, lost, found, a correction), with a note saying why. Removing never goes below zero or below what carts hold.",
	Returns: "the size's stock after the change.",
	Rules:   "Shoppers see the new stock at once: a size at zero shows as sold out.",
	Screen:  "Products, open the product, Sizes, Stock.",
	Input: object([]string{"product_id", "variant_id", "mode", "quantity", "reason"}, map[string]any{
		"product_id": productIDInput,
		"variant_id": text("The size's id from get_product.", 36),
		"mode":       map[string]any{"type": "string", "enum": []string{catalog.ModeAdd, catalog.ModeRemove, catalog.ModeSet}, "description": "add pieces, remove pieces, or set the stock to quantity."},
		"quantity":   map[string]any{"type": "integer", "minimum": 0, "maximum": 100000, "description": "How many pieces."},
		"reason":     map[string]any{"type": "string", "enum": []string{catalog.ReasonRestock, catalog.ReasonAdjustment}, "description": "restock (add only) or adjustment."},
		"note":       text("Why the stock changes; needed for an adjustment or a remove or set.", 200),
	}),
	Covers: []string{"GET /products/{id}", "GET /variants/{id}/stock-movements", "POST /variants/{id}/stock/adjust"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, err := idArg(args, "product_id", "product")
		if err != nil {
			return "", err
		}
		size, err := idArg(args, "variant_id", "size")
		if err != nil {
			return "", err
		}
		p, _, err := readProduct(ctx, s, id)
		if err != nil {
			return "", err
		}
		// The route's own rules, checked before the person is asked, so a confirmed change is never refused after.
		qty, hasQty := intArg(args, "quantity")
		mode, reason, note := argString(args, "mode"), argString(args, "reason"), strings.TrimSpace(argString(args, "note"))
		why := stockReasons[reason]
		switch {
		case !hasQty || qty < 0:
			return "", plainError("quantity is a whole number of pieces, 0 or more.")
		case mode != catalog.ModeAdd && mode != catalog.ModeRemove && mode != catalog.ModeSet:
			return "", plainError("mode must be add, remove or set.")
		case why == "":
			return "", plainError("reason must be restock or adjustment.")
		case reason == catalog.ReasonRestock && mode != catalog.ModeAdd:
			return "", plainError("Restock can only add stock; use adjustment with a note.")
		case (mode != catalog.ModeAdd || reason == catalog.ReasonAdjustment) && len([]rune(note)) < 3:
			return "", plainError("Send a note saying why the stock changes, in a few words.")
		}
		for _, v := range p.Variants {
			if v.ID != size {
				continue
			}
			res, err := catalog.AdjustStockBy(mode, v.StockOnHand, v.Reserved, qty)
			if err != nil {
				return "", plainError("This change cannot be made: " + err.Error() + ". Stock now is " + strconv.Itoa(v.StockOnHand) + ".")
			}
			name := strings.TrimSpace(p.Name + ", " + strings.TrimSpace(v.Size+" "+v.Colour))
			if note != "" {
				note = " Note: " + note + "."
			}
			return fmt.Sprintf("Change the stock of %s from %d to %d. Reason: %s.%s Shoppers see it at once.", name, v.StockOnHand, res.After, why, note), nil
		}
		return "", plainError("variant_id is not a size of this product; read get_product for its sizes.")
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		size, err := idArg(args, "variant_id", "size")
		if err != nil {
			return nil, err
		}
		qty, ok := intArg(args, "quantity")
		if !ok || qty < 0 {
			return nil, plainError("quantity is a whole number of pieces, 0 or more.")
		}
		return s.call(ctx, http.MethodPost, "/variants/"+size+"/stock/adjust", nil, map[string]any{
			"mode": argString(args, "mode"), "quantity": qty, "reason": argString(args, "reason"), "note": argString(args, "note"),
		})
	},
}

var receiveStockCard = Card{
	Name: "receive_stock", Title: "Receive pieces", Part: "Stock", Kind: Confirm, Everyday: true, Adds: true, Perm: auth.PermStockAdjust,
	Does:    "Adds pieces that arrived to the stock of sizes of one product, in one go, as Stock in does after scanning.",
	When:    "Send each size with how many pieces came. For pieces that make up a batch, the batch's own arrival step is used instead (F3c).",
	Returns: "each size's stock after it and how many pieces were added in all.",
	Rules:   "Shoppers see the new stock at once.",
	Screen:  "Stock in.",
	Input: object([]string{"product_id", "items"}, map[string]any{
		"product_id": productIDInput,
		"items": map[string]any{"type": "array", "minItems": 1, "maxItems": 100, "items": object([]string{"variant_id", "quantity"}, map[string]any{
			"variant_id": text("The size's id from get_product.", 36),
			"quantity":   map[string]any{"type": "integer", "minimum": 1, "maximum": 1000, "description": "Pieces that came."},
		}), "description": "Each size with its pieces."},
	}),
	Covers: []string{"GET /products/{id}", "POST /stock/receive"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		return words(receiveStep(ctx, s, args, false))
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		return receiveStep(ctx, s, args, true)
	},
}

// receiveStep words pieces that arrived for the preview, or adds them.
func receiveStep(ctx context.Context, s *Server, args map[string]any, do bool) (any, error) {
	id, err := idArg(args, "product_id", "product")
	if err != nil {
		return nil, err
	}
	p, _, err := readProduct(ctx, s, id)
	if err != nil {
		return nil, err
	}
	raw, _ := args["items"].([]any)
	if len(raw) == 0 {
		return nil, plainError("Send items, each size with how many pieces came.")
	}
	items := make([]map[string]any, 0, len(raw))
	lines := make([]string, 0, len(raw))
	total := 0
	for _, it := range raw {
		m, _ := it.(map[string]any)
		size, err := idArg(m, "variant_id", "size")
		if err != nil {
			return nil, err
		}
		name, err := sizeOf(p, size)
		if err != nil {
			return nil, err
		}
		qty, ok := intArg(m, "quantity")
		if !ok || qty < 1 {
			return nil, plainError("Each size needs quantity, the pieces that came, 1 or more.")
		}
		items = append(items, map[string]any{"variant_id": size, "quantity": qty})
		lines = append(lines, fmt.Sprintf("%d of %s", qty, name))
		total += qty
	}
	if do {
		return done(s.callOnce(ctx, http.MethodPost, "/stock/receive", map[string]any{"items": items}))
	}
	return fmt.Sprintf("Add %d pieces of %s to stock: %s. Shoppers see it at once.", total, p.Name, andList(lines)), nil
}

var countStockCard = Card{
	Name: "count_stock", Title: "Count stock", Part: "Stock", Kind: Confirm, Everyday: true, Perm: auth.PermStockAdjust,
	Does:    "Sets sizes to the pieces counted in a stock take. The preview shows what Mission Control has beside each count.",
	When:    "Send each counted size with its count. on_hand is the stock read before counting (get_product); when it is sent and a sale moved the stock meanwhile, the count is refused, so count again.",
	Returns: "each size beside its count, and how many sizes changed.",
	Rules:   "Only the sizes sent change. A count below what orders hold is refused for that size.",
	Screen:  "Stock count.",
	Input: object([]string{"items"}, map[string]any{
		"items": map[string]any{"type": "array", "minItems": 1, "maxItems": 300, "items": object([]string{"variant_id", "counted"}, map[string]any{
			"variant_id": text("The size's id from get_product.", 36),
			"counted":    map[string]any{"type": "integer", "minimum": 0, "maximum": 100000, "description": "Pieces counted."},
			"on_hand":    map[string]any{"type": "integer", "minimum": 0, "description": "The stock read before counting."},
		}), "description": "Each counted size."},
	}),
	Covers: []string{"POST /stock/count"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		items, err := countItems(args)
		if err != nil {
			return "", err
		}
		raw, err := s.call(ctx, http.MethodPost, "/stock/count", nil, map[string]any{"items": items, "apply": false})
		if err != nil {
			return "", err
		}
		var c catalog.StockCount
		if err := json.Unmarshal(raw, &c); err != nil {
			return "", err
		}
		var lines, problems []string
		for _, r := range c.Rows {
			name := strings.TrimSpace(r.ProductName + ", " + r.Size)
			switch {
			case r.Problem != "":
				problems = append(problems, name+": "+r.Problem)
			case r.Change != 0:
				lines = append(lines, fmt.Sprintf("%s from %d to %d", name, r.OnHand, r.Counted))
			}
		}
		if len(problems) > 0 {
			return "", plainError("This count cannot be saved: " + strings.Join(problems, "; ") + ".")
		}
		if len(lines) == 0 {
			return "", plainError("Every count matches Mission Control's stock, so there is nothing to change.")
		}
		return "Set the stock of " + andList(lines) + ". Sizes that match stay as they are. Shoppers see it at once.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		items, err := countItems(args)
		if err != nil {
			return nil, err
		}
		return s.callOnce(ctx, http.MethodPost, "/stock/count", map[string]any{"items": items, "apply": true})
	},
}

// countItems reads a stock take's sizes in the route's own shape.
func countItems(args map[string]any) ([]map[string]any, error) {
	raw, _ := args["items"].([]any)
	if len(raw) == 0 {
		return nil, plainError("Send items, each counted size with its count.")
	}
	out := make([]map[string]any, 0, len(raw))
	for _, it := range raw {
		m, _ := it.(map[string]any)
		size, err := idArg(m, "variant_id", "size")
		if err != nil {
			return nil, err
		}
		n, ok := intArg(m, "counted")
		if !ok {
			return nil, plainError("Each size needs counted, the pieces counted.")
		}
		item := map[string]any{"variant_id": size, "counted": n}
		if h, ok := intArg(m, "on_hand"); ok {
			item["on_hand"] = h
		}
		out = append(out, item)
	}
	return out, nil
}
