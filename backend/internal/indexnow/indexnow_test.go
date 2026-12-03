package indexnow

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestOnlyProductionPings(t *testing.T) {
	if New(nil, "https://norave.in", false) != nil {
		t.Error("staging and local must never ping")
	}
	if New(nil, "", true) != nil {
		t.Error("no store address, no ping")
	}
	if New(nil, "https://norave.in", true) == nil {
		t.Error("production pings")
	}
	// A nil Pinger (every place but production) does nothing, even for a page event.
	var p *Pinger
	p.AfterSent(context.Background(), dbq.OpsOutbox{Event: "product.published", Entity: "product", EntityID: "x"})
}

func TestOnlyPageEventsPing(t *testing.T) {
	for ev, want := range map[string]bool{
		"product.published": true, "product.changed": true, "price.changed": true, "collection.published": true, "collection.changed": true,
		"product.unpublished": false, "product.deleted": false, "site.published": false, "trending.changed": false,
	} {
		if pinged[ev] != want {
			t.Errorf("%s pings = %v, want %v", ev, pinged[ev], want)
		}
	}
}

func TestPingSendsThePageAndTheKey(t *testing.T) {
	var got map[string]any
	status := http.StatusAccepted
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
	}))
	defer srv.Close()
	p := &Pinger{store: "https://norave.in", endpoint: srv.URL, client: srv.Client()}
	if err := p.ping(context.Background(), "https://norave.in/products/ranch-hat"); err != nil {
		t.Fatal(err)
	}
	if got["host"] != "norave.in" || got["key"] != Key || got["keyLocation"] != "https://norave.in/indexnow.txt" {
		t.Errorf("body = %v", got)
	}
	if list, _ := got["urlList"].([]any); len(list) != 1 || list[0] != "https://norave.in/products/ranch-hat" {
		t.Errorf("urlList = %v", got["urlList"])
	}
	status = http.StatusForbidden // a key IndexNow does not accept is reported
	if err := p.ping(context.Background(), "https://norave.in/products/ranch-hat"); err == nil {
		t.Error("a refused ping should report an error")
	}
}
