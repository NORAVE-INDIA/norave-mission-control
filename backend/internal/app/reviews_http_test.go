package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/reviews"
)

// Reviews (Phase 8b) through the real router and database. The store's migrator makes a delivered test order, its
// buyer and a waiting review with a photo; every role reads it and its photo, it is news for the people who answer
// reviews, and only owners, admins and editors answer it, through the store, audited.
func TestReviewsHTTP(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make a reviewed test order")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	// The team first: a person's news starts the day they joined.
	owner, editor := e.join(auth.RoleOwner), e.join(auth.RoleEditor)
	ops, finance, viewer := e.join(auth.RoleOperations), e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	email := e.prefix + randHex(4) + "@example.invalid"
	var customer, order, line, review string
	var seen time.Time
	if err := store.QueryRow(ctx, `INSERT INTO commerce.customers (email, full_name) VALUES ($1::citext, 'Aarav Test Mehta') RETURNING id::text`, email).Scan(&customer); err != nil {
		t.Fatalf("the buyer: %v", err)
	}
	// The buyer goes at the end and takes the review and its photo with them; the test order stays, as orders do.
	t.Cleanup(func() {
		_, _ = store.Exec(context.Background(), `DELETE FROM commerce.customers WHERE id = $1::uuid`, customer)
	})
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, customer_id, status, subtotal_paise, total_paise, is_test, paid_at, delivered_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1, $2::uuid, 'delivered', 149900, 149900, true, now() - interval '5 days', now() - interval '1 day', 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
	  RETURNING id::text`, email, customer).Scan(&order); err != nil {
		t.Fatalf("make a delivered test order: %v", err)
	}
	if err := store.QueryRow(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, colour, unit_price_paise, quantity, line_total_paise, dispatch_by)
	  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 'Brown', 149900, 1, 149900, current_date) RETURNING id::text`, order).Scan(&line); err != nil {
		t.Fatalf("its line: %v", err)
	}
	if err := store.QueryRow(ctx, `INSERT INTO commerce.reviews (order_line_id, order_id, customer_id, product_id, stars, body)
	  VALUES ($1::uuid, $2::uuid, $3::uuid, uuidv7(), 4, 'Soft leather and the buckle sits flat.') RETURNING id::text, updated_at`, line, order, customer).Scan(&review, &seen); err != nil {
		t.Fatalf("the review: %v", err)
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewGray(image.Rect(0, 0, 64, 48)), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec(ctx, `INSERT INTO commerce.review_photos (review_id, position, image) VALUES ($1::uuid, 1, $2)`, review, photo.Bytes()); err != nil {
		t.Fatalf("its photo: %v", err)
	}

	everyone := map[string]*person{"owner": owner, "editor": editor, "operations": ops, "finance": finance, "viewer": viewer}
	answer := "/v1/reviews/" + review

	t.Run("every role reads it under Waiting, narrowed to its order, with its photo", func(t *testing.T) {
		for role, p := range everyone {
			r := p.b.get("/v1/reviews?tab=waiting&order=" + order)
			mustCode(t, role+" list", r, 200, "")
			list := r.arr("reviews")
			if len(list) != 1 {
				t.Fatalf("%s sees %d reviews: %s", role, len(list), r.body)
			}
			m := list[0].(map[string]any)
			if m["id"] != review || m["first_name"] != "Aarav" || m["piece"] != "Test Belt" || m["photos"] != float64(1) || m["test"] != true || m["went_back"] != false {
				t.Errorf("%s reads %v", role, m)
			}
			ph := p.b.get(answer + "/photos/1")
			if ph.code != 200 || ph.header.Get("Content-Type") != "image/jpeg" || !bytes.Equal(ph.body, photo.Bytes()) {
				t.Errorf("%s photo: %d %s", role, ph.code, ph.header.Get("Content-Type"))
			}
		}
		if r := owner.b.get("/v1/reviews?tab=shown&order=" + order); len(r.arr("reviews")) != 0 || !strings.Contains(string(r.body), `"waiting":1`) {
			t.Errorf("shown tab or counts: %s", r.body)
		}
		mustCode(t, "a tab that is not there", owner.b.get("/v1/reviews?tab=deleted"), 400, "VALIDATION")
		mustCode(t, "a broken order link", owner.b.get("/v1/reviews?order=nope"), 400, "VALIDATION")
		mustCode(t, "a photo that is not there", owner.b.get(answer+"/photos/2"), 404, "REVIEW_NOT_FOUND")
		mustCode(t, "a place that cannot be", owner.b.get(answer+"/photos/9"), 404, "")
	})

	t.Run("the search bar finds it by a misspelt piece, the first name and the words, for every role, never showing the words", func(t *testing.T) {
		var number string
		if err := store.QueryRow(ctx, `SELECT number FROM commerce.orders WHERE id = $1::uuid`, order).Scan(&number); err != nil {
			t.Fatal(err)
		}
		want := "Test Belt | 4 stars · Waiting · " + number + " · Aarav | /reviews?tab=all&order=" + order
		for role, p := range map[string]*person{"finance": finance, "viewer": viewer} {
			for _, q := range []string{"Test Blet", "Aarav", "buckle sits flat"} {
				r := p.b.get("/v1/search?q=" + url.QueryEscape(q))
				mustCode(t, role+" searches "+q, r, 200, "")
				var out struct {
					Groups []struct {
						Kind string                                       `json:"kind"`
						Hits []struct{ ID, Title, Subtitle, Href string } `json:"hits"`
					} `json:"groups"`
				}
				if err := json.Unmarshal(r.body, &out); err != nil {
					t.Fatal(err)
				}
				got := ""
				for _, g := range out.Groups {
					for _, h := range g.Hits {
						if g.Kind == "reviews" && h.ID == review {
							got = h.Title + " | " + h.Subtitle + " | " + h.Href
						}
					}
				}
				if got != want {
					t.Errorf("%s searching %q found %q, want %q", role, q, got, want)
				}
			}
		}
	})
	t.Run("it is news for the people who answer reviews", func(t *testing.T) {
		hasNews := func(p *person) bool {
			for _, it := range p.b.get("/v1/news").arr("items") {
				if m := it.(map[string]any); m["kind"] == "review_new" && m["row"] == review {
					return true
				}
			}
			return false
		}
		for role, p := range map[string]*person{"owner": owner, "editor": editor} {
			if !hasNews(p) {
				t.Errorf("%s has no news of the review", role)
			}
		}
		for role, p := range map[string]*person{"operations": ops, "finance": finance, "viewer": viewer} {
			if hasNews(p) {
				t.Errorf("%s has news of a review they cannot answer", role)
			}
		}
	})

	t.Run("only owners, admins and editors answer, with a reason to hide", func(t *testing.T) {
		for role, p := range map[string]*person{"operations": ops, "finance": finance, "viewer": viewer} {
			if r := p.b.post(answer, map[string]any{"action": "approve", "seen": seen}); r.code != 403 {
				t.Errorf("%s approve: %d %s, want 403", role, r.code, r.body)
			}
		}
		r := editor.b.post(answer, map[string]any{"action": "hide", "seen": seen})
		mustCode(t, "hide without a reason", r, 422, "VALIDATION")
		if r.field("reason") == "" {
			t.Errorf("the reason field is not named: %s", r.body)
		}
		mustCode(t, "approve without the version read", editor.b.post(answer, map[string]any{"action": "approve"}), 422, "VALIDATION")
		mustCode(t, "a reply too long", editor.b.post(answer, map[string]any{"action": "reply", "reply": strings.Repeat("a", 601)}), 422, "VALIDATION")
		mustCode(t, "an unknown step", editor.b.post(answer, map[string]any{"action": "delete"}), 422, "")
	})

	t.Run("an answer goes to the store, is audited, and a changed review is said in words", func(t *testing.T) {
		var asked []string
		code := http.StatusOK
		fake := func(_ context.Context, path string, body []byte) (int, []byte, error) {
			asked = append(asked, path+" "+string(body))
			return code, []byte(`{"done":true}`), nil
		}
		s := reviews.NewService(e.pg).WithStore(fake)
		a := reviews.Actor{ID: editor.id, Name: "Test Editor"}
		out, err := s.Decide(ctx, a, strings.ToUpper(review), reviews.Decision{Action: "approve_words", Seen: seen})
		if err != nil || out.State != "shown" {
			t.Fatalf("approve: %+v %v", out, err)
		}
		if len(asked) != 1 || !strings.HasPrefix(asked[0], "/internal/v1/reviews/"+review+"/approve_words ") ||
			!strings.Contains(asked[0], `"actor":"mc:`+editor.id) || !strings.Contains(asked[0], `"seen":"`+seen.Format(time.RFC3339Nano)) {
			t.Errorf("the store was asked: %v", asked)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action = 'review.approved' AND actor_id = $2::uuid`, review, editor.id); n != 1 {
			t.Errorf("audit rows = %d, want 1", n)
		}
		code = http.StatusConflict
		if _, err = s.Decide(ctx, a, review, reviews.Decision{Action: "approve", Seen: seen}); err == nil || !strings.Contains(err.Error(), "changed this review") {
			t.Errorf("a changed review: %v", err)
		}
		code = http.StatusUnprocessableEntity // the store refused it: trying again will not help, so no "try again"
		if _, err = s.Decide(ctx, a, review, reviews.Decision{Action: "approve", Seen: seen}); err == nil || !strings.Contains(err.Error(), "STORE_REFUSED") {
			t.Errorf("a refused answer: %v", err)
		}
	})
}
