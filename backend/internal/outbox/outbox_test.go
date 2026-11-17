package outbox

import (
	"context"
	"crypto/hmac"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The shared test vector. The store repository checks the same numbers, so the two sides cannot drift.
const (
	vectorKey       = "0123456789abcdef0123456789abcdef"
	vectorBody      = `{"event_id":"018f0000-0000-7000-8000-000000000001","event":"product.published","entity":"product","entity_id":"018f0000-0000-7000-8000-0000000000aa","entity_version":1,"tags":["product:018f0000-0000-7000-8000-0000000000aa","products"]}`
	vectorCanonical = "NORAVE-HMAC-V1\nPOST\n/internal/v1/events\nk1\n1760000000\nAAAAAAAAAAAAAAAAAAAAAA\ne55246c51a9350a155b5aa684454992fe7c1cd0e8596db8dcab7be5a8daa3469"
	vectorSignature = "v1=def441465f7e65a3b8366d33fc7ad605331db6a4f784965ee7a6d8ea518a9001"
)

func TestSharedVector(t *testing.T) {
	c := Canonical("post", "/internal/v1/events", "k1", "1760000000", "AAAAAAAAAAAAAAAAAAAAAA", []byte(vectorBody))
	if c != vectorCanonical {
		t.Fatalf("canonical text differs:\n%q\n%q", c, vectorCanonical)
	}
	if got := Sign([]byte(vectorKey), c); got != vectorSignature {
		t.Fatalf("signature %s, want %s", got, vectorSignature)
	}
}

func TestBodyMatchesVector(t *testing.T) {
	v := int32(1)
	row := dbq.OpsOutbox{
		ID: "018f0000-0000-7000-8000-000000000001", Event: ProductPublished, Entity: "product",
		EntityID: "018f0000-0000-7000-8000-0000000000aa", EntityVersion: &v,
		Tags: []string{"product:018f0000-0000-7000-8000-0000000000aa", "products"},
	}
	b, err := Body(row)
	if err != nil || string(b) != vectorBody {
		t.Fatalf("body %s %v", b, err)
	}
}

func TestEachChangeBreaksTheSignature(t *testing.T) {
	base := func() []string {
		return []string{"POST", "/internal/v1/events", "k1", "1760000000", "AAAAAAAAAAAAAAAAAAAAAA", vectorBody}
	}
	sig := func(a []string) string {
		return Sign([]byte(vectorKey), Canonical(a[0], a[1], a[2], a[3], a[4], []byte(a[5])))
	}
	want := sig(base())
	changes := map[string]func(a []string){
		"method":    func(a []string) { a[0] = "PUT" },
		"path":      func(a []string) { a[1] = "/internal/v1/event" },
		"key id":    func(a []string) { a[2] = "k2" },
		"timestamp": func(a []string) { a[3] = "1760000001" },
		"nonce":     func(a []string) { a[4] = "AAAAAAAAAAAAAAAAAAAAAB" },
		"body byte": func(a []string) { a[5] = strings.Replace(a[5], "products", "productz", 1) },
	}
	for name, change := range changes {
		a := base()
		change(a)
		if sig(a) == want {
			t.Errorf("changing the %s must change the signature", name)
		}
	}
}

func TestParseKeys(t *testing.T) {
	k32 := base64.StdEncoding.EncodeToString([]byte(vectorKey))
	keys, err := ParseKeys("k2:" + k32 + ", k1:" + k32)
	if err != nil || len(keys) != 2 || keys[0].ID != "k2" || string(keys[1].Key) != vectorKey {
		t.Fatalf("two keys: %v %+v", err, keys)
	}
	for _, bad := range []string{"k1", "K1:" + k32, "k1:" + base64.StdEncoding.EncodeToString([]byte("short")), "k1:%%%", "k1:" + k32 + ",k1:" + k32, "toolongid1:" + k32} {
		if _, err := ParseKeys(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if keys, err := ParseKeys(""); err != nil || len(keys) != 0 {
		t.Errorf("empty is fine: %v", err)
	}
}

func TestNonceShape(t *testing.T) {
	a, _ := NewNonce()
	b, _ := NewNonce()
	if len(a) != 22 || a == b {
		t.Errorf("nonce %q %q", a, b)
	}
}

func TestBackoffTable(t *testing.T) {
	want := []int{1, 2, 5, 15, 30, 60, 120, 240, 480}
	for i, m := range want {
		w, dead := Wait(i+1, 0)
		if dead || w != time.Duration(m)*time.Minute {
			t.Errorf("after attempt %d: %v %v", i+1, w, dead)
		}
		hi, _ := Wait(i+1, 1)
		if hi != w+w/5 {
			t.Errorf("after attempt %d jitter ceiling: %v", i+1, hi)
		}
	}
	if _, dead := Wait(10, 0); !dead {
		t.Error("the tenth failure must make the row dead")
	}
	if _, dead := Wait(9, 0); dead {
		t.Error("the ninth failure must not")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		status int
		err    error
		want   Verdict
	}{
		{200, nil, Sent}, {204, nil, Sent}, {299, nil, Sent},
		{408, nil, Retry}, {425, nil, Retry}, {429, nil, Retry}, {500, nil, Retry}, {503, nil, Retry},
		{401, nil, Retry}, {403, nil, Retry}, {301, nil, Retry}, {302, nil, Retry},
		{400, nil, Dead}, {404, nil, Dead}, {405, nil, Dead}, {413, nil, Dead}, {415, nil, Dead}, {422, nil, Dead},
		{0, errors.New("timeout"), Retry},
	}
	for _, c := range cases {
		got, reason := Classify(c.status, c.err)
		if got != c.want {
			t.Errorf("status %d err %v: got %v want %v", c.status, c.err, got, c.want)
		}
		if got != Sent && (reason == "" || len(reason) > 300) {
			t.Errorf("status %d needs a short reason, got %q", c.status, reason)
		}
	}
}

func TestTags(t *testing.T) {
	got := ProductTags("p1", "new-hat", []string{"old-hat", "new-hat"}, []string{"c1", "c2"})
	want := []string{"product:p1", "product:new-hat", "product:old-hat", "products", "collection:c1", "collection:c2"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("product tags %v", got)
	}
	if got := CollectionTags("c1", "hats", []string{"caps"}); strings.Join(got, ",") != "collection:c1,collection:hats,collection:caps,collections" {
		t.Errorf("collection tags %v", got)
	}
	if got := SiteTags(); len(got) != 1 || got[0] != "site" {
		t.Errorf("site tags %v", got)
	}
	if got := PriceTags("p1"); strings.Join(got, ",") != "product:p1,products" {
		t.Errorf("price tags %v", got)
	}
	many := make([]string, 60)
	for i := range many {
		many[i] = "c" + strconv.Itoa(i)
	}
	if got := ProductTags("p1", "hat", nil, many); len(got) > MaxTags || got[len(got)-1] != "collections" {
		t.Errorf("a product in too many collections falls back to the general tag: %d", len(got))
	}
}

type fakeInserter struct{ got dbq.InsertOutboxParams }

func (f *fakeInserter) InsertOutbox(_ context.Context, a dbq.InsertOutboxParams) (string, error) {
	f.got = a
	return "id1", nil
}

func TestEnqueueChecksTags(t *testing.T) {
	f := &fakeInserter{}
	ev := Event{Name: ProductChanged, Entity: EntityProduct, EntityID: "p1", Version: 2, Tags: []string{"product:p1", "products"}, DedupeKey: "k", ActorID: "u1"}
	if id, err := Enqueue(context.Background(), f, ev); err != nil || id != "id1" || *f.got.EntityVersion != 2 || *f.got.DedupeKey != "k" {
		t.Fatalf("enqueue: %v %v %+v", id, err, f.got)
	}
	for _, tags := range [][]string{nil, {"Bad Tag"}, {"product:UPPER"}, {"x:" + strings.Repeat("a", 121)}, make([]string, 51)} {
		ev.Tags = tags
		if _, err := Enqueue(context.Background(), f, ev); err == nil {
			t.Errorf("tags %v must be refused", tags)
		}
	}
}

func TestClientSendsSignedCall(t *testing.T) {
	key := []byte(vectorKey)
	var gotSig, gotCanon string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 4096)
		n, _ := r.Body.Read(body)
		ts := r.Header.Get("X-Norave-Timestamp")
		gotCanon = Canonical(r.Method, r.URL.Path, r.Header.Get("X-Norave-Key-Id"), ts, r.Header.Get("X-Norave-Nonce"), body[:n])
		gotSig = r.Header.Get("X-Norave-Signature")
		if r.Header.Get("X-Norave-Event-Id") != "ev1" || len(r.Header.Get("X-Norave-Nonce")) != 22 || r.URL.RawQuery != "" {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	fixed := time.Unix(1760000000, 0)
	c, err := NewClient(srv.URL, []Key{{ID: "k1", Key: key}}, nil, func() time.Time { return fixed })
	if err != nil {
		t.Fatal(err)
	}
	status, err := c.Send(context.Background(), dbq.OpsOutbox{ID: "ev1", Event: SitePublished, Entity: "site", EntityID: "site", Tags: []string{"site"}})
	if err != nil || status != 200 {
		t.Fatalf("send: %d %v", status, err)
	}
	mac, _ := hex.DecodeString(strings.TrimPrefix(gotSig, "v1="))
	if !hmac.Equal(mac, mustMAC(key, gotCanon)) {
		t.Error("the signature does not match what the store would compute")
	}
}

func mustMAC(key []byte, canon string) []byte {
	b, _ := hex.DecodeString(strings.TrimPrefix(Sign(key, canon), "v1="))
	return b
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, http.StatusFound) }))
	defer srv.Close()
	c, _ := NewClient(srv.URL, []Key{{ID: "k1", Key: []byte(vectorKey)}}, nil, nil)
	status, err := c.Send(context.Background(), dbq.OpsOutbox{ID: "ev1", Event: SitePublished, Entity: "site", EntityID: "site", Tags: []string{"site"}})
	if err != nil || status != 302 {
		t.Fatalf("a redirect is an answer to retry, not to follow: %d %v", status, err)
	}
}

func TestNewClientNeedsSetup(t *testing.T) {
	if _, err := NewClient("", nil, nil, nil); !errors.Is(err, ErrNotSetUp) {
		t.Errorf("got %v", err)
	}
	if _, err := NewClient("ftp://x", []Key{{ID: "k1", Key: []byte(vectorKey)}}, nil, nil); err == nil {
		t.Error("only http and https addresses")
	}
}
