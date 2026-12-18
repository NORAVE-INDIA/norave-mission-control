package aiwrite

import (
	"context"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/billread"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

type fakePictures struct{ asked string }

func (f *fakePictures) Picture(_ context.Context, staffID, id string) (image.Image, error) {
	f.asked = staffID + "/" + id
	if id != "m1" {
		return nil, &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "This image does not exist."}
	}
	img := image.NewRGBA(image.Rect(0, 0, 2000, 1000))
	img.Set(1, 1, color.Black)
	return img, nil
}

type fakeVision struct {
	answer string
	err    error
	side   int
}

func (f *fakeVision) Ask(_ context.Context, jpeg []byte, _ string) (string, error) {
	if cfg, _, err := image.DecodeConfig(strings.NewReader(string(jpeg))); err == nil {
		f.side = max(cfg.Width, cfg.Height)
	}
	return f.answer, f.err
}

func TestAltRoute(t *testing.T) {
	post := func(eyes *fakeVision, pics *fakePictures, staff, role, body string) *httptest.ResponseRecorder {
		r := chi.NewRouter()
		AltRoutes(r, pics, eyes)
		req := httptest.NewRequest(http.MethodPost, "/ai/alt", strings.NewReader(body))
		req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{StaffID: staff, Role: role}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	pics := &fakePictures{}
	eyes := &fakeVision{answer: `Sure: {"alt": "A tan leather belt with a brass buckle,\n coiled on linen."}`}
	if rec := post(eyes, pics, "alt-viewer", "viewer", `{"media_id":"m1"}`); rec.Code != http.StatusForbidden {
		t.Errorf("a viewer may not describe photos: %d", rec.Code)
	}
	rec := post(eyes, pics, "alt-editor", "editor", `{"media_id":"m1"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"text":"A tan leather belt with a brass buckle, coiled on linen."`) {
		t.Fatalf("an editor gets the sentence on one line: %d %s", rec.Code, rec.Body.String())
	}
	if pics.asked != "alt-editor/m1" {
		t.Errorf("the photo is read as the person asking: %q", pics.asked)
	}
	if eyes.side != altSide {
		t.Errorf("the photo is sent at most %d on its longest side, got %d", altSide, eyes.side)
	}
	if rec := post(eyes, pics, "alt-owner", "owner", `{"media_id":"gone"}`); rec.Code != http.StatusNotFound {
		t.Errorf("a photo that is not there is not found: %d", rec.Code)
	}
	long := &fakeVision{answer: `{"alt": "` + strings.Repeat("A belt. ", 40) + `"}`}
	if rec := post(long, pics, "alt-owner2", "owner", `{"media_id":"m1"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "this field takes 250") {
		t.Errorf("an answer over the limit comes back with the rule it breaks: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(&fakeVision{answer: "no idea"}, pics, "alt-owner3", "owner", `{"media_id":"m1"}`); rec.Code != http.StatusBadGateway {
		t.Errorf("an answer with no sentence is a plain failure: %d", rec.Code)
	}
	if rec := post(&fakeVision{err: billread.ErrNoKey}, pics, "alt-owner4", "owner", `{"media_id":"m1"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Groq key in Integrations") {
		t.Errorf("no key says where to add it: %d %s", rec.Code, rec.Body.String())
	}
}
