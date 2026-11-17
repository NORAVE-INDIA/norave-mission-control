package leads

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const placesAnswer = `{"places":[
 {"id":"ChIJ1","displayName":{"text":"Sharma Leather Works","languageCode":"en"},"formattedAddress":"12 Market Road, Sometown, Somestate 100001, Somecountry",
  "nationalPhoneNumber":"098765 43210","websiteUri":"https://sharma.example","googleMapsUri":"https://maps.google.com/?cid=1","rating":4.3,"userRatingCount":57,
  "primaryTypeDisplayName":{"text":"Leather goods manufacturer","languageCode":"en"}},
 {"id":"ChIJ2","displayName":{"text":"Belt Bazaar"},"formattedAddress":"Old Bazaar, Othertown, Somestate 200002, Somecountry"},
 {"id":"","displayName":{"text":"No id"}}
],"nextPageToken":"tok2"}`

func fakeGoogle(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "key" || r.Header.Get("X-Goog-FieldMask") == "" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
}

func TestClientSearch(t *testing.T) {
	srv := fakeGoogle(t, 200, placesAnswer)
	defer srv.Close()
	c := NewClient("key")
	c.URL = srv.URL
	res, err := c.Search(context.Background(), "leather belt makers", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Places) != 2 || res.NextToken != "tok2" {
		t.Fatalf("places: %+v next %q", res.Places, res.NextToken)
	}
	p := res.Places[0]
	if p.PlaceID != "ChIJ1" || p.Name != "Sharma Leather Works" || p.Phone != "098765 43210" || p.City != "Sometown" ||
		p.Category != "Leather goods manufacturer" || p.Rating == nil || *p.Rating != 4.3 || p.Reviews == nil || *p.Reviews != 57 {
		t.Fatalf("first place: %+v", p)
	}
	if res.Places[1].City != "Othertown" || res.Places[1].Rating != nil {
		t.Fatalf("second place: %+v", res.Places[1])
	}
}

func TestClientErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   error
	}{
		{403, `{"error":{"message":"The provided API key is invalid."}}`, ErrNotAuthorized},
		{400, `{"error":{"message":"API key not valid. Please pass a valid API key."}}`, ErrNotAuthorized},
		{429, `{}`, ErrQuota},
		{503, `{}`, ErrUnreachable},
	} {
		srv := fakeGoogle(t, tc.status, tc.body)
		c := NewClient("key")
		c.URL = srv.URL
		_, err := c.Search(context.Background(), "leather", "")
		srv.Close()
		if !errors.Is(err, tc.want) {
			t.Errorf("status %d: got %v, want %v", tc.status, err, tc.want)
		}
	}
}

func TestParseCSVFromTheScraper(t *testing.T) {
	in := "\xef\xbb\xbfinput_id,link,title,category,address,open_hours,website,phone,review_count,review_rating,place_id\n" +
		"1,https://maps.google.com/?cid=9,Kapoor Hides,Leather supplier,\"5 Tannery Lane, Sometown, Somestate 100001, Somecountry\",,https://kapoor.example,+91 98765 11111,\"1,204\",4.6,ChIJ9\n" +
		"2,,,,,,,,,,\n" +
		"3,,Plain Row,,,,,,abc,9.9,\n"
	got, err := ParseCSV(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("rows: %+v", got)
	}
	a := got[0]
	if a.Name != "Kapoor Hides" || a.Category != "Leather supplier" || a.Phone != "+91 98765 11111" || a.City != "Sometown" ||
		a.MapsURL != "https://maps.google.com/?cid=9" || a.PlaceID != "ChIJ9" || a.Reviews == nil || *a.Reviews != 1204 || a.Rating == nil || *a.Rating != 4.6 {
		t.Fatalf("first row: %+v", a)
	}
	if got[1].Rating != nil || got[1].Reviews != nil {
		t.Fatalf("bad numbers must be left out: %+v", got[1])
	}
}

func TestParseCSVTabsAndRefusals(t *testing.T) {
	got, err := ParseCSV(strings.NewReader("Name\tPhone\tCity\nAmit Belts\t9876501234\tSometown\n"))
	if err != nil || len(got) != 1 || got[0].City != "Sometown" {
		t.Fatalf("tab file: %v %+v", err, got)
	}
	for in, want := range map[string]string{"": "empty", "phone,city\n1,2\n": "name column", "title\n\n": "No rows"} {
		_, err := ParseCSV(strings.NewReader(in))
		var bad ErrCSV
		if !errors.As(err, &bad) || !strings.Contains(bad.Msg, want) {
			t.Errorf("%q: got %v, want a message about %s", in, err, want)
		}
	}
}

func TestCityOf(t *testing.T) {
	if got := cityOf("Shop 4, Main Road, Sometown, Somestate 100001, Somecountry"); got != "Sometown" {
		t.Fatalf("city: %q", got)
	}
	// The scraper's addresses stop at the state and postcode, with an area before the city.
	if got := cityOf("117/G-1, Area Nagar, Sometown, Somestate 208010"); got != "Sometown" {
		t.Fatalf("scraper address: %q", got)
	}
	if got := cityOf("Somewhere"); got != "" {
		t.Fatalf("short address: %q", got)
	}
}
