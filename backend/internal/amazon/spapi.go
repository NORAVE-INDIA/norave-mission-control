package amazon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Amazon India on the Selling Partner API (from Amazon's endpoint and marketplace tables).
const (
	DefaultTokenURL = "https://api.amazon.com/auth/o2/token" //nolint:gosec // an address, not a credential
	DefaultAPIBase  = "https://sellingpartnerapi-eu.amazon.com"
	IndiaMarketID   = "A21TJRUUN4KGV"
	batchSize       = 20 // searchListingsItems takes at most 20 identifiers
	userAgent       = "NORAVE-MissionControl/1.0 (Language=Go)"
	maxReply        = 4 << 20
)

// Credentials are the four values saved in Integrations, Amazon.
type Credentials struct {
	ClientID, ClientSecret, RefreshToken, SellerID string
}

// Complete reports whether every value is there.
func (c Credentials) Complete() bool {
	return c.ClientID != "" && c.ClientSecret != "" && c.RefreshToken != "" && c.SellerID != ""
}

// shown is an error whose text is a sentence people read, shown as it is.
type shown string

func (s shown) Error() string { return string(s) }

// Errors people can act on.
var (
	ErrNotAuthorized error = shown("Amazon did not accept the saved keys. Check them in Integrations, Amazon.")
	ErrRateLimited   error = shown("Amazon asked us to slow down. Try again in a few minutes.")
	ErrUnreachable   error = shown("Amazon could not be reached. Try again in a few minutes.")
)

// Client reads listings through the Selling Partner API. It keeps its access token until a minute before it
// runs out. Safe for concurrent use.
type Client struct {
	Creds       Credentials
	HTTP        *http.Client
	TokenURL    string
	APIBase     string
	Marketplace string
	Pause       time.Duration // wait between calls, under the 5 per second limit
	Now         func() time.Time

	mu      sync.Mutex
	token   string
	expires time.Time
}

// NewClient builds a client for Amazon India.
func NewClient(c Credentials) *Client {
	return &Client{Creds: c, HTTP: &http.Client{Timeout: 15 * time.Second}, TokenURL: DefaultTokenURL, APIBase: DefaultAPIBase,
		Marketplace: IndiaMarketID, Pause: 250 * time.Millisecond, Now: time.Now}
}

// Ping makes the smallest real call: a token and one listing.
func (c *Client) Ping(ctx context.Context) error {
	q := url.Values{"marketplaceIds": {c.Marketplace}, "pageSize": {"1"}}
	_, err := c.search(ctx, q)
	return err
}

// Listings reads the listings with these SKUs, 20 per call, and returns the ones Amazon has, by SKU.
func (c *Client) Listings(ctx context.Context, skus []string) (map[string]Listing, error) {
	out := map[string]Listing{}
	for i := 0; i < len(skus); i += batchSize {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(c.Pause):
			}
		}
		batch := skus[i:min(i+batchSize, len(skus))]
		q := url.Values{
			"marketplaceIds": {c.Marketplace}, "identifiersType": {"SKU"}, "identifiers": {strings.Join(batch, ",")},
			"includedData": {"summaries,attributes,offers,fulfillmentAvailability"}, "pageSize": {fmt.Sprint(batchSize)},
		}
		items, err := c.search(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if l, ok := it.listing(c.Marketplace); ok {
				out[l.SKU] = l
			}
		}
	}
	return out, nil
}

