package app_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/r2"
)

// memObject is one stored file in the fake bucket.
type memObject struct {
	data         []byte
	contentType  string
	cacheControl string
}

// memStore is an in memory stand in for R2, so most media tests need no network.
type memStore struct {
	mu   sync.Mutex
	objs map[string]memObject // "bucket/key"
}

func newMemStore() *memStore { return &memStore{objs: map[string]memObject{}} }

// mem lets a wrapper around the fake store (see hookStore) be recognised as fake.
func (m *memStore) mem() *memStore { return m }

// fakeOf returns the in memory store behind store, if it is one.
func fakeOf(store media.Store) (*memStore, bool) {
	f, ok := store.(interface{ mem() *memStore })
	if !ok {
		return nil, false
	}
	return f.mem(), true
}

// memUpload stands in for storage's signed upload addresses when the in-memory store is used: an app's PUT (curl in
// real life, upload_photo's inline send on the server) lands in the store, as e.send does for the browser.
type memUpload struct{ store media.Store }

func (m memUpload) RoundTrip(r *http.Request) (*http.Response, error) {
	ms, ok := fakeOf(m.store)
	if !ok || r.Method != http.MethodPut {
		return nil, fmt.Errorf("memUpload: only a PUT into the in-memory store, got %s", r.Method)
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	_ = ms.Put(r.Context(), bucket, key, data, "", "")
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
}

// uploadClient sends PUTs to signed addresses: into the in-memory store, or for real to R2.
func uploadClient(store media.Store) *http.Client {
	if _, ok := fakeOf(store); ok {
		return &http.Client{Transport: memUpload{store}}
	}
	return http.DefaultClient
}

const (
	memPublic  = "test-public"
	memPrivate = "test-private"
)

func (m *memStore) PresignPut(_ context.Context, bucket, key, contentType string, size int64, ttl time.Duration, now time.Time) (r2.Upload, error) {
	return r2.Upload{
		URL:     fmt.Sprintf("https://upload.test/%s/%s?size=%d", bucket, key, size),
		Headers: map[string]string{"Content-Type": contentType}, Expires: now.Add(ttl),
	}, nil
}

func (m *memStore) Head(_ context.Context, bucket, key string) (r2.Info, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.objs[bucket+"/"+key]
	if !ok {
		return r2.Info{}, r2.ErrNotFound
	}
	return r2.Info{Size: int64(len(o.data)), ContentType: o.contentType}, nil
}

func (m *memStore) Get(_ context.Context, bucket, key string, max int64) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.objs[bucket+"/"+key]
	if !ok {
		return nil, r2.ErrNotFound
	}
	if int64(len(o.data)) > max {
		return nil, r2.ErrTooLarge
	}
	return append([]byte(nil), o.data...), nil
}

func (m *memStore) Put(_ context.Context, bucket, key string, body []byte, contentType, cacheControl string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objs[bucket+"/"+key] = memObject{data: append([]byte(nil), body...), contentType: contentType, cacheControl: cacheControl}
	return nil
}

func (m *memStore) Delete(_ context.Context, bucket, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objs, bucket+"/"+key)
	return nil
}

func (m *memStore) has(bucket, key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.objs[bucket+"/"+key]
	return ok
}

func (m *memStore) object(bucket, key string) (memObject, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.objs[bucket+"/"+key]
	return o, ok
}

func (m *memStore) count(bucket, prefix string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for k := range m.objs {
		if strings.HasPrefix(k, bucket+"/"+prefix) {
			n++
		}
	}
	return n
}

// mediaSettings names the buckets: fake ones for the fake store, the real ones for R2.
func mediaSettings(cfg config.Config, store media.Store) media.Settings {
	if _, fake := fakeOf(store); fake {
		return media.Settings{PublicBucket: memPublic, PrivateBucket: memPrivate, PublicBaseURL: "https://media.test"}
	}
	return media.Settings{PublicBucket: cfg.R2Bucket, PrivateBucket: cfg.R2PrivateBucket, PublicBaseURL: cfg.MediaPublicBaseURL}
}

// photo is a distinct picture per seed, so two seeds never share a hash.
func photo(seed, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8((x*255/w + seed*37) % 256), G: uint8((y*255/h + seed*91) % 256), B: uint8(seed * 53 % 256), A: 255})
		}
	}
	return img
}

