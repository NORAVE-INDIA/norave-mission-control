package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/delivery"
)

// Pre-order batches and delivery (Phase 18, F3c). Opening a batch, moving its dispatch day and recording what
// arrived are the screens' fresh code steps, so those three are Approvals; calling a batch off refunds orders and
// stays on the screen (how_to).

// batchHead is what a preview needs about a batch.
type batchHead struct {
	ProductName string   `json:"product_name"`
	Label       string   `json:"label"`
	Pieces      int      `json:"pieces"`
	GoAhead     int      `json:"go_ahead"`
	Held        int      `json:"held"`
	OpensOn     string   `json:"opens_on"`
	ClosesOn    string   `json:"closes_on"`
	DispatchBy  string   `json:"dispatch_by"`
	Notes       string   `json:"notes"`
	State       string   `json:"state"`
	Actions     []string `json:"actions"`
	Version     int      `json:"version"`
	Sizes       []struct {
		VariantID string `json:"variant_id"`
		Size      string `json:"size"`
		Colour    string `json:"colour"`
		Held      int    `json:"held"`
	} `json:"sizes"`
}

func (b batchHead) name() string { return b.Label + " of " + b.ProductName }

// readBatch reads a batch for a step and refuses one its state does not allow, or an old version.
func readBatch(ctx context.Context, s *Server, args map[string]any, action string) (string, batchHead, error) {
	var b batchHead
	id, err := idArg(args, "id", "batch")
	if err != nil {
		return "", b, err
	}
	raw, err := s.get(ctx, "/batches/"+id, nil)
	if err != nil {
		return "", b, err
	}
	if err := json.Unmarshal(raw, &b); err != nil {
		return "", b, err
	}
	if v, ok := intArg(args, "version"); !ok || v != b.Version {
		return "", b, plainError(fmt.Sprintf("The batch changed since it was read, or version is missing: read get_batches again and send version %d.", b.Version))
	}
	if !slices.Contains(b.Actions, action) {
		return "", b, plainError(b.name() + " is " + b.State + " now, so this step is not open for it.")
	}
	return id, b, nil
}

// day writes a batch day (2027-01-12) as 12 Jan 2027.
func day(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("2 Jan 2006")
}

// withBatch adds a batch's id and version to a step's inputs.
func withBatch(more map[string]any) map[string]any {
	out := map[string]any{
		"id":      text("The batch's id from get_batches.", 36),
		"version": map[string]any{"type": "integer", "description": "The batch's version from get_batches."},
	}
	maps.Copy(out, more)
	return out
}

var getBatchesCard = Card{
	Name: "get_batches", Title: "Read batches", Part: "Stock", Kind: Read, Perm: auth.PermBatchesView,
	Does:    "Reads pre-order batches: the list with what each holds, or one batch in full with its sizes and the piece numbers orders hold.",
	When:    "Read a batch before any batch step and send back its version. product narrows the list to one product; id with orders lists the orders waiting on that batch.",
	Returns: "a page of batches and the totals now, or one batch with its days, state, the steps open for it (actions), its sizes and its numbers with their order ids, or with orders a page of its orders.",
	Screen:  "Batches.",
	Input: object(nil, map[string]any{
		"id":      text("One batch's id, to read it in full.", 36),
		"orders":  map[string]any{"type": "boolean", "description": "With id: the batch's orders instead, a page at a time."},
		"product": text("Only this product's batches, by its id.", 36),
		"show":    map[string]any{"type": "string", "enum": []string{"open", "moving", "due"}, "description": "Only the batches a total counts: open, moving (not dispatched or called off) or due (dispatch in 3 days or late). Every batch when left out."},
		"page":    map[string]any{"type": "integer", "minimum": 1, "description": "Which page, from 1."},
		"size":    map[string]any{"type": "integer", "enum": []int{10, 20, 50, 100}, "description": "Batches per page."},
	}),
	Covers: []string{"GET /batches", "GET /batches/{id}", "GET /batches/{id}/orders"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		q := url.Values{}
		for _, k := range []string{"page", "size"} {
			if n, ok := intArg(args, k); ok {
				q.Set(k, strconv.Itoa(n))
			}
		}
		if show := argString(args, "show"); show != "" {
			q.Set("show", show)
		}
		if argString(args, "id") != "" {
			id, err := idArg(args, "id", "batch")
			if err != nil {
				return nil, err
			}
			if b, _ := args["orders"].(bool); b {
				return s.get(ctx, "/batches/"+id+"/orders", q)
			}
			return s.get(ctx, "/batches/"+id, nil)
		}
		if argString(args, "product") != "" {
			id, err := idArg(args, "product", "product")
			if err != nil {
				return nil, err
			}
			q.Set("product", id)
		}
		return s.get(ctx, "/batches", q)
	},
}