func (c *Client) search(ctx context.Context, q url.Values) ([]apiItem, error) {
	tok, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	u := c.APIBase + "/listings/2021-08-01/items/" + url.PathEscape(c.Creds.SellerID) + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-amz-access-token", tok)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req) //nolint:gosec // APIBase is Amazon's fixed address (a fake one only in tests)
	if err != nil {
		return nil, ErrUnreachable
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReply))
	if err != nil {
		return nil, ErrUnreachable
	}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, ErrRateLimited
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		c.forget()
		return nil, ErrNotAuthorized
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("amazon answered %d", resp.StatusCode)
	}
	var res struct {
		Items []apiItem `json:"items"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("read amazon answer: %w", err)
	}
	return res.Items, nil
}

func (c *Client) forget() {
	c.mu.Lock()
	c.token = ""
	c.mu.Unlock()
}

// accessToken swaps the refresh token for an access token (Login with Amazon), kept until a minute before expiry.
func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.Now().Before(c.expires) {
		return c.token, nil
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.Creds.RefreshToken},
		"client_id": {c.Creds.ClientID}, "client_secret": {c.Creds.ClientSecret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req) //nolint:gosec // TokenURL is Amazon's fixed address (a fake one only in tests)
	if err != nil {
		return "", ErrUnreachable
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized {
		return "", ErrNotAuthorized
	}
	if resp.StatusCode != http.StatusOK {
		return "", ErrUnreachable
	}
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &t); err != nil || t.AccessToken == "" {
		return "", ErrNotAuthorized
	}
	if t.ExpiresIn <= 0 {
		t.ExpiresIn = 3600
	}
	c.token, c.expires = t.AccessToken, c.Now().Add(time.Duration(t.ExpiresIn)*time.Second-time.Minute)
	return c.token, nil
}

// apiItem is the part of a Listings Items "Item" we read.
type apiItem struct {
	SKU       string `json:"sku"`
	Summaries []struct {
		MarketplaceID string   `json:"marketplaceId"`
		ASIN          string   `json:"asin"`
		Status        []string `json:"status"`
		ItemName      string   `json:"itemName"`
	} `json:"summaries"`
	Offers []struct {
		MarketplaceID string `json:"marketplaceId"`
		OfferType     string `json:"offerType"`
		Price         struct {
			Amount json.Number `json:"amount"`
		} `json:"price"`
	} `json:"offers"`
	FulfillmentAvailability []struct {
		FulfillmentChannelCode string `json:"fulfillmentChannelCode"`
		Quantity               *int   `json:"quantity"`
	} `json:"fulfillmentAvailability"`
	Attributes struct {
		PurchasableOffer []purchasableOffer `json:"purchasable_offer"`
	} `json:"attributes"`
}

type schedule struct {
	ValueWithTax json.Number `json:"value_with_tax"`
	StartAt      string      `json:"start_at"`
	EndAt        string      `json:"end_at"`
}

type priced struct {
	Schedule []schedule `json:"schedule"`
}

type purchasableOffer struct {
	MarketplaceID      string   `json:"marketplace_id"`
	Audience           string   `json:"audience"`
	OurPrice           []priced `json:"our_price"`
	DiscountedPrice    []priced `json:"discounted_price"`
	MaximumRetailPrice []priced `json:"maximum_retail_price"`
}

// listing turns an API item into a Listing for the marketplace. Shoppers' prices only (audience ALL, B2C).
func (it apiItem) listing(market string) (Listing, bool) {
	if it.SKU == "" {
		return Listing{}, false
	}
	l := Listing{SKU: it.SKU}
	for _, s := range it.Summaries {
		if s.MarketplaceID == market {
			l.ASIN, l.Title = s.ASIN, s.ItemName
			buyable := false
			for _, st := range s.Status {
				buyable = buyable || st == "BUYABLE"
			}
			l.Listed = &buyable
		}
	}
	for _, o := range it.Attributes.PurchasableOffer {
		if o.MarketplaceID != market || (o.Audience != "" && o.Audience != "ALL") {
			continue
		}
		l.SaleKnown = true
		if p, ok := firstValue(o.OurPrice); ok {
			l.OurPrice = &p
		}
		if p, ok := firstValue(o.MaximumRetailPrice); ok {
			l.MRP = &p
		}
		for _, d := range o.DiscountedPrice {
			for _, sc := range d.Schedule {
				if p, ok := rupees(sc.ValueWithTax.String()); ok {
					l.Sale = &Sale{PricePaise: p, Start: apiDate(sc.StartAt), End: apiDate(sc.EndAt)}
					break
				}
			}
		}
	}
	if l.OurPrice == nil {
		for _, o := range it.Offers {
			if o.MarketplaceID == market && (o.OfferType == "" || o.OfferType == "B2C") {
				if p, ok := rupees(o.Price.Amount.String()); ok {
					l.OurPrice = &p
				}
			}
		}
	}
	for _, f := range it.FulfillmentAvailability {
		if f.Quantity != nil && (f.FulfillmentChannelCode == "DEFAULT" || l.Quantity == nil) {
			q := *f.Quantity
			l.Quantity = &q
		}
	}
	return l, true
}

func firstValue(ps []priced) (int64, bool) {
	for _, p := range ps {
		for _, s := range p.Schedule {
			if v, ok := rupees(s.ValueWithTax.String()); ok {
				return v, true
			}
		}
	}
	return 0, false
}

// apiDate reads Amazon's date or timestamp ("2026-11-20" or RFC 3339). A plain day is a day in India.
func apiDate(s string) *time.Time {
	if s == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return &t
	}
	return reportDate(s)
}
