// Package shiprocket talks to Shiprocket's API as the API user saved in Integrations (Phase 5a): the pickup address,
// the couriers that reach a pin code, and (5a2) booking. The store keeps its own copy for tracking
// (norave-store internal/parcels); the two repos share no code.
package shiprocket

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBase is Shiprocket's API.
const DefaultBase = "https://apiv2.shiprocket.in/v1/external"

var (
	// ErrNotSetUp is no Shiprocket API user saved in Integrations.
	ErrNotSetUp = errors.New("shiprocket: not set up")
	// ErrNoPickup is no pickup address in Shiprocket.
	ErrNoPickup = errors.New("shiprocket: no pickup address")
	// errUnauthorized is Shiprocket refusing the token, so the client signs in again once.
	errUnauthorized = errors.New("shiprocket: unauthorized")
)

// Error is a plain refusal from Shiprocket (a 4xx with its message), kept apart from it not answering.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("shiprocket answered %d: %s", e.Status, e.Message) }

// Client is one API user. Its login lasts 10 days; the client signs in again a day early, and once more on a 401.
type Client struct {
	base, email, password string
	http                  *http.Client
	now                   func() time.Time

	mu      sync.Mutex
	token   string
	expires time.Time
	pickup  *Pickup
	pickAt  time.Time
}

var (
	clientsMu sync.Mutex
	clients   = map[string]*Client{}
)

// For is the client of an API user at a base, kept between calls so its sign in is reused.
//
// shortcut: a changed API user leaves its old client in the map until the process restarts; fine for one account
// changed a few times a year, make it an LRU if many users ever share a process.
func For(base, email, password string) *Client {
	if base == "" {
		base = DefaultBase
	}
	key := base + "\x00" + email + "\x00" + password
	clientsMu.Lock()
	defer clientsMu.Unlock()
	if c, ok := clients[key]; ok {
		return c
	}
	c := &Client{base: strings.TrimRight(base, "/"), email: email, password: password, http: &http.Client{Timeout: 10 * time.Second}, now: time.Now}
	clients[key] = c
	return c
}

func (c *Client) login(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.now().Before(c.expires) {
		return c.token, nil
	}
	body, _ := json.Marshal(map[string]string{"email": c.email, "password": c.password})
	var out struct {
		Token string `json:"token"`
	}
	if err := c.send(ctx, http.MethodPost, "/auth/login", "", body, &out); err != nil {
		return "", fmt.Errorf("shiprocket login: %w", err)
	}
	if out.Token == "" {
		return "", errors.New("shiprocket login: no token in the answer")
	}
	c.token, c.expires = out.Token, c.now().Add(9*24*time.Hour)
	return c.token, nil
}

// call signs in and calls, signing in again once when Shiprocket refuses the token.
func (c *Client) call(ctx context.Context, method, path string, body []byte, out any) error {
	for try := 0; ; try++ {
		token, err := c.login(ctx)
		if err != nil {
			return err
		}
		err = c.send(ctx, method, path, token, body, out)
		if errors.Is(err, errUnauthorized) && try == 0 {
			c.mu.Lock()
			c.token = ""
			c.mu.Unlock()
			continue
		}
		return err
	}
}

func (c *Client) send(ctx context.Context, method, path, token string, body []byte, out any) error {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return errUnauthorized
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &e)
		return &Error{Status: resp.StatusCode, Message: clip(e.Message, 300)}
	case resp.StatusCode >= 300:
		return fmt.Errorf("shiprocket answered %d", resp.StatusCode)
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// Pickup is the address Shiprocket picks parcels up from: its name in Shiprocket and its pin code, and the address
// itself, where a return pickup is delivered (5b3).
type Pickup struct {
	Name    string
	Pincode string

	Contact, Line1, Line2, City, State, Phone, Email string
}

