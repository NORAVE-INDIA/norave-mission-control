package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// Prices, discount codes, size charts, sub-brands and the Amazon check (Phase 18, F2a). Prices and codes are seen by
// shoppers the moment they start, so every change asks the person first; only owners and admins have price.change.

// timeArg reads an optional time: 2027-01-12T10:00:00+05:30, or a date 2027-01-12 meaning its start in IST, or its
// end (11:59 PM) for an end date, as a person means "the sale ends on the 12th".
func timeArg(args map[string]any, key string, endOfDay bool) (*time.Time, error) {
	v := argString(args, key)
	if v == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return &t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", v, ist); err == nil {
		if endOfDay {
			t = t.Add(24*time.Hour - time.Minute)
		}
		return &t, nil
	}
	return nil, plainError(key + " must be a date like 2027-01-12 or a time like 2027-01-12T10:00:00+05:30.")
}

func whenWords(t *time.Time, none string) string {
	if t == nil {
		return none
	}
	return t.In(ist).Format("2 Jan 2006, 3:04 PM") + " IST"
}

func stringList(v any) []string {
	raw, _ := v.([]any)
	out := make([]string, 0, len(raw))
	for _, x := range raw {
		if s, ok := x.(string); ok {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// priceBody turns schedule_price's inputs into the route's body, checking what plain words can catch first.
func priceBody(args map[string]any) (string, map[string]any, error) {
	id, err := idArg(args, "product_id", "product")
	if err != nil {
		return "", nil, err
	}
	price, ok := paiseArg(args, "price_rupees")
	if !ok || price < 100 {
		return "", nil, plainError("price_rupees must be the price in rupees, for example 1499.")
	}
	starts, err := timeArg(args, "starts_at", false)
	if err != nil {
		return "", nil, err
	}
	ends, err := timeArg(args, "ends_at", true)
	if err != nil {
		return "", nil, err
	}
	body := map[string]any{"variant_ids": stringList(args["size_ids"]), "kind": argString(args, "kind"), "price_paise": price, "starts_at": starts, "ends_at": ends, "note": argString(args, "note")}
	if mrp, ok := paiseArg(args, "mrp_rupees"); ok {
		body["mrp_paise"] = mrp
	}
	return id, body, nil
}

var schedulePriceCard = Card{
	Name: "schedule_price", Title: "Set or schedule a price", Part: "Catalog", Kind: Confirm, Everyday: true, Perm: auth.PermPriceChange,
	Does:    "Sets a product's regular price or a sale price for some or all of its sizes, now or from a date, with an end date for a sale.",
	When:    "Read the product with get_product include prices first for the size ids and current prices. end_price ends a running sale or removes a price not started yet.",
	Returns: "the prices as saved, and when shoppers see them.",
	Rules:   "Money is in rupees here, for example 1499. A regular price takes its MRP; a sale keeps the regular price's MRP.",
	Next:    "Say the new price and from when shoppers see it.",
	Screen:  "Products, open the product, Prices, Schedule a price.",
	Input: object([]string{"product_id", "size_ids", "kind", "price_rupees"}, map[string]any{
		"product_id":   productIDInput,
		"size_ids":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": 100, "description": "The sizes the price is for, by id from get_product."},
		"kind":         map[string]any{"type": "string", "enum": []string{"regular", "sale"}, "description": "regular or sale."},
		"price_rupees": map[string]any{"type": "number", "minimum": 1, "description": "The price in rupees, for example 1499."},
		"mrp_rupees":   map[string]any{"type": "number", "minimum": 1, "description": "regular only: the MRP in rupees."},
		"starts_at":    text("When it starts: a date like 2027-01-12 (its start in IST) or a time with its zone; left out means now.", 40),
		"ends_at":      text("sale only: when the sale ends: a date like 2027-01-12 means the end of that day in IST, or a time with its zone.", 40),
		"note":         text("A short note for the price history.", 200),
	}),
	Covers: []string{"GET /products/{id}", "POST /products/{id}/prices"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, body, err := priceBody(args)
		if err != nil {
			return "", err
		}
		head, _, err := readProduct(ctx, s, id)
		if err != nil {
			return "", err
		}
		words := fmt.Sprintf("Set the %s price of %s (%s) to %s", argString(args, "kind"), head.Name, head.sizeWords(stringList(args["size_ids"])), rupees(body["price_paise"].(int64)))
		if mrp, ok := body["mrp_paise"].(int64); ok {
			words += ", MRP " + rupees(mrp)
		}
		words += ", from " + whenWords(body["starts_at"].(*time.Time), "now")
		if ends := body["ends_at"].(*time.Time); ends != nil {
			words += " until " + whenWords(ends, "")
		}
		return words + ". Shoppers see it from then.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, body, err := priceBody(args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/products/"+id+"/prices", nil, body)
	},
}

var endPriceCard = Card{
	Name: "end_price", Title: "End a sale or remove a price", Part: "Catalog", Kind: Confirm, Everyday: true, Perm: auth.PermPriceChange,
	StillAsks: func(args map[string]any) bool {
		return argString(args, "how") == "remove_not_started"
	},
	Does:    "Ends a sale that is running now, or removes a price that has not started yet.",
	When:    "Find the price's id with get_product include prices. A price that already started stays in the history; set a new one with schedule_price.",
	Returns: "the price as it now stands.",
	Next:    "Say which price shoppers see now.",
	Screen:  "Products, open the product, Prices, End sale or Remove.",
	Input: object([]string{"product_id", "size_id", "price_id", "how"}, map[string]any{
		"product_id": productIDInput,
		"size_id":    text("The size the price is for, as get_product include prices keys it.", 36),
		"price_id":   text("The price's id from get_product include prices.", 36),
		"how":        map[string]any{"type": "string", "enum": []string{"end_sale_now", "remove_not_started"}, "description": "end_sale_now for a running sale, remove_not_started for a price that has not started."},
	}),
	Covers: []string{"GET /products/{id}", "GET /variants/{id}/prices", "POST /prices/{id}/end", "DELETE /prices/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		return priceToEnd(ctx, s, args)
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if _, err := priceToEnd(ctx, s, args); err != nil {
			return nil, err
		}
		id := argString(args, "price_id")
		switch argString(args, "how") {
		case "end_sale_now":
			return s.call(ctx, http.MethodPost, "/prices/"+id+"/end", nil, nil)
		case "remove_not_started":
			if _, err := s.call(ctx, http.MethodDelete, "/prices/"+id, nil, nil); err != nil {
				return nil, err
			}
			return "The price is removed.", nil
		}
		return nil, plainError("how must be end_sale_now or remove_not_started.")
	},
}

// priceToEnd reads the price end_price would end or remove, checks it is one that can be, and says what happens.
func priceToEnd(ctx context.Context, s *Server, args map[string]any) (string, error) {
	pid, err := idArg(args, "product_id", "product")
	if err != nil {
		return "", err
	}
	sid, err := idArg(args, "size_id", "size")
	if err != nil {
		return "", err
	}
	id, err := idArg(args, "price_id", "price")
	if err != nil {
		return "", err
	}
	how := argString(args, "how")
	if how != "end_sale_now" && how != "remove_not_started" {
		return "", plainError("how must be end_sale_now or remove_not_started.")
	}
	p, _, err := readProduct(ctx, s, pid)
	if err != nil {
		return "", err
	}
	raw, err := s.get(ctx, "/variants/"+sid+"/prices", url.Values{"size": {"50"}})
	if err != nil {
		return "", err
	}
	var h catalog.PriceHistory
	if err := json.Unmarshal(raw, &h); err != nil {
		return "", err
	}
	what := p.Name + ", " + p.sizeWords([]string{sid})
	now := s.Now()
	for _, it := range h.Items {
		if it.ID != id {
			continue
		}
		running := it.Kind == catalog.KindSale && !it.StartsAt.After(now) && it.EndsAt != nil && it.EndsAt.After(now)
		switch {
		case it.CancelledAt != nil:
			return "", plainError("This price was already removed.")
		case how == "end_sale_now" && !running:
			return "", plainError("Only a sale running now can be ended; this price is not one.")
		case how == "end_sale_now":
			return "End the sale of " + what + " at " + rupees(it.PricePaise) + " now: shoppers see the regular price again.", nil
		case it.StartsAt.Before(now):
			return "", plainError("This price has started, so it stays in the history; schedule_price sets a new one.")
		}
		return "Remove the price of " + rupees(it.PricePaise) + " for " + what + " that would start " + dayWords(it.StartsAt.In(gst.IST).Format(time.DateOnly)) + ".", nil
	}
	return "", plainError("This price is not one of that size's; get_product include prices lists them.")
}

var getDiscountsCard = Card{
	Name: "get_discounts", Title: "Read discount codes", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Reads the redeem codes shoppers type at checkout: all of them, one with its uses, the products and sizes a code can cover, or the shoppers a code can be kept for.",
	When:    "Read a code before save_discount and send back its version. products_for finds product and size ids by name; shoppers_for finds a shopper's id by name, email, phone or an address they had an order sent to.",
	Returns: "the codes, one code, the products and sizes matching products_for, or the shoppers matching shoppers_for.",
	Screen:  "Discounts.",
	Input: object(nil, map[string]any{
		"id":           text("One code's id, for its full details.", 36),
		"products_for": text("Words to find products and sizes a code can cover.", 100),
		"shoppers_for": text("A name, email, phone or address to find the shopper a code is kept for (owners and admins).", 100),
	}),
	Covers: []string{"GET /discounts", "GET /discounts/{id}", "GET /discounts/pickable", "GET /discounts/shoppers"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if q := argString(args, "shoppers_for"); q != "" {
			return s.get(ctx, "/discounts/shoppers", url.Values{"q": {q}})
		}
		if q := argString(args, "products_for"); q != "" {
			return s.get(ctx, "/discounts/pickable", url.Values{"q": {q}})
		}
		if argString(args, "id") != "" {
			id, err := idArg(args, "id", "code")
			if err != nil {
				return nil, err
			}
			return s.get(ctx, "/discounts/"+id, nil)
		}
		return s.get(ctx, "/discounts", nil)
	},
}

// discountWords sums up a code for a preview: "WELCOME10, 10% off every product".
func discountWords(d map[string]any) string {
	v, _ := d["value"].(float64)
	off := fmt.Sprintf("%d%% off", int(v))
	if d["kind"] == "flat" {
		off = rupees(int64(v)*100) + " off"
	}
	what := "every product"
	if d["applies_to"] == "chosen" {
		t, _ := d["targets"].([]any)
		what = fmt.Sprintf("%d chosen products and sizes", len(t))
	}
	if d["applies_to"] == "each" {
		t, _ := d["targets"].([]any)
		off, what = "its own saving on each of", eachWords(t)
	}
	code, _ := d["code"].(string)
	words := strings.ToUpper(strings.TrimSpace(code)) + ", " + off + " " + what
	if id, _ := d["for_customer_id"].(string); id != "" {
		words += ", kept for one shopper"
	}
	if first, _ := d["first_order_only"].(bool); first {
		words += ", first order only"
	}
	if shown, _ := d["offered"].(bool); shown {
		words += ", shown in the store's bag"
	}
	return words
}

// eachWords names each product of a code with its own saving: "2 products: Hat ₹300 off each piece, Belt 10% off".
func eachWords(targets []any) string {
	parts := make([]string, 0, len(targets))
	for _, raw := range targets {
		t, _ := raw.(map[string]any)
		v, _ := t["value"].(float64)
		off := fmt.Sprintf("%d%% off", int(v))
		if t["kind"] == "flat" {
			off = rupees(int64(v)*100) + " off each piece"
		}
		// A code read back from get_discounts names its products; a new one sent by an app may only carry ids.
		if name, _ := t["product_name"].(string); name != "" {
			off = name + " " + off
		}
		parts = append(parts, off)
	}
	what := "products"
	if len(targets) == 1 {
		what = "product"
	}
	return fmt.Sprintf("%d %s: %s", len(targets), what, strings.Join(parts, ", "))
}

var saveDiscountCard = Card{
	Name: "save_discount", Title: "Make or change a discount code", Part: "Catalog", Kind: Confirm, Perm: auth.PermPriceChange,
	Does:    "Makes a new redeem code, or changes one: percent or rupees off, what it covers, minimum order, uses, dates, first order only, shown in the store's bag, or kept for one shopper.",
	When:    "For a change, read the code with get_discounts id first and send it back whole with its version and the change made. set_discount_active switches a code on or off.",
	Returns: "the code as saved.",
	Rules:   "discount takes the fields get_discounts returns: code, kind (percent or flat, whole rupees), value, applies_to (all, chosen, or each: every target with its own kind and value), targets, min_order_rupees, max_uses, max_per_person, starts_at, ends_at, first_order_only, offered, creator, note, version, for_customer_id. offered true shows a single code in the bag to every shopper who can use it; for new shoppers also set first_order_only. An order takes one code; the bag names the one that saves most. for_customer_id, from get_discounts shoppers_for, keeps a single code for one shopper's account; empty gives it to everyone; both fields left out stay as they are. The shopper is emailed the first time; emailed_to or email_problem says whether it went, so tell the person. A code a campaign carries is never kept for one shopper, nor is a batch.",
	Next:    "Say the code and when shoppers can use it.",
	Screen:  "Discounts, New code, or open the code and Save.",
	Input: object([]string{"discount"}, map[string]any{
		"id":       text("The code's id when changing one; left out makes a new code.", 36),
		"discount": map[string]any{"type": "object", "description": "The whole code, as get_discounts returns it, with the change made."},
	}),
	Covers: []string{"POST /discounts", "PUT /discounts/{id}"},
	Preview: func(_ context.Context, _ *Server, args map[string]any) (string, error) {
		d, ok := args["discount"].(map[string]any)
		if !ok {
			return "", plainError("Send the code as discount.")
		}
		if argString(args, "id") == "" {
			return "Make the code " + discountWords(d) + ".", nil
		}
		return "Change the code " + discountWords(d) + ". Shoppers using it see the change at once.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		d, _ := args["discount"].(map[string]any)
		if argString(args, "id") == "" {
			return s.call(ctx, http.MethodPost, "/discounts", nil, d)
		}
		id, err := idArg(args, "id", "code")
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPut, "/discounts/"+id, nil, d)
	},
}

var setDiscountActiveCard = Card{
	Name: "set_discount_active", Title: "Switch a discount code on or off", Part: "Catalog", Kind: Confirm, Perm: auth.PermPriceChange,
	Does:    "Switches a redeem code on, so shoppers can use it, or off, so it stops working at checkout.",
	When:    "Find the code's id with get_discounts.",
	Returns: "the code as it now stands.",
	Screen:  "Discounts, the code's switch.",
	Input: object([]string{"id", "active"}, map[string]any{
		"id":     text("The code's id from get_discounts.", 36),
		"active": map[string]any{"type": "boolean", "description": "true switches it on, false off."},
	}),
	Covers: []string{"GET /discounts/{id}", "POST /discounts/{id}/active"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, err := idArg(args, "id", "code")
		if err != nil {
			return "", err
		}
		raw, err := s.get(ctx, "/discounts/"+id, nil)
		if err != nil {
			return "", err
		}
		var c struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(raw, &c)
		if on, _ := args["active"].(bool); on {
			return "Switch on the code " + c.Code + ": shoppers can use it.", nil
		}
		return "Switch off the code " + c.Code + ": it stops working at checkout.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "code")
		if err != nil {
			return nil, err
		}
		on, _ := args["active"].(bool)
		return s.call(ctx, http.MethodPost, "/discounts/"+id+"/active", nil, map[string]any{"active": on})
	},
}

var getSizeChartsCard = Card{
	Name: "get_size_charts", Title: "Read size charts", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Reads the size charts shoppers open from the size picker, or the products using one chart.",
	When:    "Read a chart before save_size_chart and send back its version. A product picks its chart with update_product size_chart_id.",
	Returns: "every chart with its columns, rows and version, or one chart's products.",
	Screen:  "Size charts.",
	Input:   object(nil, map[string]any{"products_of": text("A chart's id, to list the products using it.", 36)}),
	Covers:  []string{"GET /size-charts", "GET /size-charts/{id}/products"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if argString(args, "products_of") != "" {
			id, err := idArg(args, "products_of", "size chart")
			if err != nil {
				return nil, err
			}
			return s.get(ctx, "/size-charts/"+id+"/products", nil)
		}
		return s.get(ctx, "/size-charts", nil)
	},
}

var saveSizeChartCard = Card{
	Name: "save_size_chart", Title: "Make or change a size chart", Part: "Catalog", Kind: Confirm, Everyday: true, Adds: true, Perm: auth.PermCatalogManage,
	Does:    "Makes a size chart, or changes one: its name, kind, column headings, rows and note. Every product using it shows the change at once.",
	When:    "For a change, read it with get_size_charts first and send it back whole with its version.",
	Returns: "the chart as saved.",
	Rules:   "kind is one of " + strings.Join(catalog.ChartKinds, ", ") + ". Run check_words on the name and note.",
	Screen:  "Size charts, New chart, or the chart's Save.",
	Input: object([]string{"chart"}, map[string]any{
		"id":    text("The chart's id when changing one; left out makes a new chart.", 36),
		"chart": map[string]any{"type": "object", "description": "name, kind, columns (headings), rows (each a list of cells), note and version (0 for a new chart)."},
	}),
	Covers: []string{"POST /size-charts", "PUT /size-charts/{id}"},
	Preview: func(_ context.Context, _ *Server, args map[string]any) (string, error) {
		c, ok := args["chart"].(map[string]any)
		if !ok {
			return "", plainError("Send the chart as chart.")
		}
		name, _ := c["name"].(string)
		rows, _ := c["rows"].([]any)
		if argString(args, "id") == "" {
			return fmt.Sprintf("Make the size chart %s with %d rows.", name, len(rows)), nil
		}
		return fmt.Sprintf("Change the size chart %s (%d rows). Every product using it shows the change.", name, len(rows)), nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		c, _ := args["chart"].(map[string]any)
		if argString(args, "id") == "" {
			return s.call(ctx, http.MethodPost, "/size-charts", nil, c)
		}
		id, err := idArg(args, "id", "size chart")
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPut, "/size-charts/"+id, nil, c)
	},
}

