package amazon

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// An "All Listings Report" as Seller Central writes it: tab separated, a byte order mark, no MRP or sale.
const allListings = "\xef\xbb\xbfitem-name\titem-description\tlisting-id\tseller-sku\tprice\tquantity\topen-date\tasin1\tstatus\n" +
	"NORAVE Classic Leather Belt 32\t\t1112\tCLB-32\t1499.00\t4\t2026-11-01 10:00:00 IST\tB0TEST0001\tActive\n" +
	"NORAVE Classic Leather Belt 34\t\t1113\tCLB-34\t1,449\t0\t2026-11-01 10:00:00 IST\tB0TEST0002\tInactive\n" +
	"\t\t\t\t\t\t\t\t\n"

func TestParseAllListingsReport(t *testing.T) {
	got, err := ParseReport(strings.NewReader(allListings))
	if err != nil {
		t.Fatal(err)
	}
	a, b := got["CLB-32"], got["CLB-34"]
	if len(got) != 2 || *a.OurPrice != 149900 || *a.Quantity != 4 || !*a.Listed || a.ASIN != "B0TEST0001" || a.MRP != nil || a.SaleKnown {
		t.Fatalf("CLB-32: %+v", a)
	}
	if *b.OurPrice != 144900 || *b.Listed || *b.Quantity != 0 {
		t.Fatalf("CLB-34: %+v", b)
	}
}

