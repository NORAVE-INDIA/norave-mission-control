package media

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestKeyLayout(t *testing.T) {
	id := "0190c1a2-0000-7000-8000-000000000001"
	cases := map[string]string{
		QuarantineKey(id):                           "quarantine/" + id,
		MasterKey(id, "png"):                        "masters/" + id + ".png",
		MasterKey(id, "jpg"):                        "masters/" + id + ".jpg",
		VariantKey(id, "v1", "orig", 320):           "media/" + id + "/v1/orig/320.webp",
		VariantKey(id, "v3-0a1b2c3d", "16x9", 1920): "media/" + id + "/v3-0a1b2c3d/16x9/1920.webp",
		ShareKey(id, "v2-ffeeddcc"):                 "media/" + id + "/v2-ffeeddcc/share.jpg",
		PublicURL("https://m.test/", "a/b"):         "https://m.test/a/b",
		PublicURL("https://m.test", "a/b"):          "https://m.test/a/b",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if CacheControl != "public, max-age=31536000, immutable" {
		t.Errorf("cache control %q", CacheControl)
	}
}

// Two attempts at the same version must never share a key prefix.
func TestAttemptTagsAreUniqueAndShaped(t *testing.T) {
	seen := map[string]bool{}
	for range 500 {
		tag := AttemptTag(4)
		if !regexp.MustCompile(`^v4-[0-9a-f]{8}$`).MatchString(tag) {
			t.Fatalf("tag %q", tag)
		}
		if seen[tag] {
			t.Fatalf("tag %q was handed out twice", tag)
		}
		seen[tag] = true
	}
}

func TestCleanFilename(t *testing.T) {
	for in, want := range map[string]string{
		"photo.jpg":            "photo.jpg",
		"  spaced name.png  ":  "spaced name.png",
		"../../etc/passwd.png": "passwd.png",
		`C:\Users\me\hat.webp`: "hat.webp",
		"a/b/c/d.jpg":          "d.jpg",
		"bad\x00name\n.png":    "badname.png",
		"":                     "",
		"   ":                  "",
		"/":                    "",
		"..":                   "..",
		"emoji \U0001F3A9.png": "emoji \U0001F3A9.png",
	} {
		if got := cleanFilename(in); got != want {
			t.Errorf("cleanFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanAlt(t *testing.T) {
	if got, msg := cleanAlt("  A hat\x00 on a table "); got != "A hat on a table" || msg != "" {
		t.Errorf("got %q %q", got, msg)
	}
	for _, bad := range []string{"", "   ", "\t\n", strings.Repeat("a", 251)} {
		if _, msg := cleanAlt(bad); msg == "" {
			t.Errorf("%q should be refused", bad)
		}
	}
	if _, msg := cleanAlt(strings.Repeat("é", 250)); msg != "" {
		t.Errorf("250 characters is allowed, got %q", msg)
	}
}

func TestIsLongRoute(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"POST", "/v1/media/abc/confirm", true},
		{"PATCH", "/v1/media/abc", true},
		{"POST", "/v1/media/uploads", false},
		{"GET", "/v1/media/abc", false},
		{"DELETE", "/v1/media/abc", false},
		{"POST", "/v1/media/abc/restore", false},
		{"PATCH", "/v1/media/abc/confirm", false},
		{"POST", "/v1/media//confirm", false},
		{"POST", "/v1/team/abc/confirm", false},
		{"PATCH", "/v1/media/", false},
	} {
		if got := IsLongRoute(httptest.NewRequest(c.method, c.path, nil)); got != c.want {
			t.Errorf("%s %s = %v, want %v", c.method, c.path, got, c.want)
		}
	}
}

func TestParseList(t *testing.T) {
	q, p := parseList(httptest.NewRequest("GET", "/v1/media?page=3&size=96&q=%20hat%20&sort=name&view=trash", nil))
	if p != nil || q.Page != 3 || q.Size != 96 || q.Q != "hat" || q.Sort != "name" || q.View != "trash" {
		t.Fatalf("got %+v %v", q, p)
	}
	q, p = parseList(httptest.NewRequest("GET", "/v1/media", nil))
	if p != nil || q.Page != 1 || q.Size != 24 || q.Sort != "newest" || q.View != "library" {
		t.Fatalf("defaults %+v %v", q, p)
	}
	for _, bad := range []string{"page=0", "page=-1", "page=1.5", "page=100001", "size=25", "size=0", "sort=x", "view=x"} {
		if _, p := parseList(httptest.NewRequest("GET", "/v1/media?"+bad, nil)); p == nil || p.Status != 400 {
			t.Errorf("%s should be refused", bad)
		}
	}
}

func TestLikeEscape(t *testing.T) {
	if got := likeEscape(`50%_off\x`); got != `50\%\_off\\x` {
		t.Fatalf("got %q", got)
	}
}

// asRole runs next as a signed in person of the role.
func asRole(role string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), &auth.Principal{StaffID: "0190c1a2-0000-7000-8000-000000000001", FullName: "Test", Role: role})))
	})
}

func TestRoutesWithoutStorageAnswer503AfterPermissions(t *testing.T) {
	for _, c := range []struct {
		role, method, path string
		want               int
		code               string
	}{
		{"editor", "GET", "/media", 503, "MEDIA_NOT_CONFIGURED"},
		{"viewer", "GET", "/media", 503, "MEDIA_NOT_CONFIGURED"},
		{"editor", "POST", "/media/uploads", 503, "MEDIA_NOT_CONFIGURED"},
		{"viewer", "POST", "/media/uploads", 403, "FORBIDDEN"},
		{"operations", "DELETE", "/media/0190c1a2-0000-7000-8000-000000000001", 403, "FORBIDDEN"},
		{"admin", "DELETE", "/media/0190c1a2-0000-7000-8000-000000000001", 503, "MEDIA_NOT_CONFIGURED"},
		{"", "GET", "/media", 403, "FORBIDDEN"},
	} {
		r := chi.NewRouter()
		r.Use(func(next http.Handler) http.Handler { return asRole(c.role, next) })
		Routes(r, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), `"`+c.code+`"`) {
			t.Errorf("%s %s %s: %d %s", c.role, c.method, c.path, rec.Code, rec.Body.String())
		}
		if c.want == 503 && !strings.Contains(rec.Body.String(), "Media storage is not set up yet.") {
			t.Errorf("message: %s", rec.Body.String())
		}
	}
}

