package search

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/campaigns"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/expenses"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Sources is every kind of record the search bar finds, in the order the screen shows them. A new kind (expenses,
// codes, vendors) is one entry here with its permission and one query in db/queries/search.sql; nothing else changes.
func Sources() []Source {
	return []Source{
		{Kind: "products", Label: "Products", Permission: auth.PermCatalogView, Find: findProducts},
		{Kind: "orders", Label: "Orders", Permission: auth.PermOrdersView, Find: findOrders},
		// Returns and exchanges (5b6): every role that sees orders; the shopper only with contact, like orders.
		{Kind: "returns", Label: "Returns", Permission: auth.PermOrdersView, Find: findReturns},
		// Reviews (8e): every role reads the Reviews page, the buyer by first name only, as there.
		{Kind: "reviews", Label: "Reviews", Permission: auth.PermCatalogView, Find: findReviews},
		{Kind: "people", Label: "People", Permission: auth.PermPeopleView, Find: findPeople},
		{Kind: "invoices", Label: "Invoices", Permission: auth.PermInvoicesView, Find: findInvoices},
		{Kind: "size_charts", Label: "Size charts", Permission: auth.PermCatalogView, Find: findSizeCharts},
		// Redeem codes and creators (Phase 7e): Discounts opens for every role, read only for those that cannot change codes.
		{Kind: "codes", Label: "Redeem codes", Permission: auth.PermCatalogView, Find: findCodes},
		{Kind: "share_links", Label: "Share links", Permission: auth.PermCatalogView, Find: findShareLinks},
		{Kind: "creators", Label: "Creators", Permission: auth.PermCatalogView, Find: findCreators},
		// Expenses (Phase 9b): owners, admins, finance and every partner.
		{Kind: "expenses", Label: "Expenses", Permission: auth.PermExpensesView, Find: findExpenses},
		{Kind: "vendors", Label: "Vendors", Permission: auth.PermVendorsView, Find: findVendors},
		// Purchase orders (Phase 12a): owners, admins, finance and operations; no amounts in the row.
		{Kind: "purchase_orders", Label: "Purchase orders", Permission: auth.PermPurchasesView, Find: findPurchaseOrders},
		{Kind: "board_cards", Label: "Board", Permission: auth.PermBoardView, Find: findBoardCards},
		{Kind: "campaigns", Label: "Campaigns", Permission: auth.PermCampaignsView, Find: findCampaigns},
	}
}

// findInvoices answers invoices by number, reference or buyer (Phase 3): scanning the barcode printed on an invoice
// types its number into the search bar and lands here.
func findInvoices(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchInvoices(ctx, dbq.SearchInvoicesParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		title := r.Number
		if title == "" {
			title = "Draft invoice"
		}
		line := []string{invoiceStatus(r.Status)}
		if r.BuyerName != "" {
			line = append(line, r.BuyerName)
		}
		line = append(line, catalog.FormatRupees(r.TotalPaise))
		out = append(out, Hit{ID: r.ID, Title: title, Subtitle: strings.Join(line, " · "), Href: "/invoices/" + r.ID, Children: []Hit{}})
	}
	return out, nil
}

// findSizeCharts answers size charts by name (Phase 4), each opening the Size charts screen.
func findSizeCharts(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchSizeCharts(ctx, dbq.SearchSizeChartsParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		used := "Not linked to a product yet"
		switch {
		case r.Products == 1:
			used = "Linked to 1 product"
		case r.Products > 1:
			used = "Linked to " + strconv.Itoa(int(r.Products)) + " products"
		}
		out = append(out, Hit{ID: r.ID, Title: r.Name, Subtitle: used, Href: "/size-charts", Children: []Hit{}})
	}
	return out, nil
}

func invoiceStatus(s string) string {
	switch s {
	case "issued":
		return "Issued"
	case "cancelled":
		return "Cancelled"
	}
	return "Draft"
}

// findProducts answers products by name, and products whose sizes matched by SKU or barcode, with those sizes nested
// under them.
func findProducts(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	ps, err := q.SearchProducts(ctx, dbq.SearchProductsParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	sizes, err := q.SearchSizes(ctx, dbq.SearchSizesParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit * 2})
	if err != nil {
		return nil, err
	}
	return mergeProducts(ps, sizes, a.Q, int(a.Limit)), nil
}

// mergeProducts puts each matched size under its product. A product found only through a size's code comes first
// when that code is exactly what was typed (a scanned barcode, a full SKU: the person knows what they want), and after
// the products found by name otherwise, so a few letters shared with many SKUs never push the named product out.
func mergeProducts(ps []dbq.SearchProductsRow, sizes []dbq.SearchSizesRow, q string, limit int) []Hit {
	named := make([]Hit, 0, len(ps))
	at := map[string]int{}
	for _, p := range ps {
		at[p.ID] = len(named)
		named = append(named, Hit{ID: p.ID, Title: p.Name, Subtitle: productLine(p.Status, p.SellState), Href: "/products/" + p.ID, Children: []Hit{}})
	}
	var exact, partial []Hit
	byCode := map[string]*[]Hit{}
	where := map[string]int{}
	for _, v := range sizes {
		child := Hit{ID: v.ID, Title: sizeName(v.Size, v.Colour), Subtitle: sizeLine(v.Sku, v.Barcode, v.StockOnHand), Href: "/products/" + v.ProductID + "#variants", Children: []Hit{}}
		if i, ok := at[v.ProductID]; ok {
			named[i].Children = append(named[i].Children, child)
			continue
		}
		if list, ok := byCode[v.ProductID]; ok {
			(*list)[where[v.ProductID]].Children = append((*list)[where[v.ProductID]].Children, child)
			continue
		}
		list := &partial
		if v.Barcode == q || strings.EqualFold(v.Sku, q) {
			list = &exact
		}
		byCode[v.ProductID], where[v.ProductID] = list, len(*list)
		*list = append(*list, Hit{ID: v.ProductID, Title: v.ProductName, Subtitle: "Found by its code", Href: "/products/" + v.ProductID, Children: []Hit{child}})
	}
	out := append(append(exact, named...), partial...)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func productLine(status, sell string) string {
	switch {
	case status == "draft":
		return "Draft"
	case status == "archived":
		return "Archived"
	case sell == catalog.SellPreorder:
		return "Live · Pre-order"
	case sell == "notify":
		return "Live · Notify me"
	default:
		return "Live"
	}
}

func sizeName(size, colour string) string {
	if n := strings.TrimSpace(strings.Join([]string{size, colour}, " ")); n != "" {
		return n
	}
	return "One size"
}

func sizeLine(sku, barcode string, stock int32) string {
	parts := []string{sku}
	if barcode != "" {
		parts = append(parts, barcode)
	}
	parts = append(parts, strconv.Itoa(int(stock))+" in stock")
	return strings.Join(parts, " · ")
}

func findOrders(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchOrders(ctx, dbq.SearchOrdersParams{Q: a.Q, Pattern: a.Pattern, Contact: auth.Can(a.Role, auth.PermOrdersViewContact), Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, o := range rows {
		line := []string{orders.StatusText(val(o.Status))}
		if o.Shopper != "" {
			line = append(line, o.Shopper)
		}
		if o.TotalPaise != nil {
			line = append(line, catalog.FormatRupees(*o.TotalPaise))
		}
		out = append(out, Hit{ID: o.ID, Title: val(o.Number), Subtitle: strings.Join(line, " · "), Href: "/orders?open=" + o.ID, Children: []Hit{}})
	}
	return out, nil
}

// findReturns answers returns and exchanges (5b6) by their number, the order's number or a piece, each opening its
// order, where the request is.
func findReturns(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchReturns(ctx, dbq.SearchReturnsParams{Q: a.Q, Pattern: a.Pattern, Contact: auth.Can(a.Role, auth.PermOrdersViewContact), Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		line := []string{returnState(val(r.State), r.Exchange), r.OrderNumber}
		if r.Shopper != "" {
			line = append(line, r.Shopper)
		}
		if r.Pieces != "" {
			line = append(line, r.Pieces)
		}
		out = append(out, Hit{ID: r.ID, Title: val(r.Number), Subtitle: strings.Join(line, " · "), Href: "/orders?open=" + r.OrderID, Children: []Hit{}})
	}
	return out, nil
}

// returnState is where a request stands in a few words, as the Orders list says it.
func returnState(state string, exchange bool) string {
	what := "return"
	if exchange {
		what = "exchange"
	}
	switch state {
	case "asked":
		return "Asked to " + what
	case "approved":
		return strings.ToUpper(what[:1]) + what[1:] + " approved"
	case "pickup_booked":
		return "Pickup booked"
	case "on_its_way":
		return "On its way back"
	case "arrived":
		return "Back with us"
	case "refused":
		return "Not accepted"
	case "called_off":
		return "Called off by the shopper"
	}
	return "Settled"
}

// findReviews answers reviews (8e) by piece, buyer's first name, words or order number, each opening the Reviews page
// on its order, where the review and its answers are.
func findReviews(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchReviews(ctx, dbq.SearchReviewsParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		line := reviewLine(r.Stars, val(r.State), r.OrderNumber, r.FirstName, r.WentBack)
		href := "/reviews?tab=all&order=" + r.OrderID
		if r.OrderID == "" { // written from the piece's page without buying it
			href = "/reviews?tab=all&product=" + r.ProductID
		}
		out = append(out, Hit{ID: r.ID, Title: r.ProductName, Subtitle: line, Href: href, Children: []Hit{}})
	}
	return out, nil
}

// reviewLine is a review in one line: its stars, where it stands (a piece that went back is never shown, whatever was
// chosen), the order and the buyer. Never its words: the search
// row also reaches connected apps, where a buyer's words travel only as outside_words (get_reviews).
func reviewLine(stars int32, state, order, first string, wentBack bool) string {
	line := []string{fmt.Sprintf("%d stars", stars)}
	if stars == 1 {
		line[0] = "1 star"
	}
	switch {
	case wentBack:
		line = append(line, "Not shown, the piece went back")
	case state == "waiting":
		line = append(line, "Waiting")
	case state == "shown":
		line = append(line, "Shown on the store")
	default:
		line = append(line, "Hidden")
	}
	if order != "" {
		line = append(line, order)
	} else {
		line = append(line, "Not a buyer")
	}
	if first != "" {
		line = append(line, first)
	}
	return strings.Join(line, " · ")
}

func findPeople(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchPeople(ctx, dbq.SearchPeopleParams{Q: a.Q, Pattern: a.Pattern, Digits: a.Digits, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, p := range rows {
		title := p.Name
		if title == "" {
			title = "Name not given"
		}
		out = append(out, Hit{ID: p.ID, Title: title, Subtitle: p.Email, Href: "/people?open=" + p.ID, Children: []Hit{}})
	}
	return out, nil
}

func val(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// findShareLinks answers share links by name (Phase 17a), each opening on Share links.
func findShareLinks(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchShareLinks(ctx, dbq.SearchShareLinksParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		shares := "The lookbook"
		if r.Kind == "collection" {
			shares = r.CollectionName
		}
		state := "Live"
		switch {
		case !r.Active:
			state = "Switched off"
		case !r.Live:
			state = "Ended"
		}
		out = append(out, Hit{ID: r.ID, Title: r.Name, Subtitle: shares + " · " + state, Href: "/share-links?link=" + r.ID, Children: []Hit{}})
	}
	return out, nil
}

// findCodes answers redeem codes by the code, each opening on Discounts.
func findCodes(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchDiscountCodes(ctx, dbq.SearchDiscountCodesParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		line := []string{codeGives(r.Kind, r.AppliesTo, int64(r.Value))}
		if r.BatchSize > 0 {
			line = append(line, "A batch of "+strconv.Itoa(int(r.BatchSize))+" codes")
		}
		if r.Creator != "" {
			line = append(line, r.Creator+"'s")
		}
		if !r.Active {
			line = append(line, "Switched off")
		}
		out = append(out, Hit{ID: r.ID, Title: r.Code, Subtitle: strings.Join(line, " · "), Href: "/discounts?code=" + r.ID, Children: []Hit{}})
	}
	return out, nil
}

// codeGives is what a code takes off, as Discounts says it: "10% off", "₹200 off", or for a saving on each product
// (whose own kind and value are only its first product's) "Its own saving on each product".
func codeGives(kind, appliesTo string, value int64) string {
	if appliesTo == "each" {
		return "Its own saving on each product"
	}
	if kind == "percent" {
		return strconv.FormatInt(value/100, 10) + "% off"
	}
	return catalog.FormatRupees(value) + " off"
}

// findCreators answers the people codes are made for, each opening Discounts on their codes.
func findCreators(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchCreators(ctx, dbq.SearchCreatorsParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		codes := "1 code"
		if r.Codes != 1 {
			codes = strconv.Itoa(int(r.Codes)) + " codes"
		}
		out = append(out, Hit{ID: "creator-" + strings.ToLower(r.Name), Title: r.Name, Subtitle: codes,
			Href: "/discounts?view=creators&creator=" + url.QueryEscape(r.Name), Children: []Hit{}})
	}
	return out, nil
}

// findExpenses answers expenses by vendor, bill number or amount, each opening on Expenses.
func findExpenses(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchExpenses(ctx, dbq.SearchExpensesParams{Q: a.Q, Pattern: a.Pattern, Amount: expenses.AmountOf(a.Q), Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		when := ""
		if r.ExpenseDate.Valid {
			when = r.ExpenseDate.Time.Format("2 Jan 2006")
		}
		line := strings.Join([]string{catalog.FormatRupees(r.TotalPaise), when, r.CategoryName}, " · ")
		out = append(out, Hit{ID: r.ID, Title: r.VendorName, Subtitle: line, Href: "/expenses?expense=" + r.ID, Children: []Hit{}})
	}
	return out, nil
}

// findVendors answers vendors (Phase 11a) by name, GSTIN or what they make, each opening on Vendors.
func findVendors(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchVendors(ctx, dbq.SearchVendorsParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		line := []string{}
		if r.Makes != "" {
			line = append(line, r.Makes)
		}
		if r.Gstin != "" {
			line = append(line, r.Gstin)
		}
		if !r.Active {
			line = append(line, "Switched off")
		}
		out = append(out, Hit{ID: r.ID, Title: r.Name, Subtitle: strings.Join(line, " · "), Href: "/vendors?vendor=" + r.ID, Children: []Hit{}})
	}
	return out, nil
}

// findPurchaseOrders answers purchase orders (Phase 12a) by number, vendor or the batch's product, opening on the PO.
func findPurchaseOrders(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchPurchaseOrders(ctx, dbq.SearchPurchaseOrdersParams{Q: a.Q, Pattern: a.Pattern, Digits: a.Digits, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		line := []string{r.VendorName, purchaseState[r.State], fmt.Sprintf("%d pieces", r.Pieces)}
		if r.BatchProduct != "" {
			line = append(line, r.BatchProduct+", "+catalog.BatchLabel(int(r.BatchNumber)))
		}
		out = append(out, Hit{ID: r.ID, Title: fmt.Sprintf("PO-%04d", r.Number), Subtitle: strings.Join(line, " · "), Href: "/purchase-orders?po=" + r.ID, Children: []Hit{}})
	}
	return out, nil
}

// findBoardCards finds team board cards (12e) by what or the note, opening the board on the card.
func findBoardCards(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchBoardCards(ctx, dbq.SearchBoardCardsParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		line := []string{boardLane[r.Lane]}
		if r.ForName != "" {
			line = append(line, "for "+r.ForName)
		}
		out = append(out, Hit{ID: r.ID, Title: r.Title, Subtitle: strings.Join(line, " · "), Href: "/board?card=" + r.ID, Children: []Hit{}})
	}
	return out, nil
}

var boardLane = map[string]string{"todo": "To do", "doing": "Doing", "done": "Done"}

var purchaseState = map[string]string{"draft": "Draft", "ordered": "Ordered", "received": "Received", "closed_short": "Closed short", "cancelled": "Cancelled"}

// findCampaigns finds campaigns (15h) by title or code, with their state and days, opening the campaign's page.
func findCampaigns(ctx context.Context, q *dbq.Queries, a Ask) ([]Hit, error) {
	rows, err := q.SearchCampaigns(ctx, dbq.SearchCampaignsParams{Q: a.Q, Pattern: a.Pattern, Lim: a.Limit})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]Hit, 0, len(rows))
	for _, r := range rows {
		line := []string{campaignState[campaigns.StateOf(r.StartsOn, r.EndsOn, r.HasScheduled, now)]}
		switch {
		case r.StartsOn.Valid && r.EndsOn.Valid:
			line = append(line, r.StartsOn.Time.Format("2 Jan 2006")+" to "+r.EndsOn.Time.Format("2 Jan 2006"))
		case r.StartsOn.Valid:
			line = append(line, "from "+r.StartsOn.Time.Format("2 Jan 2006"))
		}
		line = append(line, r.Code)
		out = append(out, Hit{ID: r.ID, Title: r.Title, Subtitle: strings.Join(line, " · "), Href: "/campaigns/" + r.ID, Children: []Hit{}})
	}
	return out, nil
}

var campaignState = map[string]string{campaigns.StateDraft: "Draft", campaigns.StateScheduled: "Scheduled", campaigns.StateLive: "Live", campaigns.StateEnded: "Ended"}
