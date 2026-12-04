// Package payouts brings in Razorpay's record of the money it paid into the bank (Phase 10): its payouts (Razorpay
// calls them settlements) and each payment, refund and adjustment in them, and matches them to the store's payments
// and refunds. Read only towards Razorpay. Plan: norave-workspace/08-strategy/tech/PHASE-10-SETTLEMENTS-PLAN.md.
package payouts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// DefaultBaseURL is Razorpay's API.
const DefaultBaseURL = "https://api.razorpay.com"

// Razorpay's answers that mean something to a person.
var (
	ErrRefused     = errors.New("razorpay refused the saved keys")
	ErrUnreachable = errors.New("razorpay could not be reached")
)

const (
	reconPage  = 1000 // the recon call's largest page
	payoutPage = 100  // the settlements call's largest page
	maxPages   = 50   // far beyond a small store's month; stops a loop that never ends
	maxBody    = 16 << 20
	maxRetries = 2 // a 429 is waited out and tried again this many times
)

// Client calls Razorpay with one account's key ID and secret.
type Client struct {
	BaseURL string
	KeyID   string
	Secret  string
	HTTP    *http.Client
	// Wait waits out a 429; tests make it instant.
	Wait func(ctx context.Context, d time.Duration) error
}

// Row is one transaction in Razorpay's record: a payment, refund, adjustment or transfer. Amounts in paise, times in
// Unix seconds. Notes, descriptions and card details are not read.
type Row struct {
	EntityID      string  `json:"entity_id"`
	Type          string  `json:"type"`
	Debit         int64   `json:"debit"`
	Credit        int64   `json:"credit"`
	Amount        int64   `json:"amount"`
	Fee           int64   `json:"fee"`
	Tax           int64   `json:"tax"`
	Settled       bool    `json:"settled"`
	CreatedAt     int64   `json:"created_at"`
	SettledAt     *int64  `json:"settled_at"`
	SettlementID  *string `json:"settlement_id"`
	SettlementUTR *string `json:"settlement_utr"`
	OrderID       *string `json:"order_id"`
	PaymentID     *string `json:"payment_id"`
	Method        *string `json:"method"`
}

// RemotePayout is one payment into the bank as Razorpay sends it (a Razorpay settlement).
type RemotePayout struct {
	ID        string  `json:"id"`
	Amount    int64   `json:"amount"`
	Status    string  `json:"status"`
	UTR       *string `json:"utr"`
	CreatedAt int64   `json:"created_at"`
}

type page[T any] struct {
	Items []T `json:"items"`
}

func wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// get asks Razorpay for path with query and reads its JSON into out.
func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	pause := c.Wait
	if pause == nil {
		pause = wait
	}
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+query.Encode(), nil)
		if err != nil {
			return fmt.Errorf("build razorpay call: %w", err)
		}
		req.SetBasicAuth(c.KeyID, c.Secret)
		resp, err := client.Do(req)
		if err != nil {
			return errors.Join(ErrUnreachable, err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBody))
		_ = resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			return ErrRefused
		case resp.StatusCode == http.StatusTooManyRequests && try < maxRetries:
			d := 2 * time.Second
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 && s <= 60 {
				d = time.Duration(s) * time.Second
			}
			if err := pause(ctx, d); err != nil {
				return err
			}
			continue
		case resp.StatusCode != http.StatusOK:
			return fmt.Errorf("%w (HTTP %d)", ErrUnreachable, resp.StatusCode)
		case readErr != nil:
			return errors.Join(ErrUnreachable, readErr)
		}
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("%w: an answer that could not be read: %w", ErrUnreachable, err)
		}
		return nil
	}
}

// Recon reads every row of one month (year and month as Razorpay counts them, in IST), page by page until a short
// page.
func (c *Client) Recon(ctx context.Context, year, month int) ([]Row, error) {
	var out []Row
	for p := range maxPages {
		q := url.Values{"year": {strconv.Itoa(year)}, "month": {fmt.Sprintf("%02d", month)}, "count": {strconv.Itoa(reconPage)}, "skip": {strconv.Itoa(p * reconPage)}}
		var pg page[Row]
		if err := c.get(ctx, "/v1/settlements/recon/combined", q, &pg); err != nil {
			return nil, err
		}
		out = append(out, pg.Items...)
		if len(pg.Items) < reconPage {
			return out, nil
		}
	}
	return out, nil
}

// Payouts reads the payouts made from one time to another, page by page until a short page.
func (c *Client) Payouts(ctx context.Context, from, to time.Time) ([]RemotePayout, error) {
	var out []RemotePayout
	for p := range maxPages {
		q := url.Values{"from": {strconv.FormatInt(from.Unix(), 10)}, "to": {strconv.FormatInt(to.Unix(), 10)},
			"count": {strconv.Itoa(payoutPage)}, "skip": {strconv.Itoa(p * payoutPage)}}
		var pg page[RemotePayout]
		if err := c.get(ctx, "/v1/settlements", q, &pg); err != nil {
			return nil, err
		}
		out = append(out, pg.Items...)
		if len(pg.Items) < payoutPage {
			return out, nil
		}
	}
	return out, nil
}
