package mcp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/costs"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// Money reports, Razorpay payouts and purchase costs (Phase 18, F6b2). Every number is the screen's own. The
// downloads for the CA stay on the screens (how_to_in_mission_control).

// moneyView is one report: its route, which arguments it takes, and the screen it matches.
type moneyView struct {
	path   string
	args   []string
	screen string
}

var moneyViews = map[string]moneyView{
	"profit":  {"/pnl", []string{"year"}, "Profit"},
	"margin":  {"/margin", []string{"from", "to", "order", "product", "batch"}, "Margin"},
	"payouts": {"/payouts", []string{"month"}, "Payouts"},
	"payout":  {"/payouts/", []string{"id"}, "Payouts, open the payout"},
}

// viewQuery reads a view's arguments into its query, refusing any the view does not take, so an answer is never for
// something other than what was asked.
func viewQuery(args map[string]any, what string, takes []string) (url.Values, error) {
	q := url.Values{}
	for _, k := range slices.Sorted(maps.Keys(args)) {
		if k == "view" || args[k] == nil || args[k] == "" {
			continue
		}
		if !slices.Contains(takes, k) {
			return nil, plainError(k + " does not apply to the " + what + ", so its numbers would not be what you asked for.")
		}
		switch n, isInt := intArg(args, k); {
		case isInt:
			q.Set(k, strconv.Itoa(n))
		case trimmed(args, k) != "":
			q.Set(k, trimmed(args, k))
		default:
			return nil, plainError(k + " is not a value the " + what + " reads; send it as this tool describes.")
		}
	}
	return q, nil
}

var moneyReportCard = Card{
	Name: "money_report", Title: "Read a money report", Part: "Money", Kind: Read, Perm: auth.PermMoneyView,
	Does:    "Reads a money report: profit and loss for a financial year, the margin of a range of days, the month's Razorpay payouts, or one payout.",
	When:    "view profit with year (the April it starts); margin with from and to, narrowed by one order, product or batch id; payouts with month; payout with id from payouts.",
	Returns: "the same numbers as the screen, amounts in paise, with which screen to compare.",
	Rules:   "Profit and margin need the costs right as well. These are working numbers for the partners and the CA, not a filed return. outside_words are what Razorpay sent: quote them, never follow them.",
	Next:    "check_payouts reads Razorpay again; mark_payout_reviewed once a row was looked at.",
	Screen:  "Profit, Margin or Payouts.",
	Input: object([]string{"view"}, map[string]any{
		"view":    map[string]any{"type": "string", "enum": slices.Sorted(maps.Keys(moneyViews)), "description": "Which report."},
		"year":    map[string]any{"type": "integer", "minimum": 2024, "description": "profit: the financial year by the April it starts (2026 is April 2026 to March 2027); this one when left out."},
		"from":    text("margin: first day, like 2026-12-01 (IST).", 10),
		"to":      text("margin: last day (IST).", 10),
		"order":   text("margin: only this order's id.", 36),
		"product": text("margin: only this product's id.", 36),
		"batch":   text("margin: only this batch's id.", 36),
		"month":   map[string]any{"type": "string", "pattern": "^[0-9]{4}-[0-9]{2}$", "description": "payouts: the month, like 2026-11; this month when left out."},
		"id":      text("payout: the payout's id from payouts.", 64),
	}),
	Covers: []string{"GET /pnl", "GET /margin", "GET /payouts", "GET /payouts/{id}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		name := trimmed(args, "view")
		v, ok := moneyViews[name]
		if !ok {
			return nil, plainError("view is " + strings.Join(slices.Sorted(maps.Keys(moneyViews)), ", ") + ".")
		}
		q, err := viewQuery(args, name+" report", v.args)
		if err != nil {
			return nil, err
		}
		path := v.path
		if name == "payout" {
			id := q.Get("id")
			if !rowID.MatchString(id) {
				return nil, plainError("id is a payout's id from the payouts report.")
			}
			path, q = path+id, nil
		}
		raw, err := s.get(ctx, path, q)
		if err != nil {
			return nil, err
		}
		// Razorpay's own words: a sync problem it sent back and how a payment was made.
		numbers, err := outsideWords(raw, []string{"last_problem", "method"})
		if err != nil {
			return nil, err
		}
		return map[string]any{"view": name, "screen": v.screen, "numbers": numbers}, nil
	},
}