var getSubBrandsCard = Card{
	Name: "get_sub_brands", Title: "Read sub-brands", Part: "Catalog", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Reads the sub-brands, like Wallets by NORAVÉ, with how many products each has.",
	When:    "Use it for a sub-brand's id, for create_product, update_product or list_products.",
	Returns: "every sub-brand with its name, the name shoppers see and its product count.",
	Screen:  "Products, Sub-brands.",
	Covers:  []string{"GET /sub-brands"},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		return s.get(ctx, "/sub-brands", nil)
	},
}

var saveSubBrandCard = Card{
	Name: "save_sub_brand", Title: "Make or rename a sub-brand", Part: "Catalog", Kind: Confirm, Everyday: true, Adds: true, Perm: auth.PermCatalogManage,
	Does:    "Makes a sub-brand, or renames one; shoppers see it as the name followed by by NORAVÉ on every product in it.",
	When:    "Read get_sub_brands first so a sub-brand is not made twice.",
	Returns: "the sub-brand as saved.",
	Rules:   "Run check_words on the name first.",
	Screen:  "Products, Sub-brands, New, or Rename.",
	Input: object([]string{"name"}, map[string]any{
		"id":   text("The sub-brand's id when renaming; left out makes a new one.", 36),
		"name": text("The name, for example Wallets.", 60),
	}),
	Covers: []string{"POST /sub-brands", "PATCH /sub-brands/{id}"},
	Preview: func(_ context.Context, _ *Server, args map[string]any) (string, error) {
		if argString(args, "id") == "" {
			return "Make the sub-brand " + argString(args, "name") + ".", nil
		}
		return "Rename the sub-brand to " + argString(args, "name") + ": every product in it shows the new name.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		body := map[string]any{"name": argString(args, "name")}
		if argString(args, "id") == "" {
			return s.call(ctx, http.MethodPost, "/sub-brands", nil, body)
		}
		id, err := idArg(args, "id", "sub-brand")
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPatch, "/sub-brands/"+id, nil, body)
	},
}