var batchPlanInputs = map[string]any{
	"pieces":      map[string]any{"type": "integer", "minimum": 1, "description": "How many pieces the batch makes."},
	"go_ahead":    map[string]any{"type": "integer", "minimum": 1, "description": "How many reserved pieces the maker needs to start."},
	"opens_on":    text("The day reservations open, like 2027-01-12.", 10),
	"closes_on":   text("The day reservations close, like 2027-01-26.", 10),
	"dispatch_by": text("The day the pieces leave at the latest, like 2027-02-20.", 10),
	"notes":       text("Notes for the team.", 1000),
}

// planBody is the batch form: what the call sends, the rest kept from the batch it changes.
func planBody(args map[string]any, from batchHead) map[string]any {
	body := map[string]any{"pieces": from.Pieces, "go_ahead": from.GoAhead, "opens_on": from.OpensOn, "closes_on": from.ClosesOn, "dispatch_by": from.DispatchBy, "notes": from.Notes}
	for _, k := range []string{"pieces", "go_ahead"} {
		if n, ok := intArg(args, k); ok {
			body[k] = n
		}
	}
	for _, k := range []string{"opens_on", "closes_on", "dispatch_by"} {
		if v := argString(args, k); v != "" {
			body[k] = v
		}
	}
	if _, ok := args["notes"]; ok {
		body["notes"] = argString(args, "notes")
	}
	return body
}

// planProblems refuses a plan the route would refuse, with its own words, before the person is asked.
func planProblems(s *Server, body map[string]any) error {
	n := func(k string) int { v, _ := body[k].(int); return v }
	str := func(k string) string { v, _ := body[k].(string); return v }
	bad := catalog.BatchPlanProblems(catalog.BatchInput{Pieces: n("pieces"), GoAhead: n("go_ahead"), OpensOn: str("opens_on"),
		ClosesOn: str("closes_on"), DispatchBy: str("dispatch_by"), Notes: str("notes")}, s.Now())
	return refused("This plan would be refused.", bad)
}

// refused turns the fields a save would refuse into one plain error, or nil when there are none.
func refused(lead string, bad map[string]string) error {
	if len(bad) == 0 {
		return nil
	}
	lines := []string{lead}
	for _, k := range slices.Sorted(maps.Keys(bad)) {
		lines = append(lines, k+": "+bad[k])
	}
	return plainError(strings.Join(lines, " "))
}

// planWords writes a batch plan for a preview.
func planWords(p map[string]any) string {
	return fmt.Sprintf("%v pieces, the maker starts at %v reserved, reservations from %s to %s, dispatch by %s",
		p["pieces"], p["go_ahead"], day(fmt.Sprint(p["opens_on"])), day(fmt.Sprint(p["closes_on"])), day(fmt.Sprint(p["dispatch_by"])))
}

// withProduct adds product_id to inputs.
func withProduct(more map[string]any) map[string]any {
	out := map[string]any{"product_id": productIDInput}
	maps.Copy(out, more)
	return out
}

