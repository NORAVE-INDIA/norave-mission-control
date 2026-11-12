package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestMediaPermissions(t *testing.T) {
	e := newEnv(t)
	viewer := e.join(auth.RoleViewer)
	editor := e.join(auth.RoleEditor)
	ops := e.join(auth.RoleOperations)

	// A viewer may look but not change anything.
	if r := viewer.b.announce("a.png", "image/png", 100); r.code != 403 || r.errCode() != "FORBIDDEN" {
		t.Fatalf("viewer upload: %d %s", r.code, r.body)
	}
	if r := ops.b.announce("a.png", "image/png", 100); r.code != 403 {
		t.Fatalf("operations upload: %d", r.code)
	}
	id := e.upload(editor.b, "ok.png", "image/png", pngBytes(t, 1, 64, 64))
	for _, c := range []struct{ method, path string }{
		{"POST", "/v1/media/" + id + "/confirm"}, {"PATCH", "/v1/media/" + id},
		{"DELETE", "/v1/media/" + id}, {"POST", "/v1/media/" + id + "/restore"},
	} {
		var r *resp
		switch c.method {
		case "PATCH":
			r = viewer.b.patch(c.path, map[string]string{"alt_text": "x"})
		case "DELETE":
			r = viewer.b.del(c.path)
		default:
			r = viewer.b.post(c.path, map[string]string{"alt_text": "x"})
		}
		if r.code != 403 || r.errCode() != "FORBIDDEN" {
			t.Errorf("viewer %s %s: %d %s", c.method, c.path, r.code, r.body)
		}
	}
	for _, p := range []*person{viewer, ops, editor} {
		if r := p.b.get("/v1/media"); r.code != 200 {
			t.Errorf("%s listing media: %d %s", p.role, r.code, r.body)
		}
	}
	if r := e.newBrowser().get("/v1/media"); r.code != 401 || r.errCode() != "UNAUTHENTICATED" {
		t.Errorf("signed out listing: %d %s", r.code, r.body)
	}
	// Changes still need the CSRF token and the website origin.
	if r := editor.b.call("POST", "/v1/media/uploads", map[string]any{"filename": "a.png", "content_type": "image/png", "size_bytes": 10}, noHeader("X-CSRF-Token")); r.code != 403 || r.errCode() != "CSRF_FAILED" {
		t.Errorf("no CSRF token: %d %s", r.code, r.body)
	}
	if r := editor.b.call("POST", "/v1/media/uploads", map[string]any{"filename": "a.png", "content_type": "image/png", "size_bytes": 10}, withHeader("Origin", "https://evil.example")); r.code != 403 || r.errCode() != "BAD_ORIGIN" {
		t.Errorf("bad origin: %d %s", r.code, r.body)
	}
}

func TestMediaUploadRequestChecks(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)

	heic := "iPhone HEIC photos are not supported yet. Share the photo as JPEG and try again."
	plain := "Only JPEG, PNG and WebP images can be uploaded."
	cases := []struct {
		name, file, ctype string
		size              int
		code              int
		errCode, message  string
	}{
		{"svg", "logo.svg", "image/svg+xml", 500, 415, "UNSUPPORTED_TYPE", plain},
		{"html", "page.html", "text/html", 500, 415, "UNSUPPORTED_TYPE", plain},
		{"gif", "x.gif", "image/gif", 500, 415, "UNSUPPORTED_TYPE", plain},
		{"pdf", "x.pdf", "application/pdf", 500, 415, "UNSUPPORTED_TYPE", plain},
		{"exe", "setup.exe", "application/x-msdownload", 500, 415, "UNSUPPORTED_TYPE", plain},
		{"heic by type", "IMG_1.heic", "image/heic", 500, 415, "UNSUPPORTED_TYPE", heic},
		{"heic by name", "IMG_2.HEIC", "application/octet-stream", 500, 415, "UNSUPPORTED_TYPE", heic},
		{"30 MB", "big.jpg", "image/jpeg", 30 * 1024 * 1024, 413, "FILE_TOO_LARGE", "Images can be at most 15 MB."},
		{"one byte over", "big.png", "image/png", 15*1024*1024 + 1, 413, "FILE_TOO_LARGE", "Images can be at most 15 MB."},
		{"empty file", "e.png", "image/png", 0, 400, "VALIDATION", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := ed.b.announce(tc.file, tc.ctype, tc.size)
			if r.code != tc.code || r.errCode() != tc.errCode {
				t.Fatalf("%d %s", r.code, r.body)
			}
			if tc.message != "" && r.str("error", "message") != tc.message {
				t.Fatalf("message %q", r.str("error", "message"))
			}
		})
	}
	// Exactly 15 MB is allowed.
	if r := ed.b.announce("edge.png", "image/png", 15*1024*1024); r.code != 201 {
		t.Fatalf("exactly 15 MB: %d %s", r.code, r.body)
	}
	for _, body := range []map[string]any{
		{"content_type": "image/png", "size_bytes": 10},
		{"filename": "a.png", "size_bytes": 10},
		{"filename": "a.png", "content_type": "image/png"},
		{"filename": "a.png", "content_type": "image/png", "size_bytes": 10, "extra": true},
	} {
		if r := ed.b.post("/v1/media/uploads", body); r.code != 400 {
			t.Errorf("body %v: %d %s", body, r.code, r.body)
		}
	}
	// A file name with folders keeps only its own name, and is never part of a key.
	r := ed.b.announce("../../etc/passwd.png", "image/png", 10)
	if r.code != 201 {
		t.Fatalf("path in name: %d %s", r.code, r.body)
	}
	if strings.Contains(r.str("upload_url"), "passwd") || strings.Contains(r.str("upload_url"), "..") {
		t.Fatalf("the upload address must not carry the file name: %s", r.str("upload_url"))
	}
	if n := e.queryInt(`SELECT count(*) FROM catalog.media_assets WHERE id = $1::uuid AND original_filename = 'passwd.png'`, r.str("id")); n != 1 {
		t.Fatal("the stored file name must be only the file's own name")
	}
}