type fakeUsage struct {
	rows int64
	err  error
	got  dbq.UpsertMediaUsageParams
	del  dbq.DeleteMediaUsageParams
}

func (f *fakeUsage) UpsertMediaUsage(_ context.Context, a dbq.UpsertMediaUsageParams) (int64, error) {
	f.got = a
	return f.rows, f.err
}

func (f *fakeUsage) DeleteMediaUsage(_ context.Context, a dbq.DeleteMediaUsageParams) error {
	f.del = a
	return f.err
}

func TestUseAndUnuseValidate(t *testing.T) {
	const id = "0190c1a2-0000-7000-8000-000000000001"
	good := Usage{AssetID: id, Entity: "product", EntityID: id, Field: "main_image", Label: " Product: Classic felt hat, main image "}
	f := &fakeUsage{rows: 1}
	if err := Use(context.Background(), f, good); err != nil {
		t.Fatal(err)
	}
	if f.got.Label != "Product: Classic felt hat, main image" || f.got.Entity != "product" {
		t.Fatalf("stored %+v", f.got)
	}
	for name, mod := range map[string]func(Usage) Usage{
		"bad asset id":  func(u Usage) Usage { u.AssetID = "x"; return u },
		"no entity":     func(u Usage) Usage { u.Entity = " "; return u },
		"no field":      func(u Usage) Usage { u.Field = ""; return u },
		"bad entity id": func(u Usage) Usage { u.EntityID = "nope"; return u },
		"no label":      func(u Usage) Usage { u.Label = ""; return u },
		"long label":    func(u Usage) Usage { u.Label = strings.Repeat("x", MaxUsageLabel+1); return u },
	} {
		if err := Use(context.Background(), &fakeUsage{rows: 1}, mod(good)); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}
	if err := Use(context.Background(), &fakeUsage{rows: 0}, good); !errors.Is(err, ErrNotUsable) {
		t.Errorf("zero rows = not usable, got %v", err)
	}
	boom := errors.New("boom")
	if err := Use(context.Background(), &fakeUsage{err: boom}, good); !errors.Is(err, boom) {
		t.Errorf("database error: %v", err)
	}
	if err := Unuse(context.Background(), f, good); err != nil || f.del.Field != "main_image" {
		t.Fatalf("unuse: %v %+v", err, f.del)
	}
	if err := Unuse(context.Background(), f, Usage{AssetID: "x"}); err == nil {
		t.Error("unuse with a bad id should be refused")
	}
}

type fakeStale struct {
	ids    []string
	failed []string
	err    error
}

func (f *fakeStale) ListStalePendingMedia(_ context.Context, a dbq.ListStalePendingMediaParams) ([]string, error) {
	if a.MaxRows != CleanupBatch {
		return nil, errors.New("wrong batch")
	}
	return f.ids, f.err
}

func (f *fakeStale) MarkMediaFailed(_ context.Context, a dbq.MarkMediaFailedParams) error {
	f.failed = append(f.failed, a.ID+":"+*a.Reason)
	return nil
}

type fakeDeleter struct {
	deleted []string
	failOn  string
}

func (f *fakeDeleter) Delete(_ context.Context, bucket, key string) error {
	if key == f.failOn {
		return errors.New("storage down")
	}
	f.deleted = append(f.deleted, bucket+"/"+key)
	return nil
}

func TestCleanupPending(t *testing.T) {
	q := &fakeStale{ids: []string{"a", "b", "c"}}
	st := &fakeDeleter{failOn: QuarantineKey("b")}
	res, err := CleanupPending(context.Background(), q, st, "private", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if res.Ended != 2 || res.Failed != 1 {
		t.Fatalf("result %+v", res)
	}
	if strings.Join(st.deleted, ",") != "private/quarantine/a,private/quarantine/c" {
		t.Fatalf("deleted %v", st.deleted)
	}
	if len(q.failed) != 2 || q.failed[0] != "a:The upload was never finished." {
		t.Fatalf("marked %v", q.failed)
	}
	boom := errors.New("db down")
	if _, err := CleanupPending(context.Background(), &fakeStale{err: boom}, st, "private", time.Now()); !errors.Is(err, boom) {
		t.Fatalf("list error: %v", err)
	}
}

func TestPlaces(t *testing.T) {
	if places(1) != "1 place" || places(2) != "2 places" || places(12) != "12 places" {
		t.Fatal("places wording")
	}
}

func TestThumbKey(t *testing.T) {
	vs := []VariantInfo{
		{Ratio: "1x1", Width: 320, Key: "sq320"}, {Ratio: "orig", Width: 640, Key: "o640"}, {Ratio: "orig", Width: 320, Key: "o320"},
	}
	if got := thumbKey(vs); got != "o320" {
		t.Fatalf("got %q", got)
	}
	if got := thumbKey([]VariantInfo{{Ratio: "orig", Width: 100, Key: "o100"}, {Ratio: "orig", Width: 90, Key: "o90"}}); got != "o90" {
		t.Fatalf("small source: %q", got)
	}
	if thumbKey(nil) != "" {
		t.Fatal("no variants, no thumb")
	}
}
