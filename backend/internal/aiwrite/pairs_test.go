package aiwrite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

const (
	bootsID = "11111111-1111-1111-1111-111111111111"
	beltID  = "22222222-2222-2222-2222-222222222222"
	hatID   = "33333333-3333-3333-3333-333333333333"
)

var pieces = []Candidate{
	{ID: beltID, Name: "Black Croc Belt", Category: "Belts", Description: "Croc embossed\nleather, brass buckle."},
	{ID: hatID, Name: "Desert Hat", Category: "Hats"},
}

func f(v float64) *float64 { return &v }

func TestCleanPicks(t *testing.T) {
	got := cleanPicks([]rawPick{
		{Number: 0, Why: "Not on the list."},
		{Number: 3, Why: "Not on the list."},
		{Number: 1, Why: "Brass to brass."},
		{Number: 1, Why: "The same one again."},
		{Number: 2, Why: "Made in Punjab!"},
	}, pieces, map[string]bool{}, 4, false)
	if len(got) != 2 || got[0].ProductID != beltID || got[0].Why != "Brass to brass." || got[1].ProductID != hatID || got[1].Why != "" || got[0].X != nil {
		t.Fatalf("picks %+v", got)
	}
	// A piece already picked is never offered, and at most most come back.
	if got := cleanPicks([]rawPick{{Number: 1}, {Number: 2}}, pieces, map[string]bool{beltID: true}, 4, false); len(got) != 1 || got[0].ProductID != hatID {
		t.Errorf("already picked: %+v", got)
	}
	if got := cleanPicks([]rawPick{{Number: 1}, {Number: 2}}, pieces, map[string]bool{}, 1, false); len(got) != 1 {
		t.Errorf("at most one: %+v", got)
	}
	// A pin needs a place on the photo.
	got = cleanPicks([]rawPick{{Number: 1, X: f(1.2), Y: f(0.5)}, {Number: 1}, {Number: 2, X: f(0.4), Y: f(0.1)}}, pieces, map[string]bool{}, 4, true)
	if len(got) != 1 || got[0].ProductID != hatID || *got[0].X != 0.4 || *got[0].Y != 0.1 {
		t.Errorf("placed %+v", got)
	}
}

func TestNumberedListIsOneLineEach(t *testing.T) {
	want := "1. Black Croc Belt (Belts): Croc embossed leather, brass buckle.\n2. Desert Hat (Hats)\n"
	if got := numbered(pieces); got != want {
		t.Errorf("got %q", got)
	}
}

func pieceRouter(p PieceIdeas) chi.Router {
	r := chi.NewRouter()
	PieceRoutes(r, p)
	return r
}

func postAs(r chi.Router, path, staff, role, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{StaffID: staff, Role: role}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func ideasOf(t *testing.T, rec *httptest.ResponseRecorder) []Idea {
	t.Helper()
	var out struct{ Ideas []Idea }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("answer %d %s", rec.Code, rec.Body.String())
	}
	return out.Ideas
}