var planBatchCard = Card{
	Name: "plan_batch", Title: "Plan a batch", Part: "Stock", Kind: Confirm, Perm: auth.PermBatchesManage,
	Does:    "Plans the next pre-order batch of a product: pieces, how many reserved before the maker starts, the reservation days and the dispatch day.",
	When:    "Days are like 2027-01-12, IST. Nothing shows on the store until the batch opens (open_batch).",
	Returns: "the planned batch.",
	Screen:  "Products, open the product, Batches, Plan a batch.",
	Input:   object([]string{"product_id", "pieces", "go_ahead", "opens_on", "closes_on", "dispatch_by"}, withProduct(batchPlanInputs)),
	Covers:  []string{"GET /products/{id}", "POST /products/{id}/batches"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, err := idArg(args, "product_id", "product")
		if err != nil {
			return "", err
		}
		p, _, err := readProduct(ctx, s, id)
		if err != nil {
			return "", err
		}
		body := planBody(args, batchHead{})
		if err := planProblems(s, body); err != nil {
			return "", err
		}
		return "Plan a batch of " + p.Name + ": " + planWords(body) + ". Nothing shows on the store until it opens.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "product_id", "product")
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/products/"+id+"/batches", nil, planBody(args, batchHead{}))
	},
}

var updateBatchCard = Card{
	Name: "update_batch", Title: "Change a planned batch", Part: "Stock", Kind: Confirm, Perm: auth.PermBatchesManage,
	Does:    "Changes the plan of a batch that has not opened: pieces, the go ahead number, its days or notes. What is not sent stays.",
	When:    "Read get_batches with its id first and send its version. Once a batch is open, batch_new_date moves the dispatch day.",
	Returns: "the batch as it now stands.",
	Screen:  "Batches, open the batch, Edit.",
	Input:   object([]string{"id", "version"}, withBatch(batchPlanInputs)),
	Covers:  []string{"GET /batches/{id}", "PATCH /batches/{id}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, b, err := readBatch(ctx, s, args, catalog.BatchActEdit)
		if err != nil {
			return "", err
		}
		body := planBody(args, b)
		if err := planProblems(s, body); err != nil {
			return "", err
		}
		return "Change the plan of " + b.name() + " to " + planWords(body) + ". Nothing shows on the store until it opens.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, b, err := readBatch(ctx, s, args, catalog.BatchActEdit)
		if err != nil {
			return nil, err
		}
		body := planBody(args, b)
		body["version"] = b.Version
		return s.call(ctx, http.MethodPatch, "/batches/"+id, nil, body)
	},
}

// batchStep is one step on a batch: its action name, its route, its preview sentence and its inputs.
type batchStep struct {
	action, path string
	words        func(b batchHead, args map[string]any) (string, error)
	body         func(args map[string]any) (map[string]any, error)
	// check refuses, before the person is asked, what the route would refuse for this batch or this person.
	check func(ctx context.Context, s *Server, b batchHead, args map[string]any) error
}

func (st batchStep) preview(ctx context.Context, s *Server, args map[string]any) (string, error) {
	_, b, err := readBatch(ctx, s, args, st.action)
	if err != nil {
		return "", err
	}
	if st.body != nil {
		if _, err := st.body(args); err != nil {
			return "", err
		}
	}
	if st.check != nil {
		if err := st.check(ctx, s, b, args); err != nil {
			return "", err
		}
	}
	return st.words(b, args)
}

func (st batchStep) run(ctx context.Context, s *Server, args map[string]any) (any, error) {
	id, b, err := readBatch(ctx, s, args, st.action)
	if err != nil {
		return nil, err
	}
	body := map[string]any{}
	if st.body != nil {
		if body, err = st.body(args); err != nil {
			return nil, err
		}
	}
	body["version"] = b.Version
	return s.call(ctx, http.MethodPost, "/batches/"+id+"/"+st.path, nil, body)
}