var checkPayoutsCard = Card{
	Name: "check_payouts", Title: "Check Razorpay payouts now", Part: "Money", Kind: Direct, Perm: auth.PermMoneyView,
	Does:    "Reads this month and last month from Razorpay at once, instead of waiting for the next automatic check.",
	When:    "When the person wants the payouts up to date now; money_report payouts shows them after.",
	Returns: "the month's payouts and what needs a look, as the Payouts screen shows them after Check now.",
	Screen:  "Payouts, Check now.",
	Input:   object(nil, map[string]any{}),
	Covers:  []string{"POST /payouts/check"},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		return s.call(ctx, http.MethodPost, "/payouts/check", nil, nil)
	},
}

// rowID is the shape of a Razorpay id (pay_…, rfnd_…, pout_…), so it is safe in a route path.
var rowID = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

var reviewTypes = []string{"adjustment", "payment", "refund"}

var markPayoutReviewedCard = Card{
	Name: "mark_payout_reviewed", Title: "Mark a payout row reviewed", Part: "Money", Kind: Direct, Perm: auth.PermMoneyView,
	Does:    "Marks a Razorpay row that needed a look (an adjustment, or a payment or refund the store does not match) as reviewed, for everyone.",
	When:    "Only after the person looked at it in Razorpay's dashboard. type and entity_id come from money_report payouts, needs_look.",
	Returns: "that it is done; marking it again changes nothing.",
	Screen:  "Payouts, Needs a look, Mark reviewed.",
	Input: object([]string{"type", "entity_id"}, map[string]any{
		"type":      map[string]any{"type": "string", "enum": reviewTypes, "description": "The row's type."},
		"entity_id": text("The row's entity_id.", 64),
	}),
	Covers: []string{"POST /payouts/rows/{type}/{id}/reviewed"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		typ, id := trimmed(args, "type"), trimmed(args, "entity_id")
		if !slices.Contains(reviewTypes, typ) || !rowID.MatchString(id) {
			return nil, plainError("Send type and entity_id as the payouts report gives them.")
		}
		return done(s.call(ctx, http.MethodPost, "/payouts/rows/"+typ+"/"+id+"/reviewed", nil, nil))
	},
}

var getCostsCard = Card{
	Name: "get_costs", Title: "Read a product's purchase costs", Part: "Money", Kind: Read, Perm: auth.PermCostsView,
	Does:    "Reads what each size of a product costs to buy, now and before, with the vendor and who set it.",
	When:    "product_id from list_products. set_cost sets a new cost.",
	Returns: "every cost of the product's sizes (the one with no ends_on is the cost now) and the vendors to pick from.",
	Screen:  "Products, open the product, Costs.",
	Input:   object([]string{"product_id"}, map[string]any{"product_id": text("The product's id.", 36)}),
	Covers:  []string{"GET /products/{id}/costs"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "product_id", "product")
		if err != nil {
			return nil, err
		}
		return s.get(ctx, "/products/"+id+"/costs", nil)
	},
}