var amazonCheckCard = Card{
	Name: "amazon_check", Title: "Read the Amazon check", Part: "Amazon", Kind: Read, Perm: auth.PermAmazonView,
	Does:    "Reads how NORAVÉ's products on Amazon.in compare with Mission Control: the summary, products that differ or match, one product's comparison, or the past checks.",
	When:    "run_amazon_check checks again now.",
	Returns: "the summary, a page of products (state differs, match or not_on_amazon), one product, or a page of past checks.",
	Screen:  "Amazon.",
	Input: object([]string{"part"}, map[string]any{
		"part":       map[string]any{"type": "string", "enum": []string{"summary", "products", "product", "checks"}, "description": "summary, products, product or checks."},
		"state":      map[string]any{"type": "string", "enum": []string{"differs", "match", "not_on_amazon"}, "description": "products: only this state."},
		"product_id": text("product: the product's id.", 36),
		"page":       map[string]any{"type": "integer", "minimum": 1, "description": "products or checks: page number, from 1."},
	}),
	Covers: []string{"GET /amazon/summary", "GET /amazon/products", "GET /amazon/products/{id}", "GET /amazon/checks"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		q := url.Values{}
		if n, ok := intArg(args, "page"); ok {
			q.Set("page", strconv.Itoa(n))
		}
		switch argString(args, "part") {
		case "summary":
			return s.get(ctx, "/amazon/summary", nil)
		case "products":
			if st := argString(args, "state"); st != "" {
				q.Set("state", st)
			}
			return s.get(ctx, "/amazon/products", q)
		case "product":
			id, err := idArg(args, "product_id", "product")
			if err != nil {
				return nil, err
			}
			return s.get(ctx, "/amazon/products/"+id, nil)
		case "checks":
			return s.get(ctx, "/amazon/checks", q)
		}
		return nil, plainError("part must be summary, products, product or checks.")
	},
}