// batchCard makes a batch step's card.
func batchCard(c Card, st batchStep, more map[string]any, required ...string) Card {
	c.Part, c.Perm = "Stock", auth.PermBatchesManage
	c.Input = object(append([]string{"id", "version"}, required...), withBatch(more))
	c.Covers = []string{"GET /batches/{id}", "POST /batches/{id}/" + st.path}
	c.Preview, c.Run = st.preview, st.run
	return c
}

const approvalNext = "Give the person the page to open; once they approved it there, call again with confirm_key."

var openBatchCard = batchCard(Card{
	Name: "open_batch", Title: "Open a batch", Kind: Approval,
	Does:    "Opens a planned batch for reservations: the product turns Pre-order on the store at once.",
	When:    "Read get_batches first. The person approves it on the NORAVÉ page with their code.",
	Returns: "the open batch.",
	Next:    approvalNext,
	Screen:  "Batches, open the batch, Open.",
}, batchStep{action: catalog.BatchActOpen, path: "open", words: func(b batchHead, _ map[string]any) (string, error) {
	return fmt.Sprintf("Open %s for reservations: %s turns Pre-order on the store at once, %d pieces, reservations until %s, dispatch by %s.",
		b.name(), b.ProductName, b.Pieces, day(b.ClosesOn), day(b.DispatchBy)), nil
}}, nil)

var closeBatchCard = batchCard(Card{
	Name: "close_batch", Title: "Close reservations", Kind: Confirm,
	Does:    "Stops reservations on a batch before its closing day. Orders that hold a piece keep it.",
	When:    "Read get_batches first.",
	Returns: "the closed batch.",
	Screen:  "Batches, open the batch, Close reservations.",
}, batchStep{action: catalog.BatchActClose, path: "close", words: func(b batchHead, _ map[string]any) (string, error) {
	return fmt.Sprintf("Stop reservations on %s now, with %d of %d pieces held. Shoppers can no longer reserve one; orders that hold a piece keep it.", b.name(), b.Held, b.Pieces), nil
}}, nil)

var goAheadCard = batchCard(Card{
	Name: "batch_go_ahead", Title: "Tell the maker to start", Kind: Confirm,
	Does:    "Records that the maker starts the batch, with the maker's name and, for those who keep costs, what it costs. Reservations close if still open.",
	When:    "Read get_batches first. cost_rupees only for owners, admins and finance. bis_ok true only after the person was told the maker has no BIS licence in force for footwear and still says go ahead.",
	Returns: "the batch going ahead.",
	Screen:  "Batches, open the batch, Go ahead.",
}, batchStep{action: catalog.BatchActGoAhead, path: "go-ahead",
	words: func(b batchHead, args map[string]any) (string, error) {
		cost := ""
		if p, ok := paiseArg(args, "cost_rupees"); ok {
			cost = ", for " + rupees(p)
		}
		return fmt.Sprintf("Tell %s to start %s%s, with %d of %d pieces held. Reservations close if still open.",
			strings.TrimSpace(argString(args, "maker_name")), b.name(), cost, b.Held, b.Pieces), nil
	},
	body: func(args map[string]any) (map[string]any, error) {
		maker := strings.TrimSpace(argString(args, "maker_name"))
		if len([]rune(maker)) < 2 {
			return nil, plainError("maker_name is the maker's name.")
		}
		body := map[string]any{"maker_name": maker, "bis_ok": args["bis_ok"] == true}
		if _, sent := args["cost_rupees"]; sent {
			p, ok := paiseArg(args, "cost_rupees")
			if !ok {
				return nil, plainError("cost_rupees is the batch's cost in rupees, like 45000.")
			}
			body["cost_paise"] = p
		}
		return body, nil
	},
	check: func(ctx context.Context, _ *Server, _ batchHead, args map[string]any) error {
		if _, sent := args["cost_rupees"]; !sent {
			return nil
		}
		if p, ok := auth.FromContext(ctx); !ok || !auth.Can(p.Role, auth.PermCostsManage) {
			return plainError("Only owners, admins and finance write what a batch costs; leave cost_rupees out.")
		}
		return nil
	}},
	map[string]any{
		"maker_name":  text("The maker's name.", 80),
		"cost_rupees": map[string]any{"type": "number", "minimum": 0, "description": "What the batch costs, in rupees."},
		"bis_ok":      map[string]any{"type": "boolean", "description": "Footwear from a maker with no BIS licence in force, confirmed by the person."},
	}, "maker_name")

