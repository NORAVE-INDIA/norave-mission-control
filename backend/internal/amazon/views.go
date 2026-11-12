package amazon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// CheckView is one check, a line of the check log.
type CheckView struct {
	ID            string    `json:"id"`
	Source        string    `json:"source"`
	FileName      *string   `json:"file_name"`
	Status        string    `json:"status"`
	Listings      int       `json:"listings"`
	Products      int       `json:"products"`
	Differing     int       `json:"differing"`
	Error         *string   `json:"error"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
}

func checkView(c dbq.CatalogAmazonCheck) CheckView {
	return CheckView{ID: c.ID, Source: c.Source, FileName: c.FileName, Status: c.Status, Listings: int(c.Listings), Products: int(c.Products),
		Differing: int(c.Differing), Error: c.Error, CreatedByName: c.CreatedByName, CreatedAt: c.CreatedAt}
}

// Summary is the top of the Amazon page.
type Summary struct {
	Connected bool `json:"connected"`
	// Stale is true when connected and Amazon was not read in the last 6 hours: the page then runs a check
	// for someone allowed to.
	Stale       bool       `json:"stale"`
	Last        *CheckView `json:"last_check"`
	Products    int        `json:"products"`
	Differs     int        `json:"differs"`
	Match       int        `json:"match"`
	NotOnAmazon int        `json:"not_on_amazon"`
}

// Label is a field key with the words people read.
type Label struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// ProductRow is one product in the list of the latest check.
type ProductRow struct {
	ProductID      string  `json:"product_id"`
	Name           string  `json:"name"`
	ASIN           *string `json:"asin"`
	State          State   `json:"state"`
	Sizes          int     `json:"sizes"`
	DifferingSizes int     `json:"differing_sizes"`
	MissingSizes   int     `json:"missing_sizes"`
	Differences    []Label `json:"differences"`
}

// Line is one field of one size, store and Amazon side by side. A nil side means that side did not say.
type Line struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Counts  bool    `json:"counts"`
	Store   *string `json:"store"`
	Amazon  *string `json:"amazon"`
	Differs bool    `json:"differs"`
}

// SizeView is one size of a product in a check.
type SizeView struct {
	VariantID *string `json:"variant_id"`
	SKU       string  `json:"sku"`
	// AmazonSKU is the size's Amazon SKU setting now ("" uses ours); it may differ from the one this check used.
	AmazonSKU string `json:"amazon_sku"`
	SizeLabel string `json:"size_label"`
	State     State  `json:"state"`
	Lines     []Line `json:"lines"`
}

// HistoryRow is one check of a product, like a line of git log.
type HistoryRow struct {
	CheckID        string    `json:"check_id"`
	Source         string    `json:"source"`
	FileName       *string   `json:"file_name"`
	CreatedByName  string    `json:"created_by_name"`
	CreatedAt      time.Time `json:"created_at"`
	Sizes          int       `json:"sizes"`
	DifferingSizes int       `json:"differing_sizes"`
	MissingSizes   int       `json:"missing_sizes"`
}

// ProductView is a product in one check with its history.
type ProductView struct {
	ProductID string       `json:"product_id"`
	Name      string       `json:"name"`
	Check     CheckView    `json:"check"`
	Sizes     []SizeView   `json:"sizes"`
	History   []HistoryRow `json:"history"`
}

func notFound(what string) error {
	return problem(http.StatusNotFound, "NOT_FOUND", fmt.Sprintf("That %s was not found.", what))
}

// latest is the newest finished check, or nil when there is none yet.
func (s *Service) latest(ctx context.Context) (*dbq.CatalogAmazonCheck, error) {
	c, err := s.q.LatestAmazonCheck(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no check yet is a normal answer
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// productRows groups the sizes of a check into products, in name order.
func (s *Service) productRows(ctx context.Context, checkID string) ([]ProductRow, error) {
	rows, err := s.q.ListAmazonCheckItems(ctx, checkID)
	if err != nil {
		return nil, err
	}
	out := []ProductRow{}
	at := map[string]int{}
	seenDiff := map[string]map[string]bool{}
	for _, r := range rows {
		i, ok := at[r.ProductID]
		if !ok {
			i = len(out)
			at[r.ProductID] = i
			out = append(out, ProductRow{ProductID: r.ProductID, Name: r.ProductName, ASIN: r.AmazonAsin, Differences: []Label{}})
			seenDiff[r.ProductID] = map[string]bool{}
		}
		p := &out[i]
		p.Sizes++
		switch State(r.State) {
		case Differs:
			p.DifferingSizes++
		case NotOnAmazon:
			p.MissingSizes++
		}
		for _, k := range r.Differences {
			if f, ok := FieldByKey(k); ok && !seenDiff[r.ProductID][k] {
				seenDiff[r.ProductID][k] = true
				p.Differences = append(p.Differences, Label{Key: k, Label: f.Label})
			}
		}
	}
	for i := range out {
		p := &out[i]
		switch {
		case p.MissingSizes == p.Sizes:
			p.State = NotOnAmazon
		case p.DifferingSizes > 0 || p.MissingSizes > 0:
			p.State = Differs
		default:
			p.State = Match
		}
	}
	return out, nil
}

// Summary reads the top of the page from the latest check.
func (s *Service) Summary(ctx context.Context) (Summary, error) {
	out := Summary{Connected: s.Connected(ctx)}
	if out.Connected {
		at, err := s.q.LastAmazonAPICheckAt(ctx)
		if err != nil {
			return out, err
		}
		out.Stale = s.now().Sub(at) > StaleAfter
	}
	c, err := s.latest(ctx)
	if err != nil || c == nil {
		return out, err
	}
	v := checkView(*c)
	out.Last = &v
	rows, err := s.productRows(ctx, c.ID)
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out.Products++
		switch r.State {
		case Differs:
			out.Differs++
		case Match:
			out.Match++
		case NotOnAmazon:
			out.NotOnAmazon++
		}
	}
	return out, nil
}

// Products lists the latest check's products with this state ("" for all), one page.
func (s *Service) Products(ctx context.Context, state string, page, size int) ([]ProductRow, int, error) {
	c, err := s.latest(ctx)
	if err != nil || c == nil {
		return []ProductRow{}, 0, err
	}
	rows, err := s.productRows(ctx, c.ID)
	if err != nil {
		return nil, 0, err
	}
	kept := rows[:0:0]
	for _, r := range rows {
		if state == "" || string(r.State) == state {
			kept = append(kept, r)
		}
	}
	from := min((page-1)*size, len(kept))
	return kept[from:min(from+size, len(kept))], len(kept), nil
}

// Product is one product in a check (the latest when checkID is ""), with every size side by side.
func (s *Service) Product(ctx context.Context, productID, checkID string) (ProductView, error) {
	var c dbq.CatalogAmazonCheck
	if checkID == "" {
		last, err := s.latest(ctx)
		if err != nil {
			return ProductView{}, err
		}
		if last == nil {
			return ProductView{}, notFound("check")
		}
		c = *last
	} else {
		var err error
		if c, err = s.q.GetAmazonCheck(ctx, checkID); errors.Is(err, pgx.ErrNoRows) {
			return ProductView{}, notFound("check")
		} else if err != nil {
			return ProductView{}, err
		}
	}
	items, err := s.q.ProductAmazonCheckItems(ctx, dbq.ProductAmazonCheckItemsParams{CheckID: c.ID, ProductID: productID})
	if err != nil {
		return ProductView{}, err
	}
	if len(items) == 0 {
		return ProductView{}, notFound("product")
	}
	skus, err := s.q.ProductAmazonSKUs(ctx, productID)
	if err != nil {
		return ProductView{}, err
	}
	setting := map[string]string{}
	for _, k := range skus {
		setting[k.ID] = k.AmazonSku
	}
	out := ProductView{ProductID: productID, Check: checkView(c), Sizes: []SizeView{}, History: []HistoryRow{}}
	for _, it := range items {
		sv, name, err := sizeView(it)
		if err != nil {
			return ProductView{}, err
		}
		if it.VariantID != nil {
			sv.AmazonSKU = setting[*it.VariantID]
		}
		if out.Name == "" {
			out.Name = name
		}
		out.Sizes = append(out.Sizes, sv)
	}
	hist, err := s.q.ProductAmazonHistory(ctx, productID)
	if err != nil {
		return ProductView{}, err
	}
	for _, h := range hist {
		out.History = append(out.History, HistoryRow{CheckID: h.ID, Source: h.Source, FileName: h.FileName, CreatedByName: h.CreatedByName,
			CreatedAt: h.CreatedAt, Sizes: int(h.Sizes), DifferingSizes: int(h.DifferingSizes), MissingSizes: int(h.MissingSizes)})
	}
	return out, nil
}

// sizeView lays one stored size out with the field table. The difference decision is the one made at the check.
func sizeView(it dbq.CatalogAmazonCheckItem) (SizeView, string, error) {
	var store Snapshot
	if err := json.Unmarshal(it.Store, &store); err != nil {
		return SizeView{}, "", fmt.Errorf("read stored size %s: %w", it.Sku, err)
	}
	var amz *Snapshot
	if len(it.Amazon) > 0 {
		amz = &Snapshot{}
		if err := json.Unmarshal(it.Amazon, amz); err != nil {
			return SizeView{}, "", fmt.Errorf("read stored listing %s: %w", it.Sku, err)
		}
	}
	differs := map[string]bool{}
	for _, k := range it.Differences {
		differs[k] = true
	}
	sv := SizeView{VariantID: it.VariantID, SKU: it.Sku, SizeLabel: it.SizeLabel, State: State(it.State), Lines: []Line{}}
	for _, f := range Fields {
		line := Line{Key: f.Key, Label: f.Label, Counts: f.Counts, Differs: differs[f.Key]}
		if v, ok := f.Show(store); ok {
			line.Store = &v
		}
		if amz != nil {
			if v, ok := f.Show(*amz); ok {
				line.Amazon = &v
			}
		}
		if line.Store != nil || line.Amazon != nil {
			sv.Lines = append(sv.Lines, line)
		}
	}
	name := ""
	if store.Title != nil {
		name = *store.Title
	}
	return sv, name, nil
}

// Checks is the check log, newest first.
func (s *Service) Checks(ctx context.Context, page, size int) ([]CheckView, int, error) {
	rows, err := s.q.ListAmazonChecks(ctx, dbq.ListAmazonChecksParams{PageSize: int32(size), PageOffset: int32((page - 1) * size)}) //nolint:gosec // bounded by the handler
	if err != nil {
		return nil, 0, err
	}
	total, err := s.q.CountAmazonChecks(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]CheckView, 0, len(rows))
	for _, r := range rows {
		out = append(out, checkView(r))
	}
	return out, int(total), nil
}