func TestMediaPendingLimit(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	other := e.join(auth.RoleAdmin)
	for i := range media.MaxPending {
		if r := ed.b.announce(fmt.Sprintf("p%d.png", i), "image/png", 100); r.code != 201 {
			t.Fatalf("upload %d: %d %s", i, r.code, r.body)
		}
	}
	if r := ed.b.announce("one-more.png", "image/png", 100); r.code != 429 || r.errCode() != "TOO_MANY_PENDING" {
		t.Fatalf("21st pending upload: %d %s", r.code, r.body)
	}
	if r := other.b.announce("mine.png", "image/png", 100); r.code != 201 {
		t.Fatalf("another person has their own allowance: %d %s", r.code, r.body)
	}
}

func TestMediaUploadConfirmAndRead(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)

	data := jpegWithGPS(t, 3, 1400, 900)
	ticket := ed.b.announce("Summer Hat.JPG", "image/jpeg", len(data))
	if ticket.code != 201 || ticket.str("id") == "" || ticket.str("upload_url") == "" || ticket.str("expires_at") == "" {
		t.Fatalf("announce: %d %s", ticket.code, ticket.body)
	}
	if h, _ := ticket.json["headers"].(map[string]any); h["Content-Type"] != "image/jpeg" {
		t.Fatalf("headers: %v", ticket.json["headers"])
	}
	id := ticket.str("id")
	if ms.has(memPrivate, media.QuarantineKey(id)) {
		t.Fatal("nothing is uploaded yet")
	}
	if r := ed.b.get("/v1/media/" + id); r.code != 200 || r.str("status") != "pending" {
		t.Fatalf("pending asset: %d %s", r.code, r.body)
	}
	_ = e.send(ticket, data).Body.Close()
	if !ms.has(memPrivate, media.QuarantineKey(id)) {
		t.Fatal("the upload should sit in quarantine")
	}

	// Alt text is required.
	for _, alt := range []string{"", "   ", strings.Repeat("a", 251)} {
		if r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": alt}); r.code != 400 || r.errCode() != "VALIDATION" || r.str("error", "fields", "alt_text") == "" {
			t.Fatalf("alt %q: %d %s", alt, r.code, r.body)
		}
	}
	r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "  A felt hat on a table  "})
	if r.code != 200 {
		t.Fatalf("confirm: %d %s", r.code, r.body)
	}
	if r.str("status") != "ready" || r.str("alt_text") != "A felt hat on a table" || r.str("original_filename") != "Summer Hat.JPG" ||
		r.str("content_type") != "image/jpeg" || r.json["width"] != float64(1400) || r.json["height"] != float64(900) || r.str("uploaded_by_name") != ed.name {
		t.Fatalf("asset: %s", r.body)
	}
	if !regexp.MustCompile(`^https://media\.test/media/`+id+`/v1-[0-9a-f]{8}/orig/320\.webp$`).MatchString(r.str("thumb_url")) ||
		!regexp.MustCompile(`^https://media\.test/media/`+id+`/v1-[0-9a-f]{8}/share\.jpg$`).MatchString(r.str("share_url")) {
		t.Fatalf("urls: %s %s", r.str("thumb_url"), r.str("share_url"))
	}
	variants, _ := r.json["variants"].([]any)
	if len(variants) == 0 {
		t.Fatal("no variants")
	}
	keys, share := e.variantKeys(id)
	if len(keys) != len(variants) {
		t.Fatalf("database holds %d keys for %d variants", len(keys), len(variants))
	}
	ratios := map[string]bool{}
	for _, k := range keys {
		o, ok := ms.object(memPublic, k)
		if !ok || o.contentType != "image/webp" || o.cacheControl != media.CacheControl || !bytes.HasPrefix(o.data, []byte("RIFF")) {
			t.Fatalf("variant %s: stored %v, type %q, cache %q", k, ok, o.contentType, o.cacheControl)
		}
		ratios[strings.Split(k, "/")[3]] = true
		if bytes.Contains(o.data, []byte("NORAVE-SECRET-CAMERA")) {
			t.Fatalf("variant %s kept the camera metadata", k)
		}
	}
	for _, want := range []string{"orig", "1x1", "4x5", "16x9"} {
		if !ratios[want] {
			t.Errorf("no %s variants", want)
		}
	}
	so, ok := ms.object(memPublic, share)
	if !ok || so.contentType != "image/jpeg" || so.cacheControl != media.CacheControl || bytes.Contains(so.data, []byte("NORAVE-SECRET-CAMERA")) {
		t.Fatalf("share picture: %v %q", ok, so.contentType)
	}
	if ms.has(memPrivate, media.QuarantineKey(id)) {
		t.Fatal("the quarantined file must be gone after confirm")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.uploaded' AND entity_id = $1 AND actor_id = $2::uuid`, id, ed.id) != 1 {
		t.Fatal("confirm must be audited as media.uploaded")
	}
	// A second confirm of the same image just returns it.
	if again := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Something else"}); again.code != 200 || again.str("alt_text") != "A felt hat on a table" {
		t.Fatalf("second confirm: %d %s", again.code, again.body)
	}

	// Reading.
	get := ed.b.get("/v1/media/" + id)
	if get.code != 200 || get.str("id") != id || len(get.json["usages"].([]any)) != 0 || get.json["crops"] == nil {
		t.Fatalf("get: %d %s", get.code, get.body)
	}
	list := ed.b.get("/v1/media")
	items, _ := list.json["items"].([]any)
	if list.code != 200 || list.json["page"] != float64(1) || list.json["size"] != float64(24) || list.json["total"] != float64(1) || len(items) != 1 {
		t.Fatalf("list: %d %s", list.code, list.body)
	}
	item := items[0].(map[string]any)
	if item["id"] != id || item["usage_count"] != float64(0) || item["deleted_at"] != nil || item["thumb_url"] == nil {
		t.Fatalf("list item: %v", item)
	}
	if r := ed.b.get("/v1/media/not-a-uuid"); r.code != 404 {
		t.Fatalf("bad id: %d", r.code)
	}
	if r := ed.b.get("/v1/media/0190c1a2-0000-7000-8000-000000000001"); r.code != 404 || r.errCode() != "NOT_FOUND" {
		t.Fatalf("unknown id: %d %s", r.code, r.body)
	}
}