var batchNewDateCard = batchCard(Card{
	Name: "batch_new_date", Title: "Move a batch's dispatch day", Kind: Approval,
	Does:    "Moves an open batch's dispatch day later, once. Every shopper whose order holds a piece is emailed the new day.",
	When:    "Read get_batches first. The person approves it on the NORAVÉ page with their code.",
	Returns: "the batch with its new day.",
	Rules:   "It moves only once and only later; the first promise stays on record.",
	Next:    approvalNext,
	Screen:  "Batches, open the batch, New date.",
}, batchStep{action: catalog.BatchActExtend, path: "extend",
	words: func(b batchHead, args map[string]any) (string, error) {
		return fmt.Sprintf("Move the dispatch day of %s from %s to %s. Shoppers whose orders hold a piece (%d pieces) are emailed the new day. This can be done once.",
			b.name(), day(b.DispatchBy), day(argString(args, "dispatch_by")), b.Held), nil
	},
	body: func(args map[string]any) (map[string]any, error) {
		d := argString(args, "dispatch_by")
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return nil, plainError("dispatch_by is the new day, like 2027-02-28.")
		}
		return map[string]any{"dispatch_by": d}, nil
	},
	check: func(_ context.Context, s *Server, b batchHead, args map[string]any) error {
		if why := catalog.ExtendProblem(b.DispatchBy, argString(args, "dispatch_by"), s.Now()); why != "" {
			return plainError(why)
		}
		return nil
	}},
	map[string]any{"dispatch_by": text("The new dispatch day, like 2027-02-28.", 10)}, "dispatch_by")

var batchArrivedCard = batchCard(Card{
	Name: "batch_arrived", Title: "Record what arrived", Kind: Approval,
	Does:    "Records the good pieces of each size that came from the maker: pieces orders hold stay with them and the rest goes into stock.",
	When:    "Read get_batches first for its sizes. Send every size with its good pieces; a size left out counts as none. The person approves it on the NORAVÉ page with their code.",
	Returns: "the batch as arrived.",
	Rules:   "A size with fewer good pieces than orders hold is refused; that choice is made on the Batches page.",
	Next:    approvalNext,
	Screen:  "Batches, open the batch, Arrived.",
}, batchStep{action: catalog.BatchActArrive, path: "arrive", words: arrivalWords, body: arrivalBody},
	map[string]any{"sizes": map[string]any{"type": "array", "minItems": 1, "maxItems": 200, "items": object([]string{"variant_id", "good"}, map[string]any{
		"variant_id": text("The size's id from get_batches sizes.", 36),
		"good":       map[string]any{"type": "integer", "minimum": 0, "maximum": 100000, "description": "Good pieces of it."},
	}), "description": "Every size with its good pieces."}}, "sizes")

// arrivalBody reads the good pieces per size in the route's shape.
func arrivalBody(args map[string]any) (map[string]any, error) {
	raw, _ := args["sizes"].([]any)
	if len(raw) == 0 {
		return nil, plainError("Send sizes, every size with its good pieces.")
	}
	sizes := make([]map[string]any, 0, len(raw))
	for _, it := range raw {
		m, _ := it.(map[string]any)
		id, err := idArg(m, "variant_id", "size")
		if err != nil {
			return nil, err
		}
		n, ok := intArg(m, "good")
		if !ok || n < 0 {
			return nil, plainError("Each size needs good, the good pieces, 0 or more.")
		}
		sizes = append(sizes, map[string]any{"variant_id": id, "good": n})
	}
	return map[string]any{"sizes": sizes}, nil
}

