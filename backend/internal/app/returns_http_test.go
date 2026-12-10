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
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// Returns (5b2) through the real router and database. The store's migrator makes a delivered test order with a
// request to return a damaged piece and its photo; the team sees it under Returns and on the order, the photo only
// for people who see the shopper's details, and only the people who pack and send may answer it, through the store.
func TestReturnsHTTP(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make a delivered test order")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	var order, number string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, delivered_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1, 'delivered', 149900, 149900, true, now() - interval '5 days', now() - interval '1 day', 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
	  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid").Scan(&order); err != nil {
		t.Fatalf("make a delivered test order: %v", err)
	}
	var line string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, colour, unit_price_paise, quantity, line_total_paise, dispatch_by)
	  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 'Brown', 149900, 1, 149900, current_date) RETURNING id::text`, order).Scan(&line); err != nil {
		t.Fatalf("its line: %v", err)
	}
	var request string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.return_requests (order_id) VALUES ($1::uuid) RETURNING id::text, number`, order).Scan(&request, &number); err != nil {
		t.Fatalf("the request: %v", err)
	}
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, image.NewGray(image.Rect(0, 0, 64, 48)), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec(ctx, `INSERT INTO commerce.return_lines (request_id, order_line_id, quantity, reason) VALUES ($1::uuid, $2::uuid, 1, 'damaged')`, request, line); err != nil {
		t.Fatalf("its piece: %v", err)
	}
	if _, err := store.Exec(ctx, `INSERT INTO commerce.return_photos (request_id, position, image) VALUES ($1::uuid, 1, $2)`, request, photo.Bytes()); err != nil {
		t.Fatalf("its photo: %v", err)
	}
	// Requests are never deleted; this test one is closed so it leaves no queue behind.
	t.Cleanup(func() {
		_, _ = store.Exec(context.Background(), `UPDATE commerce.return_requests SET state = 'called_off', closed_at = now() WHERE id = $1::uuid AND closed_at IS NULL`, request)
	})

	owner, ops := e.join(auth.RoleOwner), e.join(auth.RoleOperations)
	finance, editor, viewer := e.join(auth.RoleFinance), e.join(auth.RoleEditor), e.join(auth.RoleViewer)
	answer := "/v1/orders/" + order + "/returns/" + number
	photoURL := answer + "/photos/1"

	t.Run("the order is under Returns, counted, and shows the request", func(t *testing.T) {
		list := owner.b.get("/v1/orders?status=returns&size=100")
		mustCode(t, "returns list", list, 200, "")
		if !strings.Contains(string(list.body), order) || !strings.Contains(string(list.body), `"return_state":"asked"`) {
			t.Errorf("the order is not under Returns: %s", list.body)
		}
		counts := owner.b.get("/v1/orders/counts")
		mustCode(t, "counts", counts, 200, "")
		if !strings.Contains(string(counts.body), `"returns"`) {
			t.Errorf("Returns is not counted: %s", counts.body)
		}
		d := owner.b.get("/v1/orders/" + order)
		mustCode(t, "read order", d, 200, "")
		rets := d.arr("returns")
		if len(rets) != 1 {
			t.Fatalf("returns on the order: %s", d.body)
		}
		r, _ := rets[0].(map[string]any)
		pieces, _ := r["pieces"].([]any)
		if r["number"] != number || r["state"] != "asked" || r["photos"] != float64(1) || len(pieces) != 1 {
			t.Fatalf("the request: %v", r)
		}
		if p, _ := pieces[0].(map[string]any); p["name"] != "Test Belt" || p["reason"] != "damaged" || p["colour"] != "Brown" {
			t.Errorf("the piece: %v", p)
		}
	})

	t.Run("the search bar finds the request by its number, the order and the piece, the shopper only with contact", func(t *testing.T) {
		returnsFound := func(p *person, q string) string {
			r := p.b.get("/v1/search?q=" + url.QueryEscape(q))
			mustCode(t, "search "+q, r, 200, "")
			var out struct {
				Groups []struct {
					Kind string `json:"kind"`
					Hits []struct {
						ID, Title, Subtitle, Href string
					} `json:"hits"`
				} `json:"groups"`
			}
			if err := json.Unmarshal(r.body, &out); err != nil {
				t.Fatal(err)
			}
			for _, g := range out.Groups {
				for _, h := range g.Hits {
					if g.Kind == "returns" && h.ID == request {
						return h.Title + " | " + h.Subtitle + " | " + h.Href
					}
					if g.Kind == "orders" && h.ID == order && h.Href != "/orders?open="+order {
						t.Errorf("the order found by search opens %q, a page that is not there", h.Href)
					}
				}
			}
			return ""
		}
		var orderNumber string
		if err := store.QueryRow(ctx, `SELECT number FROM commerce.orders WHERE id = $1::uuid`, order).Scan(&orderNumber); err != nil {
			t.Fatal(err)
		}
		want := number + " | Asked to return · " + orderNumber + " · Test Shopper · Test Belt | /orders?open=" + order
		for _, q := range []string{number, strings.ToLower(number), orderNumber} {
			if got := returnsFound(owner, q); got != want {
				t.Errorf("owner searching %q: %q, want %q", q, got, want)
			}
		}
		if got := returnsFound(viewer, number); got != number+" | Asked to return · "+orderNumber+" · Test Belt | /orders?open="+order {
			t.Errorf("viewer sees the request without the shopper: %q", got)
		}
		if got := returnsFound(viewer, "Test Shopper"); got != "" {
			t.Errorf("viewer found the request by the shopper's name: %q", got)
		}
		// Close spellings (SEARCH.md step 4; the db package's search test cannot write store orders, so it is here).
		for _, q := range []string{"test blet", "test shoper"} {
			if got := returnsFound(owner, q); got != want {
				t.Errorf("owner searching the misspelt %q: %q, want %q", q, got, want)
			}
		}
		if got := returnsFound(viewer, "test shoper"); got != "" {
			t.Errorf("viewer found the request by the shopper's misspelt name: %q", got)
		}

		// The number typed exactly comes first, even settled, ahead of an open request whose number holds it (an order
		// NRV-1167's request matches R-1167 too). The open one is named test- so no store number can ever be it.
		if _, err := store.Exec(ctx, `UPDATE commerce.return_requests SET state = 'called_off', closed_at = now() WHERE id = $1::uuid`, request); err != nil {
			t.Fatal(err)
		}
		var other string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.return_requests (order_id, number) VALUES ($1::uuid, 'TEST-' || $2) RETURNING id::text`, order, number).Scan(&other); err != nil {
			t.Fatal(err)
		}
		defer func() {
			_, _ = store.Exec(context.Background(), `DELETE FROM commerce.return_requests WHERE id = $1::uuid`, other)
			_, _ = store.Exec(context.Background(), `UPDATE commerce.return_requests SET state = 'asked', closed_at = NULL WHERE id = $1::uuid`, request)
		}()
		r := owner.b.get("/v1/search?q=" + url.QueryEscape(number))
		mustCode(t, "search "+number, r, 200, "")
		var res struct {
			Groups []struct {
				Kind string                `json:"kind"`
				Hits []struct{ ID string } `json:"hits"`
			} `json:"groups"`
		}
		if err := json.Unmarshal(r.body, &res); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, g := range res.Groups {
			for _, h := range g.Hits {
				if g.Kind == "returns" {
					ids = append(ids, h.ID)
				}
			}
		}
		if len(ids) < 2 || ids[0] != request || !slices.Contains(ids, other) {
			t.Errorf("searching %s found returns %v, want the settled %s first and the open %s after it", number, ids, request, other)
		}
	})

	t.Run("the photo is for people who see the shopper's details", func(t *testing.T) {
		for role, p := range map[string]*person{"owner": owner, "operations": ops, "finance": finance} {
			r := p.b.get(photoURL)
			if r.code != 200 || r.header.Get("Content-Type") != "image/jpeg" || !bytes.Equal(r.body, photo.Bytes()) {
				t.Errorf("%s photo: %d %s", role, r.code, r.header.Get("Content-Type"))
			}
		}
		for role, p := range map[string]*person{"editor": editor, "viewer": viewer} {
			if r := p.b.get(photoURL); r.code != 403 {
				t.Errorf("%s photo: %d, want 403", role, r.code)
			}
		}
		mustCode(t, "a photo that is not there", owner.b.get(answer+"/photos/2"), 404, "NOT_FOUND")
		mustCode(t, "a place that cannot be", owner.b.get(answer+"/photos/9"), 404, "")
	})

	t.Run("only the people who pack and send answer, with words for a refusal", func(t *testing.T) {
		for role, p := range map[string]*person{"finance": finance, "editor": editor, "viewer": viewer} {
			if r := p.b.post(answer, map[string]any{"action": "approve"}); r.code != 403 {
				t.Errorf("%s approve: %d %s, want 403", role, r.code, r.body)
			}
		}
		r := ops.b.post(answer, map[string]any{"action": "refuse", "reason": "   "})
		mustCode(t, "refuse without words", r, 422, "VALIDATION")
		if r.field("reason") == "" {
			t.Errorf("the reason field is not named: %s", r.body)
		}
		mustCode(t, "refuse too long", ops.b.post(answer, map[string]any{"action": "refuse", "reason": strings.Repeat("a", 501)}), 422, "VALIDATION")
		mustCode(t, "an unknown step", ops.b.post(answer, map[string]any{"action": "settle"}), 422, "")
		mustCode(t, "a request that is not there", ops.b.post("/v1/orders/"+order+"/returns/R-999999999", map[string]any{"action": "approve"}), 404, "")
	})

	t.Run("an answer goes to the store, is audited, and a moved request is said in words", func(t *testing.T) {
		var asked []string
		code := http.StatusOK
		fake := func(_ context.Context, path string, body []byte) (int, []byte, error) {
			asked = append(asked, path+" "+string(body))
			return code, []byte(`{"done":true}`), nil
		}
		s := orders.NewService(e.pg).WithStore(fake)
		a := orders.Actor{ID: ops.id, Name: "Test Operations"}
		out, err := s.AnswerReturn(ctx, a, order, strings.ToLower(number), orders.ReturnAnswer{Action: "refuse", Reason: " The photos show the piece was worn. "})
		if err != nil || out.State != "refused" {
			t.Fatalf("refuse: %+v %v", out, err)
		}
		if len(asked) != 1 || !strings.HasPrefix(asked[0], "/internal/v1/orders/"+order+"/returns/"+number+"/refuse ") ||
			!strings.Contains(asked[0], `"reason":"The photos show the piece was worn."`) || !strings.Contains(asked[0], `"actor":"mc:`+ops.id) {
			t.Errorf("the store was asked: %v", asked)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action = 'order.return_refused' AND actor_id = $2::uuid`, order, ops.id); n != 1 {
			t.Errorf("audit rows = %d, want 1", n)
		}
		code = http.StatusConflict
		if _, err = s.AnswerReturn(ctx, a, order, number, orders.ReturnAnswer{Action: "approve"}); err == nil || !strings.Contains(err.Error(), "no longer waits") {
			t.Errorf("a moved request: %v", err)
		}
	})
}
