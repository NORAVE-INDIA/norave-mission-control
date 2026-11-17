package amazon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Keep is how long checks are kept.
const Keep = 90 * 24 * time.Hour

// StaleAfter is how old the last API read may get before the Amazon page reads Amazon again.
const StaleAfter = 6 * time.Hour

// Lister reads Amazon listings by SKU. *Client is the real one; tests use a fake.
type Lister interface {
	Listings(ctx context.Context, skus []string) (map[string]Listing, error)
}

// Actor is the person (or the worker) behind a check.
type Actor struct{ ID, Name string }

// Service runs checks and reads their results.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
	// Creds reads the saved Amazon keys; nil or incomplete means not connected.
	Creds func(ctx context.Context) (Credentials, error)
	// NewLister makes the API reader for the keys. Tests point it at a fake Amazon.
	NewLister func(Credentials) Lister
}

// NewService builds the service. A nil now (the running app passes none) uses time.Now.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now, NewLister: func(c Credentials) Lister { return NewClient(c) }}
}

func problem(status int, code, msg string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg}
}

// credentials returns the saved keys and whether all four are there.
func (s *Service) credentials(ctx context.Context) (Credentials, bool) {
	if s.Creds == nil {
		return Credentials{}, false
	}
	c, err := s.Creds(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Amazon keys could not be read from the Vault", "error", err)
		return Credentials{}, false
	}
	return c, c.Complete()
}

// Connected reports whether all four Amazon keys are saved.
func (s *Service) Connected(ctx context.Context) bool {
	_, ok := s.credentials(ctx)
	return ok
}

// CheckReport compares the store with an uploaded listings report.
func (s *Service) CheckReport(ctx context.Context, actor Actor, fileName string, r io.Reader) (CheckView, error) {
	listings, err := ParseReport(r)
	var bad ErrReport
	if errors.As(err, &bad) {
		return CheckView{}, problem(http.StatusUnprocessableEntity, "BAD_REPORT", bad.Msg)
	}
	if err != nil {
		return CheckView{}, err
	}
	if len(listings) == 0 {
		return CheckView{}, problem(http.StatusUnprocessableEntity, "BAD_REPORT", "The file has no listings in it.")
	}
	return s.record(ctx, actor, "report", &fileName, listings, nil)
}

// CheckNow reads the store's sizes from Amazon through the API and compares them. A failure is kept in the
// history too, so a person sees why the last automatic check did not run.
func (s *Service) CheckNow(ctx context.Context, actor Actor) (CheckView, error) {
	creds, ok := s.credentials(ctx)
	if !ok {
		return CheckView{}, problem(http.StatusConflict, "AMAZON_NOT_CONNECTED", "Connect Amazon in Integrations first, or upload a listings report.")
	}
	sizes, err := s.q.AmazonStoreSizes(ctx)
	if err != nil {
		return CheckView{}, fmt.Errorf("read store sizes: %w", err)
	}
	seen, skus := map[string]bool{}, []string{}
	for _, z := range sizes {
		if k := LookupSKU(z); !seen[k] {
			seen[k] = true
			skus = append(skus, k)
		}
	}
	listings, err := s.NewLister(creds).Listings(ctx, skus)
	if err != nil {
		v, recErr := s.record(ctx, actor, "api", nil, nil, err)
		if recErr != nil {
			return CheckView{}, recErr
		}
		return v, problem(http.StatusBadGateway, "AMAZON_FAILED", publicMessage(err))
	}
	return s.record(ctx, actor, "api", nil, listings, nil)
}

// publicMessage is the sentence a person may see for a failed API check.
func publicMessage(err error) string {
	for _, known := range []error{ErrNotAuthorized, ErrRateLimited, ErrUnreachable} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "Amazon gave an answer we could not read. Try again later."
}

// record compares, then writes the check, its sizes and the audit row in one transaction.
func (s *Service) record(ctx context.Context, actor Actor, source string, fileName *string, listings map[string]Listing, failure error) (CheckView, error) {
	params := dbq.InsertAmazonCheckParams{Source: source, FileName: fileName, Status: "done", Listings: int32(len(listings)), CreatedByName: actor.Name} //nolint:gosec // a report holds at most 20000 rows
	if actor.ID != "" {
		params.CreatedBy = &actor.ID
	}
	var items []Item
	if failure != nil {
		msg := publicMessage(failure)
		params.Status, params.Error = "failed", &msg
	} else {
		sizes, err := s.q.AmazonStoreSizes(ctx)
		if err != nil {
			return CheckView{}, fmt.Errorf("read store sizes: %w", err)
		}
		items = Compare(sizes, listings, s.now())
		products, differing := tally(items)
		params.Products, params.Differing = int32(products), int32(differing) //nolint:gosec // bounded by the catalog
	}
	var row dbq.InsertAmazonCheckRow
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		var err error
		if row, err = q.InsertAmazonCheck(ctx, params); err != nil {
			return fmt.Errorf("insert check: %w", err)
		}
		for _, it := range items {
			if err := insertItem(ctx, q, row.ID, it); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionAmazonChecked,
			Entity: audit.EntityAmazonCheck, EntityID: row.ID, After: map[string]any{
				"source": source, "file_name": fileName, "status": params.Status, "listings": params.Listings,
				"products": params.Products, "differing": params.Differing}})
	})
	if err != nil {
		return CheckView{}, err
	}
	if failure != nil {
		slog.WarnContext(ctx, "Amazon check failed", "source", source, "error", failure)
	} else {
		slog.InfoContext(ctx, fmt.Sprintf("Amazon check done: %d of %d products differ", params.Differing, params.Products),
			"source", source, "listings", params.Listings)
	}
	return checkView(dbq.CatalogAmazonCheck{ID: row.ID, Source: source, FileName: fileName, Status: params.Status, Listings: params.Listings,
		Products: params.Products, Differing: params.Differing, Error: params.Error, CreatedByName: actor.Name, CreatedAt: row.CreatedAt}), nil
}

func insertItem(ctx context.Context, q *dbq.Queries, checkID string, it Item) error {
	store, err := json.Marshal(it.Store)
	if err != nil {
		return err
	}
	var amz []byte
	if it.Amazon != nil {
		if amz, err = json.Marshal(it.Amazon); err != nil {
			return err
		}
	}
	vid := it.VariantID
	if err := q.InsertAmazonCheckItem(ctx, dbq.InsertAmazonCheckItemParams{CheckID: checkID, ProductID: it.ProductID, VariantID: &vid,
		Sku: it.SKU, SizeLabel: it.SizeLabel, State: string(it.State), Store: store, Amazon: amz, Differences: it.Differences}); err != nil {
		return fmt.Errorf("insert check size %s: %w", it.SKU, err)
	}
	return nil
}

// tally counts products, and products with at least one size that differs or is missing on Amazon.
func tally(items []Item) (products, differing int) {
	state := map[string]bool{}
	order := []string{}
	for _, it := range items {
		if _, ok := state[it.ProductID]; !ok {
			order = append(order, it.ProductID)
			state[it.ProductID] = false
		}
		if it.State != Match {
			state[it.ProductID] = true
		}
	}
	for _, id := range order {
		if state[id] {
			differing++
		}
	}
	return len(order), differing
}

// Purge removes checks older than Keep. The worker runs it.
func (s *Service) Purge(ctx context.Context) (int64, error) {
	return s.q.DeleteOldAmazonChecks(ctx, s.now().Add(-Keep))
}