// arrivalWords says what an arrival does per size, refusing a size short of what orders hold.
func arrivalWords(b batchHead, args map[string]any) (string, error) {
	body, err := arrivalBody(args)
	if err != nil {
		return "", err
	}
	good := map[string]int{}
	for _, s := range body["sizes"].([]map[string]any) {
		good[s["variant_id"].(string)] += s["good"].(int)
	}
	var lines []string
	total, held := 0, 0
	for _, s := range b.Sizes {
		name := strings.TrimSpace(s.Size + " " + s.Colour)
		g := good[s.VariantID]
		delete(good, s.VariantID)
		if g < s.Held {
			return "", plainError(fmt.Sprintf("Size %s holds %d pieces for orders but only %d are good; that choice is made on the Batches page.", name, s.Held, g))
		}
		lines = append(lines, fmt.Sprintf("%s %d", name, g))
		total += g
		held += s.Held
	}
	if len(good) > 0 {
		return "", plainError("A variant_id is not a size of this batch; read get_batches for its sizes.")
	}
	return fmt.Sprintf("Record %d good pieces of %s: %s. %d stay with their orders and %d go into stock, which shoppers see at once.",
		total, b.name(), andList(lines), held, total-held), nil
}

var dispatchBatchCard = batchCard(Card{
	Name: "dispatch_batch", Title: "Mark a batch dispatched", Kind: Confirm,
	Does:    "Marks every piece of a batch dispatched, once every order holding one has left.",
	When:    "Read get_batches first.",
	Returns: "the dispatched batch.",
	Screen:  "Batches, open the batch, Dispatched.",
}, batchStep{action: catalog.BatchActDispatch, path: "dispatch", words: func(b batchHead, _ map[string]any) (string, error) {
	return fmt.Sprintf("Mark %s dispatched: all %d pieces held for orders have left.", b.name(), b.Held), nil
}}, nil)

var getDeliveryCard = Card{
	Name: "get_delivery", Title: "Read delivery settings", Part: "Stock", Kind: Read, Perm: auth.PermOrdersView,
	Does:    "Reads the delivery settings: the working days a Ready to ship piece takes to leave, the days on the road, the couriers, and the saved versions.",
	When:    "Read it before update_delivery.",
	Returns: "the settings and their history.",
	Screen:  "Settings, Delivery.",
	Input:   object(nil, map[string]any{}),
	Covers:  []string{"GET /delivery"},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		return s.get(ctx, "/delivery", nil)
	},
}

