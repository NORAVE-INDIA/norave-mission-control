package site

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
)

var (
	previewNow  = time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)
	previewKeyA = outbox.Key{ID: "k1", Key: []byte(strings.Repeat("a", 32))}
	previewKeyB = outbox.Key{ID: "k2", Key: []byte(strings.Repeat("b", 32))}
)

func mintGood(t *testing.T) string {
	t.Helper()
	tok, err := SignPreview(previewKeyA, PreviewClaims{Version: 7, Revision: 3, Back: "https://mc.example/site"}, previewNow)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestPreviewTokenFormat(t *testing.T) {
	tok := mintGood(t)
	parts := strings.Split(tok, ".")
	if len(parts) != 4 || parts[0] != "v1" || parts[1] != "k1" {
		t.Fatalf("format: %s", tok)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatal(err)
	}
	want := `{"p":"site-preview","v":7,"r":3,"e":` + itoa(previewNow.Add(PreviewTTL).Unix()) + `,"b":"https://mc.example/site"}`
	if string(raw) != want {
		t.Fatalf("json\n got %s\nwant %s", raw, want)
	}
	c, err := VerifyPreview(tok, []outbox.Key{previewKeyA}, previewNow, 7, 3)
	if err != nil || c.Version != 7 || c.Revision != 3 {
		t.Fatalf("verify: %+v %v", c, err)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestPreviewTokenRefused(t *testing.T) {
	good := mintGood(t)
	parts := strings.Split(good, ".")
	reseal := func(key outbox.Key, payload string) string { // a correct MAC over a changed payload
		seg := base64.RawURLEncoding.EncodeToString([]byte(payload))
		return "v1." + key.ID + "." + seg + "." + previewMAC(key, key.ID, seg)
	}
	exp := previewNow.Add(PreviewTTL).Unix()
	cases := []struct {
		name   string
		tok    string
		keys   []outbox.Key
		at     time.Time
		v, r   int
		wantIs error
	}{
		{"good", good, []outbox.Key{previewKeyA}, previewNow, 7, 3, nil},
		{"good on the last second", good, []outbox.Key{previewKeyA}, time.Unix(exp, 0), 7, 3, nil},
		{"good with a second key listed", good, []outbox.Key{previewKeyB, previewKeyA}, previewNow, 7, 3, nil},
		{"tampered payload", parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString([]byte(`{"p":"site-preview","v":8,"r":3,"e":9999999999,"b":""}`)) + "." + parts[3], []outbox.Key{previewKeyA}, previewNow, 8, 3, ErrPreviewMAC},
		{"tampered mac", parts[0] + "." + parts[1] + "." + parts[2] + "." + strings.Repeat("A", len(parts[3])), []outbox.Key{previewKeyA}, previewNow, 7, 3, ErrPreviewMAC},
		{"mac not base64", parts[0] + "." + parts[1] + "." + parts[2] + ".!!", []outbox.Key{previewKeyA}, previewNow, 7, 3, ErrPreviewFormat},
		{"expired by one second", good, []outbox.Key{previewKeyA}, time.Unix(exp+1, 0), 7, 3, ErrPreviewExpired},
		{"wrong key id", good, []outbox.Key{previewKeyB}, previewNow, 7, 3, ErrPreviewKey},
		{"same id different key", good, []outbox.Key{{ID: "k1", Key: previewKeyB.Key}}, previewNow, 7, 3, ErrPreviewMAC},
		{"wrong purpose", reseal(previewKeyA, `{"p":"outbox","v":7,"r":3,"e":`+itoa(exp)+`,"b":""}`), []outbox.Key{previewKeyA}, previewNow, 7, 3, ErrPreviewPurpose},
		{"revision mismatch", good, []outbox.Key{previewKeyA}, previewNow, 7, 4, ErrPreviewStale},
		{"version mismatch", good, []outbox.Key{previewKeyA}, previewNow, 8, 3, ErrPreviewStale},
		{"lives too long", reseal(previewKeyA, `{"p":"site-preview","v":7,"r":3,"e":`+itoa(previewNow.Add(PreviewTTL+time.Minute).Unix())+`,"b":""}`), []outbox.Key{previewKeyA}, previewNow, 7, 3, ErrPreviewExpired},
		{"unknown version prefix", "v2." + strings.TrimPrefix(good, "v1."), []outbox.Key{previewKeyA}, previewNow, 7, 3, ErrPreviewFormat},
		{"too few parts", "v1.k1.abc", []outbox.Key{previewKeyA}, previewNow, 7, 3, ErrPreviewFormat},
		{"empty", "", []outbox.Key{previewKeyA}, previewNow, 7, 3, ErrPreviewFormat},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := VerifyPreview(c.tok, c.keys, c.at, c.v, c.r)
			if c.wantIs == nil {
				if err != nil {
					t.Fatalf("want ok, got %v", err)
				}
				return
			}
			if !errors.Is(err, c.wantIs) {
				t.Fatalf("want %v, got %v", c.wantIs, err)
			}
		})
	}
}

func TestPreviewTokenOtherSignaturesDoNotVerify(t *testing.T) {
	// A MAC made without the preview context (for example by the outbox signer) must not pass.
	good := mintGood(t)
	parts := strings.Split(good, ".")
	plain := outbox.Sign(previewKeyA.Key, parts[1]+"\n"+parts[2])
	plain = base64.RawURLEncoding.EncodeToString([]byte(plain))
	if _, err := VerifyPreview(strings.Join(parts[:3], ".")+"."+plain, []outbox.Key{previewKeyA}, previewNow, 7, 3); !errors.Is(err, ErrPreviewMAC) {
		t.Fatalf("got %v", err)
	}
}

func TestSignPreviewBackAddress(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"https://mc.example/site", "https://mc.example/site"},
		{"http://localhost:3200/site", ""},
		{"javascript:alert(1)", ""},
		{"", ""},
	} {
		tok, err := SignPreview(previewKeyA, PreviewClaims{Version: 1, Revision: 1, Back: c.in}, previewNow)
		if err != nil {
			t.Fatal(err)
		}
		got, err := VerifyPreview(tok, []outbox.Key{previewKeyA}, previewNow, 1, 1)
		if err != nil || got.Back != c.want {
			t.Errorf("back %q: got %q (%v), want %q", c.in, got.Back, err, c.want)
		}
	}
}