func TestMediaAcceptsPNGAndWebP(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	for i, c := range []struct {
		name, ctype string
		data        []byte
		want        string
	}{
		{"a.png", "image/png", pngBytes(t, 10, 500, 500), "image/png"},
		{"b.webp", "image/webp", webpBytes(t, 11, 640, 480), "image/webp"},
		// The declared type is not trusted: a JPEG announced as PNG is stored as what it is.
		{"c.png", "image/png", jpegBytes(t, 12, 300, 200), "image/jpeg"},
	} {
		r := e.addImage(ed.b, c.name, c.ctype, c.data, fmt.Sprintf("Picture %d", i))
		if r.str("content_type") != c.want {
			t.Errorf("%s stored as %s, want %s", c.name, r.str("content_type"), c.want)
		}
	}
}

func TestMediaRejectsDisguisedFiles(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)

	exe := append([]byte("MZ\x90\x00\x03\x00\x00\x00\x04\x00\x00\x00\xff\xff\x00\x00"), make([]byte, 2048)...)
	exe[0x3c] = 0x80
	copy(exe[0x80:], "PE\x00\x00")
	cases := []struct {
		name, file string
		data       []byte
		status     int
		code       string
	}{
		{"exe renamed to jpg", "holiday.jpg", exe, 415, "UNSUPPORTED_TYPE"},
		{"svg with a script", "logo.png", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 415, "UNSUPPORTED_TYPE"},
		{"html", "photo.jpg", []byte("<html><script>alert(1)</script></html>"), 415, "UNSUPPORTED_TYPE"},
		{"cut off jpeg", "cut.jpg", jpegBytes(t, 1, 100, 100)[:40], 422, "INVALID_IMAGE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := e.upload(ed.b, tc.file, "image/jpeg", tc.data)
			r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Not what it says"})
			if r.code != tc.status || r.errCode() != tc.code {
				t.Fatalf("%d %s", r.code, r.body)
			}
			if ms.has(memPrivate, media.QuarantineKey(id)) {
				t.Fatal("a refused file must be removed from quarantine")
			}
			if ms.count(memPublic, "media/"+id) != 0 {
				t.Fatal("a refused file must produce no variants")
			}
			get := ed.b.get("/v1/media/" + id)
			if get.str("status") != "failed" || get.str("failure_reason") != r.str("error", "message") {
				t.Fatalf("asset after refusal: %s", get.body)
			}
			// The failed upload never shows in the library and cannot be confirmed again.
			if again := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Try again"}); again.code != 422 || again.errCode() != "UPLOAD_FAILED" {
				t.Fatalf("confirm after failure: %d %s", again.code, again.body)
			}
		})
	}
	if list := ed.b.get("/v1/media"); list.json["total"] != float64(0) {
		t.Fatalf("failed uploads must not be listed: %s", list.body)
	}
}