// Pickup is the primary pickup address (the first when none is marked), read once an hour.
func (c *Client) Pickup(ctx context.Context) (Pickup, error) {
	c.mu.Lock()
	if c.pickup != nil && c.now().Sub(c.pickAt) < time.Hour {
		p := *c.pickup
		c.mu.Unlock()
		return p, nil
	}
	c.mu.Unlock()
	var out struct {
		Data struct {
			Addresses []struct {
				Name    string `json:"pickup_location"`
				Pincode any    `json:"pin_code"`
				Primary int    `json:"is_primary_location"`
				Contact string `json:"name"`
				Line1   string `json:"address"`
				Line2   string `json:"address_2"`
				City    string `json:"city"`
				State   string `json:"state"`
				Phone   any    `json:"phone"`
				Email   string `json:"email"`
			} `json:"shipping_address"`
		} `json:"data"`
	}
	if err := c.call(ctx, http.MethodGet, "/settings/company/pickup", nil, &out); err != nil {
		return Pickup{}, fmt.Errorf("shiprocket pickup address: %w", err)
	}
	var p *Pickup
	for _, a := range out.Data.Addresses {
		if a.Name == "" {
			continue
		}
		if p == nil || a.Primary == 1 {
			p = &Pickup{Name: a.Name, Pincode: numberText(a.Pincode), Contact: a.Contact, Line1: a.Line1, Line2: a.Line2, City: a.City,
				State: a.State, Phone: numberText(a.Phone), Email: a.Email}
		}
		if a.Primary == 1 {
			break
		}
	}
	if p == nil {
		return Pickup{}, ErrNoPickup
	}
	c.mu.Lock()
	c.pickup, c.pickAt = p, c.now()
	c.mu.Unlock()
	return *p, nil
}

// Courier is one courier that reaches a pin code.
type Courier struct {
	ID     int     `json:"id"`
	Name   string  `json:"name"`
	Days   int     `json:"days"`   // Shiprocket's estimate from pickup to delivery; 0 when it gave none
	Rating float64 `json:"rating"` // out of 5
	// RatePaise is what Shiprocket charges for it, from the wallet.
	RatePaise int64 `json:"rate_paise"`
}

// Couriers is every courier that reaches a pin code, and the one Shiprocket recommends (0 when none).
type Couriers struct {
	List        []Courier `json:"list"`
	Recommended int       `json:"recommended"`
}

// Couriers asks which couriers take a prepaid parcel of a weight from one pin code to another. An empty list means no
// courier reaches it; an error means Shiprocket could not say.
func (c *Client) Couriers(ctx context.Context, from, to string, weightG int) (Couriers, error) {
	if weightG < 1 {
		weightG = 500
	}
	q := url.Values{"pickup_postcode": {from}, "delivery_postcode": {to}, "cod": {"0"},
		"weight": {strconv.FormatFloat(float64(weightG)/1000, 'f', 3, 64)}}
	var out struct {
		Status any `json:"status"`
		Data   struct {
			Companies []struct {
				ID     int     `json:"courier_company_id"`
				Name   string  `json:"courier_name"`
				Days   any     `json:"estimated_delivery_days"`
				Rating float64 `json:"rating"`
				Rate   float64 `json:"rate"`
			} `json:"available_courier_companies"`
			Recommended int `json:"recommended_courier_company_id"`
		} `json:"data"`
	}
	err := c.call(ctx, http.MethodGet, "/courier/serviceability/?"+q.Encode(), nil, &out)
	var refused *Error
	if errors.As(err, &refused) && refused.Status == http.StatusNotFound && refused.Message != "" && !strings.EqualFold(refused.Message, "404 Not Found") {
		return Couriers{}, nil // Shiprocket's word for a pin code no courier reaches; a bare 404 is a wrong address, an error
	}
	if err != nil {
		return Couriers{}, fmt.Errorf("shiprocket couriers: %w", err)
	}
	if s := numberText(out.Status); s != "" && s != "200" {
		return Couriers{}, nil // the same, said inside a 200 answer
	}
	res := Couriers{Recommended: out.Data.Recommended}
	for _, co := range out.Data.Companies {
		if co.ID == 0 || co.Name == "" {
			continue
		}
		days, _ := strconv.Atoi(numberText(co.Days))
		res.List = append(res.List, Courier{ID: co.ID, Name: clip(co.Name, 80), Days: days, Rating: co.Rating, RatePaise: int64(co.Rate*100 + 0.5)})
	}
	return res, nil
}

// numberText reads a field Shiprocket sends as a number or as text.
func numberText(v any) string {
	switch n := v.(type) {
	case string:
		return strings.TrimSpace(n)
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return ""
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