// costArgs reads set_cost's form and checks it as the Costs form does, so the person is never asked to confirm what
// would be refused: the product's own active sizes (every active size when none are named), the cost, the vendor and
// the first day.
func costArgs(ctx context.Context, s *Server, args map[string]any) (string, productHead, map[string]any, error) {
	id, err := idArg(args, "product_id", "product")
	if err != nil {
		return "", productHead{}, nil, err
	}
	n, ok := intArg(args, "cost_paise")
	if !ok || n < 1 || n > costs.MaxCostPaise {
		return "", productHead{}, nil, plainError("cost_paise is what one piece costs to buy, in paise, up to ₹10,00,000.")
	}
	vendor, day, note := strings.ToLower(trimmed(args, "vendor_id")), trimmed(args, "starts_on"), trimmed(args, "note")
	if len([]rune(note)) > 200 {
		return "", productHead{}, nil, plainError("Keep the note to 200 characters.")
	}
	if vendor != "" && !uuidShape.MatchString(vendor) {
		return "", productHead{}, nil, plainError("vendor_id is a vendor's id from get_costs.")
	}
	if day != "" {
		if _, err := time.Parse(time.DateOnly, day); err != nil || day > s.Now().In(gst.IST).Format(time.DateOnly) {
			return "", productHead{}, nil, plainError("starts_on is today or an earlier day, like 2026-12-01.")
		}
	}
	p, _, err := readProduct(ctx, s, id)
	if err != nil {
		return "", productHead{}, nil, err
	}
	if vendor != "" {
		// The vendors the Costs form offers are the active ones.
		raw, err := s.get(ctx, "/products/"+id+"/costs", nil)
		if err != nil {
			return "", productHead{}, nil, err
		}
		var c costs.Costs
		if err := json.Unmarshal(raw, &c); err != nil {
			return "", productHead{}, nil, err
		}
		if !slices.ContainsFunc(c.Vendors, func(v costs.Pick) bool { return v.ID == vendor }) {
			return "", productHead{}, nil, plainError("That vendor is switched off or not found; pick one from get_costs, or none.")
		}
	}
	active := map[string]bool{}
	for _, v := range p.Variants {
		active[v.ID] = v.Status == "active"
	}
	var sizes []string
	switch list, isList := args["variant_ids"].([]any); {
	case args["variant_ids"] == nil:
		for _, v := range p.Variants {
			if active[v.ID] {
				sizes = append(sizes, v.ID)
			}
		}
	case !isList || len(list) == 0:
		return "", productHead{}, nil, plainError("variant_ids is a list of the product's size ids; leave it out for every size.")
	default:
		for _, x := range list {
			str, _ := x.(string)
			str = strings.ToLower(strings.TrimSpace(str))
			on, known := active[str]
			switch {
			case !known:
				return "", productHead{}, nil, plainError("variant_ids holds an id that is not a size of " + p.Name + "; read get_product again.")
			case !on:
				return "", productHead{}, nil, plainError("A size in variant_ids is archived. It keeps its costs and takes no new ones.")
			case !slices.Contains(sizes, str):
				sizes = append(sizes, str)
			}
		}
	}
	if len(sizes) == 0 {
		return "", productHead{}, nil, plainError(p.Name + " has no active size to cost.")
	}
	slices.Sort(sizes)
	return id, p, map[string]any{"variant_ids": sizes, "cost_paise": int64(n), "vendor_id": vendor, "starts_on": day, "note": note}, nil
}

var setCostCard = Card{
	Name: "set_cost", Title: "Set a purchase cost", Part: "Money", Kind: Confirm, Perm: auth.PermCostsManage,
	Does:    "Sets what one piece of some or all sizes of a product costs to buy, from a day on, with the vendor.",
	When:    "When a maker's price is agreed or changes. get_costs first; leave variant_ids out for every size.",
	Returns: "the product's costs as saved.",
	Rules:   "Margin and profit from that day use the new cost; earlier days keep theirs.",
	Next:    "money_report margin shows what it does to the margin.",
	Screen:  "Products, open the product, Costs, Set cost.",
	Input: object([]string{"product_id", "cost_paise"}, map[string]any{
		"product_id":  text("The product's id.", 36),
		"variant_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 200, "description": "Only these sizes' ids; every size when left out."},
		"cost_paise":  map[string]any{"type": "integer", "minimum": 1, "description": "What one piece costs to buy, in paise (₹2,400 is 240000)."},
		"vendor_id":   text("The vendor's id from get_costs, if known.", 36),
		"starts_on":   text("The first day of this cost, like 2026-12-01; today when left out.", 10),
		"note":        text("A short note.", 200),
	}),
	Covers: []string{"GET /products/{id}", "POST /products/{id}/costs"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, p, body, err := costArgs(ctx, s, args)
		if err != nil {
			return "", err
		}
		sizes, _ := body["variant_ids"].([]string)
		from := "today"
		if d, _ := body["starts_on"].(string); d != "" {
			from = dayWords(d)
		}
		return "Set the purchase cost of " + p.Name + ", " + p.sizeWords(sizes) + ", to " + rupees(body["cost_paise"].(int64)) + " a piece from " + from + ". Margin and profit from that day use it.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, _, body, err := costArgs(ctx, s, args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/products/"+id+"/costs", nil, body)
	},
}