func TestMediaConfirmChecksTheStoredObject(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)

	// Nothing uploaded yet: UPLOAD_MISSING, and the upload can still be finished.
	good := pngBytes(t, 20, 200, 200)
	ticket := ed.b.announce("late.png", "image/png", len(good))
	id := ticket.str("id")
	if r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Late"}); r.code != 422 || r.errCode() != "UPLOAD_MISSING" {
		t.Fatalf("missing: %d %s", r.code, r.body)
	}
	_ = e.send(ticket, good).Body.Close()
	if r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Late"}); r.code != 200 {
		t.Fatalf("confirm after the upload arrived: %d %s", r.code, r.body)
	}

	// The stored size must equal the announced size.
	ticket = ed.b.announce("liar.png", "image/png", 1000)
	id = ticket.str("id")
	_ = ms.Put(context.Background(), memPrivate, media.QuarantineKey(id), pngBytes(t, 21, 300, 300), "", "")
	if r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Wrong size"}); r.code != 422 || r.errCode() != "UPLOAD_MISMATCH" {
		t.Fatalf("size mismatch: %d %s", r.code, r.body)
	}
	if ms.has(memPrivate, media.QuarantineKey(id)) {
		t.Fatal("a mismatched file must be removed")
	}
	// A stored object over 15 MB is refused even when the announcement said otherwise.
	ticket = ed.b.announce("huge.png", "image/png", 1000)
	id = ticket.str("id")
	_ = ms.Put(context.Background(), memPrivate, media.QuarantineKey(id), make([]byte, 15*1024*1024+1), "", "")
	if r := ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Huge"}); r.code != 413 || r.errCode() != "FILE_TOO_LARGE" {
		t.Fatalf("oversized object: %d %s", r.code, r.body)
	}
	// Only the person who started an upload may confirm it.
	other := e.join(auth.RoleAdmin)
	ticket = ed.b.announce("mine.png", "image/png", len(good))
	_ = e.send(ticket, good).Body.Close()
	if r := other.b.post("/v1/media/"+ticket.str("id")+"/confirm", map[string]string{"alt_text": "Not mine"}); r.code != 404 {
		t.Fatalf("someone else's upload: %d %s", r.code, r.body)
	}
}