func previewRouter(s *Service, role string) http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{StaffID: "u-" + role, FullName: "Tester", Role: role})))
		})
	})
	Routes(r, s)
	return r
}

func postPreview(h http.Handler) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/site/preview-link", nil))
	return w
}

func TestPreviewLinkPermissionAndNoDraft(t *testing.T) {
	s := &Service{now: func() time.Time { return previewNow }}
	s.WithPreview([]outbox.Key{previewKeyA}, "https://store.example", "https://mc.example")
	s.draftRef = func(context.Context) (int, int, bool, error) { return 0, 0, false, nil }

	if w := postPreview(previewRouter(s, auth.RoleViewer)); w.Code != 403 {
		t.Errorf("viewer: %d %s", w.Code, w.Body)
	}
	w := postPreview(previewRouter(s, auth.RoleOwner))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "NOTHING_TO_PREVIEW") {
		t.Errorf("no draft: %d %s", w.Code, w.Body)
	}
}

func TestPreviewLinkNotSetUp(t *testing.T) {
	s := &Service{now: func() time.Time { return previewNow }}
	s.draftRef = func(context.Context) (int, int, bool, error) { return 1, 1, true, nil }
	if w := postPreview(previewRouter(s, auth.RoleOwner)); w.Code != 503 {
		t.Errorf("no keys: %d %s", w.Code, w.Body)
	}
}

func TestPreviewLinkRateLimited(t *testing.T) {
	s := &Service{now: func() time.Time { return previewNow }}
	s.WithPreview([]outbox.Key{previewKeyA}, "https://store.example", "https://mc.example")
	s.draftRef = func(context.Context) (int, int, bool, error) { return 0, 0, false, nil }
	h := previewRouter(s, auth.RoleOwner)
	var last int
	for i := 0; i < previewMintsPerMin+1; i++ {
		last = postPreview(h).Code
	}
	if last != 429 {
		t.Errorf("after %d tries: %d", previewMintsPerMin+1, last)
	}
}
