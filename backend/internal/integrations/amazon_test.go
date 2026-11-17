package integrations

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The Amazon connection test: all four values needed, right keys accepted, wrong keys refused by Amazon.
func TestAmazonTester(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = r.ParseForm()
			if r.PostForm.Get("client_secret") != "right" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = fmt.Fprint(w, `{"access_token":"Atza|x","expires_in":3600}`)
		case "/listings/2021-08-01/items/M1":
			_, _ = fmt.Fprint(w, `{"numberOfResults":0,"items":[]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	tester := AmazonTester{TokenURL: srv.URL + "/token", APIBase: srv.URL}
	vals := map[string]string{"client_id": "c", "client_secret": "right", "refresh_token": "r", "seller_id": "M1"}
	if o, err := tester.Test(context.Background(), vals); err != nil || !o.OK || !o.Conclusive {
		t.Fatalf("right keys: %+v %v", o, err)
	}
	vals["client_secret"] = "wrong"
	if o, _ := tester.Test(context.Background(), vals); o.OK || !o.Conclusive {
		t.Fatalf("wrong keys must be a conclusive refusal: %+v", o)
	}
	delete(vals, "seller_id")
	if o, _ := tester.Test(context.Background(), vals); o.OK || o.Conclusive {
		t.Fatalf("missing values: %+v", o)
	}
}