func TestMediaDuplicateIsRefused(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	admin := e.join(auth.RoleAdmin)
	ms := e.store.(*memStore)

	data := pngBytes(t, 30, 320, 240)
	first := e.addImage(ed.b, "one.png", "image/png", data, "First copy")
	id := e.upload(admin.b, "two.png", "image/png", data)
	r := admin.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Second copy"})
	if r.code != 409 || r.errCode() != "DUPLICATE" || r.str("error", "fields", "existing_id") != first.str("id") {
		t.Fatalf("duplicate: %d %s", r.code, r.body)
	}
	if get := admin.b.get("/v1/media/" + id); get.str("status") != "failed" {
		t.Fatalf("the duplicate must be marked failed: %s", get.body)
	}
	if ms.has(memPrivate, media.QuarantineKey(id)) || ms.count(memPublic, "media/"+id) != 0 {
		t.Fatal("a duplicate must leave no objects behind")
	}
	// Once the first is in the trash the same picture may come in again.
	if r := ed.b.del("/v1/media/" + first.str("id")); r.code != 204 {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	again := e.addImage(admin.b, "three.png", "image/png", data, "Third copy")
	// And now the old one cannot come back from the trash.
	if r := ed.b.post("/v1/media/"+first.str("id")+"/restore", nil); r.code != 409 || r.errCode() != "DUPLICATE" {
		t.Fatalf("restoring a duplicate: %d %s", r.code, r.body)
	}
	_ = again
}

func TestMediaUpdateAltAndCrops(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)

	a := e.addImage(ed.b, "wide.png", "image/png", pngBytes(t, 40, 1600, 800), "A wide picture")
	id := a.str("id")
	v1keys, v1share := e.variantKeys(id)

	// Alt text alone changes nothing in storage.
	r := ed.b.patch("/v1/media/"+id, map[string]any{"alt_text": " A nicer description "})
	if r.code != 200 || r.str("alt_text") != "A nicer description" {
		t.Fatalf("alt: %d %s", r.code, r.body)
	}
	if keys, _ := e.variantKeys(id); strings.Join(keys, ",") != strings.Join(v1keys, ",") {
		t.Fatal("an alt text change must not make new variants")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.updated' AND entity_id = $1 AND before->>'alt_text' = 'A wide picture' AND after->>'alt_text' = 'A nicer description'`, id) != 1 {
		t.Fatal("the alt text change must be audited with before and after")
	}
	for _, body := range []map[string]any{{}, {"alt_text": ""}, {"alt_text": "  "}, {"alt_text": strings.Repeat("x", 251)}, {"nothing": 1}} {
		if r := ed.b.patch("/v1/media/"+id, body); r.code != 400 {
			t.Errorf("patch %v: %d %s", body, r.code, r.body)
		}
	}

	// A crop moves every variant to version 2 and removes version 1.
	crop := map[string]any{"x": 0.25, "y": 0, "w": 0.5, "h": 1}
	r = ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"1x1": crop}})
	if r.code != 200 {
		t.Fatalf("crop: %d %s", r.code, r.body)
	}
	crops, _ := r.json["crops"].(map[string]any)
	if _, ok := crops["1x1"]; !ok || len(crops) != 1 {
		t.Fatalf("crops in answer: %v", r.json["crops"])
	}
	v2keys, v2share := e.variantKeys(id)
	if len(v2keys) == 0 || !strings.Contains(v2keys[0], "/v2-") || !strings.Contains(v2share, "/v2-") {
		t.Fatalf("new keys: %v %s", v2keys, v2share)
	}
	for _, k := range v2keys {
		if !ms.has(memPublic, k) {
			t.Errorf("new variant %s missing", k)
		}
	}
	if !ms.has(memPublic, v2share) {
		t.Error("new share picture missing")
	}
	for _, k := range append(v1keys, v1share) {
		if ms.has(memPublic, k) {
			t.Errorf("old object %s should be removed", k)
		}
	}
	if e.queryInt(`SELECT variant_version FROM catalog.media_assets WHERE id = $1::uuid`, id) != 2 {
		t.Fatal("version should be 2")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.updated' AND entity_id = $1 AND after->'crops'->'1x1'->>'w' = '0.5'`, id) != 1 {
		t.Fatal("the crop change must be audited")
	}
	// The same crop again is no change.
	if r := ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"1x1": crop}}); r.code != 200 || e.queryInt(`SELECT variant_version FROM catalog.media_assets WHERE id = $1::uuid`, id) != 2 {
		t.Fatalf("an unchanged crop must not make a new version: %d", r.code)
	}
	// Bad crops.
	for name, body := range map[string]map[string]any{
		"1x1 outside":      {"1x1": map[string]any{"x": 0.8, "y": 0, "w": 0.5, "h": 1}},
		"wrong shape":      {"1x1": map[string]any{"x": 0, "y": 0, "w": 1, "h": 1}},
		"unknown ratio":    {"3x2": map[string]any{"x": 0, "y": 0, "w": 1, "h": 1}},
		"orig":             {"orig": map[string]any{"x": 0, "y": 0, "w": 1, "h": 1}},
		"empty rectangle":  {"4x5": map[string]any{"x": 0, "y": 0, "w": 0, "h": 0}},
		"negative":         {"4x5": map[string]any{"x": -0.1, "y": 0, "w": 0.4, "h": 1}},
		"missing a number": {"4x5": map[string]any{"x": 0, "y": 0, "w": 0.4}},
	} {
		if r := ed.b.patch("/v1/media/"+id, map[string]any{"crops": body}); r.code != 400 || r.errCode() != "VALIDATION" {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	if e.queryInt(`SELECT variant_version FROM catalog.media_assets WHERE id = $1::uuid`, id) != 2 {
		t.Fatal("refused crops must not change the version")
	}
	// A second ratio, then reset the first with null.
	r = ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"16x9": map[string]any{"x": 0.1, "y": 0.05, "w": 0.8, "h": 0.9}}})
	if r.code != 200 || len(r.json["crops"].(map[string]any)) != 2 {
		t.Fatalf("second crop: %d %s", r.code, r.body)
	}
	r = ed.b.patch("/v1/media/"+id, map[string]any{"crops": map[string]any{"1x1": nil}})
	if rest, _ := r.json["crops"].(map[string]any); r.code != 200 || len(rest) != 1 || rest["16x9"] == nil {
		t.Fatalf("a reset removes only that ratio's crop: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT variant_version FROM catalog.media_assets WHERE id = $1::uuid`, id) != 4 {
		t.Fatal("a reset is a crop change")
	}
	// Trashed or unknown images cannot be edited.
	_ = ed.b.del("/v1/media/" + id)
	if r := ed.b.patch("/v1/media/"+id, map[string]any{"alt_text": "Nope"}); r.code != 404 {
		t.Fatalf("editing a trashed image: %d", r.code)
	}
}