var updateDeliveryCard = Card{
	Name: "update_delivery", Title: "Change delivery settings", Part: "Stock", Kind: Confirm, Perm: auth.PermDeliveryManage,
	Does:    "Changes the delivery settings as a new version: ready days, the courier's working days, road days or the couriers. What is not sent stays.",
	When:    "Send couriers as the whole list, each a name and an https tracking address with {number} where the tracking number goes, or none.",
	Returns: "the saved settings.",
	Rules:   "Shoppers see the new delivery window at checkout and the new arrival dates on the product page at once; paid orders keep their own dates.",
	Screen:  "Settings, Delivery.",
	Input: object(nil, map[string]any{
		"ready_min_days":   map[string]any{"type": "integer", "minimum": 1, "maximum": 30, "description": "Fewest working days before a piece leaves."},
		"ready_max_days":   map[string]any{"type": "integer", "minimum": 1, "maximum": 30, "description": "Most working days before a piece leaves."},
		"courier_min_days": map[string]any{"type": "integer", "minimum": 1, "maximum": 30, "description": "Fewest working days the courier takes once a piece leaves."},
		"courier_max_days": map[string]any{"type": "integer", "minimum": 1, "maximum": 30, "description": "Most working days the courier takes once a piece leaves."},
		"road_days":        map[string]any{"type": "integer", "minimum": 3, "maximum": 30, "description": "Days on the road."},
		"couriers": map[string]any{"type": "array", "minItems": 1, "maxItems": 20, "items": object([]string{"name"}, map[string]any{
			"name":      text("The courier's name.", 40),
			"track_url": text("An https tracking address with {number}, or empty for none; left out, a courier already saved keeps its own.", 300),
		}), "description": "Every courier, the whole list."},
	}),
	Covers: []string{"GET /delivery", "PUT /delivery"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		body, err := deliveryBody(ctx, s, args)
		if err != nil {
			return "", err
		}
		var names []string
		for _, c := range body["couriers"].([]any) {
			names = append(names, argString(c.(map[string]any), "name"))
		}
		return fmt.Sprintf("Save delivery settings: ready in %v to %v working days, the courier %v to %v working days, %v days on the road, couriers %s. Shoppers see the new window and arrival dates at once; paid orders keep their dates.",
			body["ready_min_days"], body["ready_max_days"], body["courier_min_days"], body["courier_max_days"], body["road_days"], andList(names)), nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		body, err := deliveryBody(ctx, s, args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPut, "/delivery", nil, body)
	},
}

// deliveryBody is the delivery form: what the call sends, the rest kept from the saved settings.
func deliveryBody(ctx context.Context, s *Server, args map[string]any) (map[string]any, error) {
	raw, err := s.get(ctx, "/delivery", nil)
	if err != nil {
		return nil, err
	}
	var now struct {
		ReadyMinDays int `json:"ready_min_days"`
		ReadyMaxDays int `json:"ready_max_days"`
		RoadDays     int `json:"road_days"`
		CourierMin   int `json:"courier_min_days"`
		CourierMax   int `json:"courier_max_days"`
		Couriers     []struct {
			Name     string `json:"name"`
			TrackURL string `json:"track_url"`
		} `json:"couriers"`
	}
	if err := json.Unmarshal(raw, &now); err != nil {
		return nil, err
	}
	couriers := make([]any, 0, len(now.Couriers))
	for _, c := range now.Couriers {
		couriers = append(couriers, map[string]any{"name": c.Name, "track_url": c.TrackURL})
	}
	body := map[string]any{"ready_min_days": now.ReadyMinDays, "ready_max_days": now.ReadyMaxDays, "road_days": now.RoadDays,
		"courier_min_days": now.CourierMin, "courier_max_days": now.CourierMax, "couriers": couriers}
	for _, k := range []string{"ready_min_days", "ready_max_days", "road_days", "courier_min_days", "courier_max_days"} {
		if n, ok := intArg(args, k); ok {
			body[k] = n
		}
	}
	if list, ok := args["couriers"].([]any); ok {
		if len(list) == 0 {
			return nil, plainError("Keep at least one courier.")
		}
		saved := map[string]string{}
		for _, c := range now.Couriers {
			saved[strings.ToLower(c.Name)] = c.TrackURL
		}
		out := make([]any, 0, len(list))
		for _, c := range list {
			m, _ := c.(map[string]any)
			track, sent := m["track_url"]
			trackURL := argString(m, "track_url")
			if !sent || track == nil {
				trackURL = saved[strings.ToLower(argString(m, "name"))] // a courier kept by name keeps its tracking address
			}
			out = append(out, map[string]any{"name": argString(m, "name"), "track_url": trackURL})
		}
		body["couriers"] = out
	}
	// The save's own check, so nothing the person says yes to is refused after.
	if raw, err = json.Marshal(body); err != nil {
		return nil, err
	}
	var in delivery.Input
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, err
	}
	if _, bad := in.Clean(); len(bad) > 0 {
		return nil, refused("These settings would be refused.", bad)
	}
	return body, nil
}