func TestPairIdeasRoute(t *testing.T) {
	answer, _ := json.Marshal(map[string]any{"picks": []rawPick{{Number: 2, Why: "A hat finishes it."}, {Number: 1, Why: "Brass to brass."}}})
	srv, sent := groqAnswering(t, string(answer))
	var skipped string
	r := pieceRouter(PieceIdeas{
		Words: Writer{Key: func(context.Context) (string, error) { return "k", nil }, Groq: Groq{URL: srv.URL}},
		Candidates: func(_ context.Context, skip, _ string) ([]Candidate, error) {
			skipped = skip
			return pieces, nil
		},
		Product: func(_ context.Context, id string) (Facts, error) {
			if id != bootsID {
				return Facts{}, &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "This product does not exist."}
			}
			return Facts{Kind: "product", Name: "Tan Chelsea Boots", SEOTitle: "not needed"}, nil
		},
	})
	path := "/products/" + bootsID + "/pair-ideas"
	for _, role := range []string{"viewer", "operations", "finance"} {
		if rec := postAs(r, path, "pair-"+role, role, `{"have":[]}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s may not ask for ideas: %d", role, rec.Code)
		}
	}
	ideas := ideasOf(t, postAs(r, path, "pair-editor", "editor", `{"have":["`+strings.ToUpper(beltID)+`"]}`))
	if len(ideas) != 1 || ideas[0].ProductID != hatID || ideas[0].Name != "Desert Hat" || ideas[0].Why != "A hat finishes it." {
		t.Fatalf("the editor gets the hat only, the belt is picked already: %+v", ideas)
	}
	if skipped != bootsID {
		t.Errorf("the product itself is never a candidate: skipped %q", skipped)
	}
	ask := (*sent)[0]
	for _, want := range []string{"Tan Chelsea Boots", "1. Black Croc Belt (Belts)", "Choose at most 3."} {
		if !strings.Contains(ask, want) {
			t.Errorf("the ask has no %q", want)
		}
	}
	if strings.Contains(ask, "not needed") {
		t.Error("the search title is not sent")
	}
	full := `{"have":["` + beltID + `","` + hatID + `","` + bootsID + `","44444444-4444-4444-4444-444444444444"]}`
	if rec := postAs(r, path, "pair-owner", "owner", full); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("four picks leave no room: %d", rec.Code)
	}
	if rec := postAs(r, path, "pair-owner2", "owner", `{"have":["nope"]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("a pick that is not a product id: %d", rec.Code)
	}
	if rec := postAs(r, "/products/"+hatID+"/pair-ideas", "pair-owner3", "owner", `{}`); rec.Code != http.StatusNotFound {
		t.Errorf("a product that is not there: %d", rec.Code)
	}
	// With every candidate picked there is nothing to ask Groq.
	calls := len(*sent)
	if ideas := ideasOf(t, postAs(r, path, "pair-admin", "admin", `{"have":["`+beltID+`","`+hatID+`"]}`)); len(ideas) != 0 || len(*sent) != calls {
		t.Errorf("nothing left to choose: %+v, calls %d", ideas, len(*sent)-calls)
	}
}

func TestPinIdeasRoute(t *testing.T) {
	eyes := &fakeVision{answer: `Here: {"picks": [{"number": 1, "x": 0.5, "y": 0.62, "why": "The belt at the waist."}, {"number": 2, "why": "No place."}]}`}
	pics := &fakePictures{}
	var asked string
	r := pieceRouter(PieceIdeas{
		Eyes: eyes, Pictures: pics,
		Candidates: func(_ context.Context, _, look string) ([]Candidate, error) { asked = look; return pieces, nil },
		LookPhoto: func(_ context.Context, id string) (string, error) {
			if id != "look-1" {
				return "", &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "This look does not exist."}
			}
			return "m1", nil
		},
	})
	for _, role := range []string{"viewer", "operations", "finance"} {
		if rec := postAs(r, "/looks/look-1/pin-ideas", "pin-"+role, role, `{"have":[]}`); rec.Code != http.StatusForbidden {
			t.Errorf("%s may not ask for pins: %d", role, rec.Code)
		}
	}
	ideas := ideasOf(t, postAs(r, "/looks/look-1/pin-ideas", "pin-editor", "editor", `{"have":[]}`))
	if len(ideas) != 1 || ideas[0].ProductID != beltID || *ideas[0].X != 0.5 || *ideas[0].Y != 0.62 {
		t.Fatalf("the belt with its place, the hat without one left out: %+v", ideas)
	}
	if asked != "look-1" {
		t.Errorf("the pieces are the ones for the look's side: asked for look %q", asked)
	}
	if pics.asked != "pin-editor/m1" || eyes.side != lookSide {
		t.Errorf("the look's photo is read as the person, at %d: %q %d", lookSide, pics.asked, eyes.side)
	}
	if rec := postAs(r, "/looks/gone/pin-ideas", "pin-owner", "owner", `{}`); rec.Code != http.StatusNotFound {
		t.Errorf("a look that is not there: %d", rec.Code)
	}
	if rec := postAs(r, "/looks/look-1/pin-ideas", "pin-owner2", "owner", `{"have":["`+strings.Repeat(beltID+`","`, 8)+beltID+`"]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("more pins than a look holds: %d", rec.Code)
	}
	eyes.answer = "I cannot help with that."
	if rec := postAs(r, "/looks/look-1/pin-ideas", "pin-owner3", "owner", `{}`); rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "Pin them yourself") {
		t.Errorf("an answer with no picks: %d %s", rec.Code, rec.Body.String())
	}
}