func TestMediaDeleteRestoreAndUsage(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)
	ctx := context.Background()

	a := e.addImage(ed.b, "used.png", "image/png", pngBytes(t, 50, 400, 400), "A used picture")
	id := a.str("id")
	other := e.addImage(ed.b, "free.png", "image/png", pngBytes(t, 51, 400, 400), "A free picture")

	// The helper that later steps use. It runs inside the caller's transaction in real use.
	q := dbq.New(e.pool)
	product := "0190c1a2-0000-7000-8000-0000000000aa"
	section := "0190c1a2-0000-7000-8000-0000000000bb"
	for _, u := range []media.Usage{
		{AssetID: id, Entity: "product", EntityID: product, Field: "main_image", Label: "Product: Classic felt hat, main image"},
		{AssetID: id, Entity: "page_section", EntityID: section, Field: "hero", Label: "Home page: hero"},
	} {
		if err := media.Use(ctx, q, u); err != nil {
			t.Fatalf("use: %v", err)
		}
	}
	// Recording a place twice keeps one row and updates its label.
	if err := media.Use(ctx, q, media.Usage{AssetID: id, Entity: "product", EntityID: product, Field: "main_image", Label: "Product: Classic felt hat, main picture"}); err != nil {
		t.Fatal(err)
	}
	get := ed.b.get("/v1/media/" + id)
	usages, _ := get.json["usages"].([]any)
	if len(usages) != 2 || get.json["usage_count"] != float64(2) {
		t.Fatalf("usages: %s", get.body)
	}
	if list := ed.b.get("/v1/media?q=used"); list.json["items"].([]any)[0].(map[string]any)["usage_count"] != float64(2) {
		t.Fatalf("usage count in the list: %s", list.body)
	}

	r := ed.b.del("/v1/media/" + id)
	if r.code != 409 || r.errCode() != "MEDIA_IN_USE" || r.str("error", "message") != "This image is used in 2 places." {
		t.Fatalf("delete used: %d %s", r.code, r.body)
	}
	if got := r.str("error", "fields", "usages"); got != "Home page: hero\nProduct: Classic felt hat, main picture" {
		t.Fatalf("usages text %q", got)
	}
	if r := ed.b.del("/v1/media/" + id + "?force=maybe"); r.code != 400 {
		t.Fatalf("bad force: %d", r.code)
	}
	if r := ed.b.del("/v1/media/" + id + "?force=true"); r.code != 204 {
		t.Fatalf("forced delete: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.deleted' AND entity_id = $1 AND after->>'forced' = 'true'`, id) != 1 {
		t.Fatal("a forced delete must be audited as forced")
	}
	// A trashed image cannot be used again, but its files stay.
	if err := media.Use(ctx, q, media.Usage{AssetID: id, Entity: "product", EntityID: product, Field: "gallery", Label: "Product: gallery"}); !errors.Is(err, media.ErrNotUsable) {
		t.Fatalf("using a trashed image: %v", err)
	}
	keys, _ := e.variantKeys(id)
	for _, k := range keys {
		if !ms.has(memPublic, k) {
			t.Fatalf("soft delete must keep %s", k)
		}
	}
	if r := ed.b.del("/v1/media/" + id); r.code != 404 {
		t.Fatalf("deleting twice: %d", r.code)
	}
	lib, trash := ed.b.get("/v1/media"), ed.b.get("/v1/media?view=trash")
	if lib.json["total"] != float64(1) || trash.json["total"] != float64(1) || trash.json["items"].([]any)[0].(map[string]any)["deleted_at"] == nil {
		t.Fatalf("library %s trash %s", lib.body, trash.body)
	}
	if r := ed.b.get("/v1/media/" + id); r.code != 200 || r.json["deleted_at"] == nil {
		t.Fatalf("detail of a trashed image: %d %s", r.code, r.body)
	}
	if r := ed.b.post("/v1/media/"+other.str("id")+"/restore", nil); r.code != 404 {
		t.Fatalf("restoring an image that is not in the trash: %d", r.code)
	}
	back := ed.b.post("/v1/media/"+id+"/restore", nil)
	if back.code != 200 || back.json["deleted_at"] != nil || back.str("id") != id {
		t.Fatalf("restore: %d %s", back.code, back.body)
	}
	if err := media.Unuse(ctx, q, media.Usage{AssetID: id, Entity: "product", EntityID: product, Field: "main_image"}); err != nil {
		t.Fatal(err)
	}
	if err := media.Unuse(ctx, q, media.Usage{AssetID: id, Entity: "page_section", EntityID: section, Field: "hero"}); err != nil {
		t.Fatal(err)
	}
	if r := ed.b.del("/v1/media/" + id); r.code != 204 {
		t.Fatalf("an unused image deletes without a warning: %d %s", r.code, r.body)
	}
	for _, action := range []string{"media.deleted", "media.restored"} {
		if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = $1 AND entity_id = $2 AND actor_id = $3::uuid`, action, id, ed.id) < 1 {
			t.Errorf("no audit row for %s", action)
		}
	}
}

func TestMediaListFiltersSortAndPaging(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)

	names := []struct{ file, alt string }{
		{"b-boots.png", "Brown leather boots"}, {"a-belt.png", "A black belt, 100% leather"},
		{"c-hat.png", "Felt hat with a wide brim"},
	}
	var ids []string
	for i, n := range names {
		ids = append(ids, e.addImage(ed.b, n.file, "image/png", pngBytes(t, 60+i, 100+i, 100), n.alt).str("id"))
		time.Sleep(15 * time.Millisecond)
	}
	order := func(path string) string {
		r := ed.b.get(path)
		if r.code != 200 {
			t.Fatalf("%s: %d %s", path, r.code, r.body)
		}
		var out []string
		for _, it := range r.json["items"].([]any) {
			out = append(out, it.(map[string]any)["original_filename"].(string))
		}
		return strings.Join(out, ",")
	}
	if got := order("/v1/media"); got != "c-hat.png,a-belt.png,b-boots.png" {
		t.Errorf("newest: %s", got)
	}
	if got := order("/v1/media?sort=oldest"); got != "b-boots.png,a-belt.png,c-hat.png" {
		t.Errorf("oldest: %s", got)
	}
	if got := order("/v1/media?sort=name"); got != "a-belt.png,b-boots.png,c-hat.png" {
		t.Errorf("name: %s", got)
	}
	if got := order("/v1/media?q=LEATHER&sort=name"); got != "a-belt.png,b-boots.png" {
		t.Errorf("search alt text: %s", got)
	}
	if got := order("/v1/media?q=c-hat"); got != "c-hat.png" {
		t.Errorf("search file name: %s", got)
	}
	if got := order("/v1/media?q=100%25"); got != "a-belt.png" {
		t.Errorf("a percent sign is searched as text: %s", got)
	}
	if got := order("/v1/media?q=_"); got != "" {
		t.Errorf("an underscore is searched as text: %s", got)
	}
	if got := order("/v1/media?q=nothing+like+this"); got != "" {
		t.Errorf("no match: %s", got)
	}
	if r := ed.b.get("/v1/media?q=nothing"); r.json["total"] != float64(0) || len(r.json["items"].([]any)) != 0 {
		t.Errorf("empty search: %s", r.body)
	}
	if r := ed.b.get("/v1/media?page=2"); r.code != 200 || len(r.json["items"].([]any)) != 0 || r.json["total"] != float64(3) || r.json["page"] != float64(2) {
		t.Errorf("page beyond the end: %s", r.body)
	}
	if r := ed.b.get("/v1/media?size=48"); r.json["size"] != float64(48) {
		t.Errorf("size 48: %s", r.body)
	}
	for _, bad := range []string{"size=10", "size=abc", "page=0", "page=x", "sort=random", "view=all", "q=" + strings.Repeat("a", 101)} {
		if r := ed.b.get("/v1/media?" + bad); r.code != 400 || r.errCode() != "VALIDATION" {
			t.Errorf("%s: %d %s", bad, r.code, r.body)
		}
	}
	_ = ids
}

func TestMediaConcurrentConfirmProcessesOnce(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)

	data := pngBytes(t, 70, 1200, 900)
	id := e.upload(ed.b, "race.png", "image/png", data)
	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = ed.b.post("/v1/media/"+id+"/confirm", map[string]string{"alt_text": "Race"}).code
		}()
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case 409:
		default:
			t.Errorf("unexpected status %d in %v", c, codes)
		}
	}
	if ok == 0 {
		t.Fatalf("one confirm must win: %v", codes)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'media.uploaded' AND entity_id = $1`, id) != 1 {
		t.Fatal("the upload must be audited exactly once")
	}
	if r := ed.b.get("/v1/media/" + id); r.str("status") != "ready" {
		t.Fatalf("final state: %s", r.body)
	}
}

