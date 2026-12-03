package search

import (
	"context"
	"strconv"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Sources is every kind of record the search bar finds, in the order the screen shows them. A new kind (expenses,
// codes, vendors) is one entry here with its permission and one query in db/queries/search.sql; nothing else changes.
func Sources() []Source {
	return []Source{
		{Kind: "products", Label: "Products", Permission: auth.PermCatalogView, Find: findProducts},
		{Kind: "orders", Label: "Orders", Permission: auth.PermOrdersView, Find: findOrders},
		{Kind: "people", Label: "People", Permission: auth.PermPeopleView, Find: findPeople},
	}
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
	out := make([]Hit, 0, len(ps)+len(sizes))
	at := map[string]int{}
	for _, p := range ps {
		at[p.ID] = len(out)
		out = append(out, Hit{ID: p.ID, Title: p.Name, Subtitle: productLine(p.Status, p.SellState), Href: "/products/" + p.ID, Children: []Hit{}})
	}
	// A size found by its code puts its product first: a barcode or SKU means the person knows exactly what they want.
	var byCode []Hit
	for _, v := range sizes {
		child := Hit{ID: v.ID, Title: sizeName(v.Size, v.Colour), Subtitle: sizeLine(v.Sku, v.Barcode, v.StockOnHand), Href: "/products/" + v.ProductID + "#variants"}
		if i, ok := at[v.ProductID]; ok {
			out[i].Children = append(out[i].Children, child)
			continue
		}
		at[v.ProductID] = -1 - len(byCode)
		byCode = append(byCode, Hit{ID: v.ProductID, Title: v.ProductName, Subtitle: "Found by its code", Href: "/products/" + v.ProductID, Children: []Hit{child}})
	}
	for i := range byCode {
		for _, v := range sizes {
			if v.ProductID == byCode[i].ID && v.ID != byCode[i].Children[0].ID {
				byCode[i].Children = append(byCode[i].Children, Hit{ID: v.ID, Title: sizeName(v.Size, v.Colour), Subtitle: sizeLine(v.Sku, v.Barcode, v.StockOnHand), Href: "/products/" + v.ProductID + "#variants"})
			}
		}
	}
	out = append(byCode, out...)
	if len(out) > int(a.Limit) {
		out = out[:a.Limit]
	}
	return out, nil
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
		out = append(out, Hit{ID: o.ID, Title: val(o.Number), Subtitle: strings.Join(line, " · "), Href: "/orders/" + o.ID, Children: []Hit{}})
	}
	return out, nil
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
		out = append(out, Hit{ID: p.ID, Title: title, Subtitle: p.Email, Href: "/people/" + p.ID, Children: []Hit{}})
	}
	return out, nil
}

func val(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