func TestParseCSVWithMRPAndSale(t *testing.T) {
	csv := "SKU,Title,Price,MRP,Sale Price,Sale Start Date,Sale End Date\nCLB-32,Belt,1499,1999,1299,2026-11-10,2026-11-20\nCLB-34,Belt,1499,1999,,,\n"
	got, err := ParseReport(strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	a, b := got["CLB-32"], got["CLB-34"]
	if *a.MRP != 199900 || !a.SaleKnown || a.Sale == nil || a.Sale.PricePaise != 129900 || a.Sale.End == nil {
		t.Fatalf("CLB-32: %+v", a)
	}
	if !b.SaleKnown || b.Sale != nil {
		t.Fatalf("a report with a sale column and an empty cell means no sale: %+v", b)
	}
	if a.Sale.End.In(ist).Format("2006-01-02") != "2026-11-20" {
		t.Fatalf("sale end read in India time: %v", a.Sale.End)
	}
}

func TestReportRefusals(t *testing.T) {
	cases := map[string]string{
		"":                          "empty",
		"name\tprice\nBelt\t1499\n": "seller-sku",
	}
	for in, want := range cases {
		_, err := ParseReport(strings.NewReader(in))
		var bad ErrReport
		if !errors.As(err, &bad) || !strings.Contains(bad.Msg, want) {
			t.Errorf("%q: got %v, want a message about %s", in, err, want)
		}
	}
	big := strings.Repeat("x", MaxReportBytes+1)
	if _, err := ParseReport(strings.NewReader(big)); err == nil {
		t.Error("a file over the limit must be refused")
	}
}

// fakeAmazon answers like Login with Amazon and the Listings Items API, with the shapes in Amazon's model.
type fakeAmazon struct {
	tokenCalls, searchCalls atomic.Int32
	status                  int // answer for searches, 0 for 200
	tokenStatus             int
	maxIdentifiers          int
}

func (f *fakeAmazon) server(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/o2/token":
			f.tokenCalls.Add(1)
			_ = r.ParseForm()
			if r.PostForm.Get("grant_type") != "refresh_token" || r.PostForm.Get("refresh_token") != "rt" || r.PostForm.Get("client_id") != "cid" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if f.tokenStatus != 0 {
				w.WriteHeader(f.tokenStatus)
				return
			}
			_, _ = fmt.Fprint(w, `{"access_token":"Atza|test","token_type":"bearer","expires_in":3600}`)
		case "/listings/2021-08-01/items/SELLER1":
			f.searchCalls.Add(1)
			if r.Header.Get("x-amz-access-token") != "Atza|test" || r.URL.Query().Get("marketplaceIds") != IndiaMarketID {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if f.status != 0 {
				w.WriteHeader(f.status)
				return
			}
			ids := strings.Split(r.URL.Query().Get("identifiers"), ",")
			if len(ids) > f.maxIdentifiers {
				f.maxIdentifiers = len(ids)
			}
			items := []string{}
			for _, id := range ids {
				switch id {
				case "CLB-32":
					items = append(items, `{"sku":"CLB-32","summaries":[{"marketplaceId":"A21TJRUUN4KGV","asin":"B0TEST0001","status":["BUYABLE","DISCOVERABLE"],"itemName":"NORAVE Belt"}],
"attributes":{"purchasable_offer":[{"marketplace_id":"A21TJRUUN4KGV","currency":"INR","audience":"ALL","our_price":[{"schedule":[{"value_with_tax":1499.0}]}],
"discounted_price":[{"schedule":[{"start_at":"2026-11-01","end_at":"2026-12-01","value_with_tax":1299}]}],"maximum_retail_price":[{"schedule":[{"value_with_tax":1999}]}]},
{"marketplace_id":"A21TJRUUN4KGV","currency":"INR","audience":"B2B","our_price":[{"schedule":[{"value_with_tax":999}]}]}]},
"fulfillmentAvailability":[{"fulfillmentChannelCode":"DEFAULT","quantity":7}]}`)
				case "CLB-34":
					items = append(items, `{"sku":"CLB-34","summaries":[{"marketplaceId":"A21TJRUUN4KGV","asin":"B0TEST0002","status":["DISCOVERABLE"],"itemName":"NORAVE Belt"}],
"offers":[{"marketplaceId":"A21TJRUUN4KGV","offerType":"B2C","price":{"currencyCode":"INR","amount":"1449.00"},"audience":{"value":"ALL"}}]}`)
				}
			}
			_, _ = fmt.Fprintf(w, `{"numberOfResults":%d,"items":[%s]}`, len(items), strings.Join(items, ","))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func testClient(srv *httptest.Server) *Client {
	c := NewClient(Credentials{ClientID: "cid", ClientSecret: "cs", RefreshToken: "rt", SellerID: "SELLER1"})
	c.TokenURL, c.APIBase, c.Pause, c.Now = srv.URL+"/auth/o2/token", srv.URL, time.Millisecond, func() time.Time { return now }
	return c
}

func TestClientReadsListings(t *testing.T) {
	f := &fakeAmazon{}
	srv := f.server(t)
	defer srv.Close()
	c := testClient(srv)
	skus := []string{"CLB-32", "CLB-34"}
	for i := 0; i < 23; i++ {
		skus = append(skus, fmt.Sprintf("X-%d", i))
	}
	got, err := c.Listings(context.Background(), skus)
	if err != nil {
		t.Fatal(err)
	}
	if f.searchCalls.Load() != 2 || f.maxIdentifiers != 20 || f.tokenCalls.Load() != 1 {
		t.Fatalf("25 SKUs must take 2 calls of at most 20 and one token: calls=%d max=%d tokens=%d", f.searchCalls.Load(), f.maxIdentifiers, f.tokenCalls.Load())
	}
	a := got["CLB-32"]
	if *a.OurPrice != 149900 || *a.MRP != 199900 || a.Sale == nil || a.Sale.PricePaise != 129900 || !*a.Listed || *a.Quantity != 7 || a.ASIN != "B0TEST0001" {
		t.Fatalf("CLB-32 (the B2B price must be ignored): %+v", a)
	}
	snap := a.Snapshot(now)
	if *snap.PricePaise != 129900 {
		t.Fatalf("an active Amazon sale is what a shopper pays: %d", *snap.PricePaise)
	}
	b := got["CLB-34"]
	if *b.OurPrice != 144900 || *b.Listed || b.SaleKnown || b.MRP != nil {
		t.Fatalf("CLB-34 falls back to the offer price and is not buyable: %+v", b)
	}
	if _, err := c.Listings(context.Background(), []string{"CLB-32"}); err != nil || f.tokenCalls.Load() != 1 {
		t.Fatalf("the token must be reused: %v %d", err, f.tokenCalls.Load())
	}
}

func TestClientErrors(t *testing.T) {
	for _, tc := range []struct {
		name        string
		status      int
		tokenStatus int
		want        error
	}{
		{"keys refused at the token", 0, http.StatusUnauthorized, ErrNotAuthorized},
		{"keys refused by the API", http.StatusForbidden, 0, ErrNotAuthorized},
		{"too many requests", http.StatusTooManyRequests, 0, ErrRateLimited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeAmazon{status: tc.status, tokenStatus: tc.tokenStatus}
			srv := f.server(t)
			defer srv.Close()
			if _, err := testClient(srv).Listings(context.Background(), []string{"CLB-32"}); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close()
	c := NewClient(Credentials{ClientID: "cid", ClientSecret: "cs", RefreshToken: "rt", SellerID: "SELLER1"})
	c.TokenURL = srv.URL
	if err := c.Ping(context.Background()); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("closed server: %v", err)
	}
}