func TestMediaCleanupEndsStaleUploads(t *testing.T) {
	e := newEnv(t)
	ed := e.join(auth.RoleEditor)
	ms := e.store.(*memStore)

	data := pngBytes(t, 80, 100, 100)
	stale := e.upload(ed.b, "old.png", "image/png", data)
	fresh := e.upload(ed.b, "new.png", "image/png", pngBytes(t, 82, 100, 100))
	ready := e.addImage(ed.b, "keep.png", "image/png", pngBytes(t, 81, 100, 100), "Keep").str("id")
	e.exec(`UPDATE catalog.media_assets SET created_at = now() - interval '61 minutes' WHERE id = $1::uuid`, stale)
	e.exec(`UPDATE catalog.media_assets SET created_at = now() - interval '61 minutes' WHERE id = $1::uuid`, ready)

	res, err := media.CleanupPending(context.Background(), dbq.New(e.pool), ms, memPrivate, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if res.Ended < 1 {
		t.Fatalf("result %+v", res)
	}
	if ms.has(memPrivate, media.QuarantineKey(stale)) {
		t.Fatal("the stale quarantine file should be gone")
	}
	if !ms.has(memPrivate, media.QuarantineKey(fresh)) {
		t.Fatal("an upload under an hour old must be left alone")
	}
	status := func(id string) string {
		return ed.b.get("/v1/media/" + id).str("status")
	}
	if status(stale) != "failed" || status(fresh) != "pending" || status(ready) != "ready" {
		t.Fatalf("statuses: stale %s fresh %s ready %s", status(stale), status(fresh), status(ready))
	}
	if r := ed.b.get("/v1/media/" + stale); r.str("failure_reason") != "The upload was never finished." {
		t.Fatalf("reason: %s", r.body)
	}
	// Running it again changes nothing.
	if again, err := media.CleanupPending(context.Background(), dbq.New(e.pool), ms, memPrivate, time.Now()); err != nil || again.Ended != 0 {
		t.Fatalf("second run: %+v %v", again, err)
	}
}