func pngBytes(t *testing.T, seed, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, photo(seed, w, h)); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func jpegBytes(t *testing.T, seed, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, photo(seed, w, h), &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func webpBytes(t *testing.T, seed, w, h int) []byte {
	t.Helper()
	data, err := process.EncodeWebP(photo(seed, w, h))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// jpegWithGPS is a JPEG that carries EXIF with a camera name and GPS pointer.
func jpegWithGPS(t *testing.T, seed, w, h int) []byte {
	t.Helper()
	base := jpegBytes(t, seed, w, h)
	le := binary.LittleEndian
	var tiff bytes.Buffer
	tiff.WriteString("II")
	_ = binary.Write(&tiff, le, uint16(42))
	_ = binary.Write(&tiff, le, uint32(8))
	maker := []byte("NORAVE-SECRET-CAMERA\x00")
	makeOff := uint32(8 + 2 + 12 + 4)
	_ = binary.Write(&tiff, le, uint16(1))
	for _, v := range []any{uint16(0x010F), uint16(2), uint32(len(maker)), makeOff} {
		_ = binary.Write(&tiff, le, v)
	}
	_ = binary.Write(&tiff, le, uint32(0))
	tiff.Write(maker)
	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	seg := binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(len(payload)+2))
	out := append([]byte{}, base[:2]...)
	out = append(out, seg...)
	out = append(out, payload...)
	return append(out, base[2:]...)
}

// announce tells the API a file is coming and returns the answer.
func (b *browser) announce(name, contentType string, size int) *resp {
	b.e.t.Helper()
	return b.post("/v1/media/uploads", map[string]any{"filename": name, "content_type": contentType, "size_bytes": size})
}

// send plays the browser's PUT to the signed address. With the fake store the
// bytes go straight in; with R2 it is a real HTTP PUT with the signed headers.
func (e *env) send(ticket *resp, data []byte) *http.Response {
	e.t.Helper()
	raw := ticket.str("upload_url")
	if ms, ok := fakeOf(e.store); ok {
		u, err := url.Parse(raw)
		if err != nil {
			e.t.Fatal(err)
		}
		bucket, key, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
		_ = ms.Put(context.Background(), bucket, key, data, "", "")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}
	}
	req, err := http.NewRequest(http.MethodPut, raw, bytes.NewReader(data))
	if err != nil {
		e.t.Fatal(err)
	}
	for k, v := range ticket.json["headers"].(map[string]any) {
		req.Header.Set(k, v.(string))
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

// upload runs announce and send for a good file and returns the new image id.
func (e *env) upload(b *browser, name, contentType string, data []byte) string {
	e.t.Helper()
	t := b.announce(name, contentType, len(data))
	if t.code != 201 {
		e.t.Fatalf("announce %s: %d %s", name, t.code, t.body)
	}
	res := e.send(t, data)
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		e.t.Fatalf("upload %s: HTTP %d", name, res.StatusCode)
	}
	return t.str("id")
}

// addImage takes one picture all the way into the library and returns the
// confirmed asset.
func (e *env) addImage(b *browser, name, contentType string, data []byte, alt string) *resp {
	e.t.Helper()
	id := e.upload(b, name, contentType, data)
	r := b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": alt})
	if r.code != 200 {
		e.t.Fatalf("confirm %s: %d %s", name, r.code, r.body)
	}
	return r
}

// mediaCleanup registers removal of every object the run's images left in the
// buckets. It runs before the rows go, because it reads the keys from them.
func (e *env) mediaCleanup() {
	e.t.Cleanup(func() {
		rows, err := e.mig.Query(context.Background(), `
			SELECT id::text, COALESCE(share_key, ''), COALESCE(master_key, ''), COALESCE((SELECT string_agg(v->>'key', ',') FROM jsonb_array_elements(variants) v), '')
			  FROM catalog.media_assets WHERE uploaded_by IN (SELECT id FROM admin.staff_users WHERE email LIKE $1)`, e.prefix+"%@example.invalid")
		if err != nil {
			e.t.Errorf("media cleanup: %v", err)
			return
		}
		defer rows.Close()
		set := mediaSettings(e.cfg, e.store)
		for rows.Next() {
			var id, share, master, keys string
			if err := rows.Scan(&id, &share, &master, &keys); err != nil {
				e.t.Errorf("media cleanup: %v", err)
				return
			}
			_ = e.store.Delete(context.Background(), set.PrivateBucket, media.QuarantineKey(id))
			if master != "" {
				_ = e.store.Delete(context.Background(), set.PrivateBucket, master)
			}
			for _, k := range append(strings.Split(keys, ","), share) {
				if k != "" {
					_ = e.store.Delete(context.Background(), set.PublicBucket, k)
				}
			}
		}
	})
}

// variantKeys reads the stored keys of an image from the database.
func (e *env) variantKeys(id string) (keys []string, share string) {
	e.t.Helper()
	rows, err := e.mig.Query(context.Background(), `SELECT v->>'key' FROM catalog.media_assets, jsonb_array_elements(variants) v WHERE id = $1::uuid`, id)
	if err != nil {
		e.t.Fatal(err)
	}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			e.t.Fatal(err)
		}
		keys = append(keys, k)
	}
	rows.Close()
	_ = e.mig.QueryRow(context.Background(), `SELECT COALESCE(share_key, '') FROM catalog.media_assets WHERE id = $1::uuid`, id).Scan(&share)
	return keys, share
}

// masterKey reads the stored master key of an image ("" when it has none).
func (e *env) masterKey(id string) string {
	e.t.Helper()
	var k string
	if err := e.mig.QueryRow(context.Background(), `SELECT COALESCE(master_key, '') FROM catalog.media_assets WHERE id = $1::uuid`, id).Scan(&k); err != nil {
		e.t.Fatal(err)
	}
	return k
}
