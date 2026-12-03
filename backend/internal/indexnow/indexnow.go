// Package indexnow tells Bing and the other IndexNow engines (Google reads the sitemap instead) that a store page
// changed, the moment the store has confirmed a publish. Production only: staging and local never ping.
// Plan: norave-workspace/08-strategy/tech/SEO-AI-SEARCH-PLAN.md, part 3a.
package indexnow

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Key proves the store is ours: the store serves it at KeyPath. It is not a secret (anyone can read the file), so
// it lives in the code of both apps. To change it, change it here and in the store's app/indexnow.txt route.
const Key = "d4e1d8d525bf3275d5ce9cb09359653f"

// KeyPath is where the store serves the key.
const KeyPath = "/indexnow.txt"

const endpoint = "https://api.indexnow.org/indexnow"

// pinged lists the outbox events that change a page search engines should read again.
var pinged = map[string]bool{
	"product.published": true, "product.changed": true, "price.changed": true,
	"collection.published": true, "collection.changed": true,
}

// Pinger sends the pings. A nil Pinger does nothing, which is what every place but production gets.
type Pinger struct {
	q        *dbq.Queries
	store    string // the store's public origin, no trailing slash
	endpoint string
	client   *http.Client
}

// New returns a Pinger for production and nil anywhere else.
func New(db dbq.DBTX, storeURL string, production bool) *Pinger {
	if !production || storeURL == "" {
		return nil
	}
	return &Pinger{q: dbq.New(db), store: storeURL, endpoint: endpoint, client: &http.Client{Timeout: 5 * time.Second}}
}

// AfterSent is called once the store confirmed an outbox row. It works out the page's address and pings, waiting
// at most 5 seconds (the worker is a short job that would end a background ping). A failed ping changes nothing:
// the next change pings again, and Google and Bing still read the sitemap.
func (p *Pinger) AfterSent(ctx context.Context, row dbq.OpsOutbox) {
	if p == nil || !pinged[row.Event] {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	page, err := p.pageURL(ctx, row)
	if err != nil {
		slog.WarnContext(ctx, "Could not find the page to tell search engines about", "event", row.Event, "error", err)
		return
	}
	if page == "" {
		return
	}
	if err := p.ping(ctx, page); err != nil {
		slog.WarnContext(ctx, "Search engines were not told about a page change", "page", page, "error", err)
		return
	}
	slog.InfoContext(ctx, "Search engines told about a page change", "page", page)
}

// pageURL is the store address of a published product or collection, or "" when it is not on the store.
func (p *Pinger) pageURL(ctx context.Context, row dbq.OpsOutbox) (string, error) {
	switch row.Entity {
	case "product":
		pr, err := p.q.GetProduct(ctx, row.EntityID)
		if err != nil || pr.Status != "published" {
			return "", err
		}
		return p.store + "/products/" + pr.Slug, nil
	case "collection":
		c, err := p.q.GetCollection(ctx, row.EntityID)
		if err != nil || c.Status != "published" {
			return "", err
		}
		return p.store + "/collections/" + c.Slug, nil
	}
	return "", nil
}

func (p *Pinger) ping(ctx context.Context, page string) error {
	u, err := url.Parse(p.store)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{"host": u.Host, "key": Key, "keyLocation": p.store + KeyPath, "urlList": []string{page}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	res, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	// 200 and 202 mean taken; anything else is reported, never retried (the next change pings again).
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusAccepted {
		return fmt.Errorf("indexnow answered %d", res.StatusCode)
	}
	return nil
}