var runAmazonCheckCard = Card{
	Name: "run_amazon_check", Title: "Check Amazon now", Part: "Amazon", Kind: Direct, Perm: auth.PermAmazonCheck,
	Does:    "Checks NORAVÉ's Amazon.in listings against Mission Control now, instead of waiting for the next check.",
	When:    "Use it when the person wants fresh results; amazon_check reads them. A listings report file is uploaded on the screen.",
	Returns: "the new check and what it found.",
	Screen:  "Amazon, Check now, or Upload report.",
	Covers:  []string{"POST /amazon/checks/run"},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		return s.call(ctx, http.MethodPost, "/amazon/checks/run", nil, nil)
	},
}

var setAmazonSKUCard = Card{
	Name: "set_amazon_sku", Title: "Link a size to its Amazon SKU", Part: "Amazon", Kind: Direct, Perm: auth.PermCatalogManage,
	Does:    "Links one size of a product to its SKU on Amazon.in, so the Amazon check compares the right listing.",
	When:    "Find the size's id with get_product. An empty amazon_sku removes the link.",
	Returns: "that it is saved.",
	Screen:  "Amazon, open the product, the size's Amazon SKU.",
	Input: object([]string{"size_id", "amazon_sku"}, map[string]any{
		"size_id":    text("The size's id from get_product.", 36),
		"amazon_sku": text("The SKU on Amazon.in; empty removes the link.", 40),
	}),
	Covers: []string{"PUT /amazon/sizes/{id}/sku"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "size_id", "size")
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPut, "/amazon/sizes/"+id+"/sku", nil, map[string]any{"amazon_sku": argString(args, "amazon_sku")})
	},
}
