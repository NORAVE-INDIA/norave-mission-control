package app_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/orders"
)

// A returned piece is checked in (5b4) through the real database, the private bucket and a stand-in store: its
// barcode finds its line, a fine piece goes back in stock once however often it is sent, a piece that is not fine
// stays out with why, a note and a photo, no line is checked past what came back, the store hears the request reached
// us, a request not coming back is refused, the Blinking Dot shows an arrival nobody checked, and only the people who
// pack and send check. Its order is a test order at the end (orders are never deleted) and its request closed.
func TestReturnCheckHTTP(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make a delivered order")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	// One size with stock and an in-house barcode, as a scanner reads it.
	prod := e.queryStr(`INSERT INTO catalog.products (slug, name, status) VALUES ($1::text, $2::text, 'active') RETURNING id::text`,
		e.prefix+"return-boot", e.prefix+"Return Boot")
	variant := e.queryStr(`INSERT INTO catalog.variants (product_id, sku, size, status, stock_on_hand) VALUES ($1::uuid, $2::text, 'M', 'active', 3) RETURNING id::text`,
		prod, strings.ToUpper(e.prefix)+"RB-M")
	digits := []byte("200000" + e.run[:6])
	for i, c := range digits {
		if c < '0' || c > '9' {
			digits[i] = '0' + c%10
		}
	}
	code := string(digits) + string(catalog.CheckDigit(string(digits)))
	e.exec(`INSERT INTO catalog.barcodes (variant_id, code, kind, set_by_label) VALUES ($1::uuid, $2::text, 'inhouse', 'Test')`, variant, code)
	stock := func() int { return e.queryInt(`SELECT stock_on_hand FROM catalog.variants WHERE id = $1::uuid`, variant) }

	// coming makes a delivered order with two of the size in a request in the given step.
	coming := func(t *testing.T, state string) (order, number, line string) {
		t.Helper()
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, delivered_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'delivered', 299800, 299800, false, now() - interval '5 days', now() - interval '1 day', 'simulator', 'test', 'Test Shopper',
		    '+919812345670', 'House 14, Green Avenue', 'Delhi', '07', '110017') RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid").Scan(&order); err != nil {
			t.Fatalf("make a delivered order: %v", err)
		}
		var orderLine, request string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, $2::uuid, 'Return Boot', 'TEST-RB-M', 'M', 149900, 2, 299800, current_date) RETURNING id::text`, order, variant).Scan(&orderLine); err != nil {
			t.Fatalf("its line: %v", err)
		}
		if err := store.QueryRow(ctx, `INSERT INTO commerce.return_requests (order_id, state, decided_by, decided_at, refuse_reason, closed_at)
		  VALUES ($1::uuid, $2, 'mc:00000000-0000-4000-8000-000000000000', now(), CASE WHEN $2 = 'refused' THEN 'Worn.' ELSE '' END,
		    CASE WHEN $2 = 'refused' THEN now() END) RETURNING id::text, number`, order, state).Scan(&request, &number); err != nil {
			t.Fatalf("the request: %v", err)
		}
		if err := store.QueryRow(ctx, `INSERT INTO commerce.return_lines (request_id, order_line_id, quantity, reason) VALUES ($1::uuid, $2::uuid, 2, 'damaged') RETURNING id::text`,
			request, orderLine).Scan(&line); err != nil {
			t.Fatalf("its pieces: %v", err)
		}
		t.Cleanup(func() {
			bg := context.Background()
			_, _ = store.Exec(bg, `UPDATE commerce.orders SET is_test = true WHERE id = $1::uuid`, order)
			_, _ = store.Exec(bg, `UPDATE commerce.return_requests SET state = 'called_off', closed_at = now() WHERE id = $1::uuid AND closed_at IS NULL`, request)
			_, _ = e.mig.Exec(bg, `DELETE FROM ops.return_checks WHERE order_id = $1::uuid`, order)
		})
		return order, number, line
	}
	codeOf := func(err error) string {
		var p *httpapi.Problem
		if errors.As(err, &p) {
			return p.Code
		}
		return ""
	}
	pic := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for x := 0; x < 40; x++ {
		pic.Set(x, x%30, color.RGBA{R: 200, A: 255})
	}
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, pic, nil)

	var asked []string
	storeCode := http.StatusOK
	fake := func(_ context.Context, path string, body []byte) (int, []byte, error) {
		asked = append(asked, path+" "+string(body))
		// The stand-in moves the request as the store would.
		if storeCode == http.StatusOK && strings.HasSuffix(path, "/arrived") {
			parts := strings.Split(path, "/")
			_, _ = store.Exec(ctx, `UPDATE commerce.return_requests SET state = 'arrived' WHERE order_id = $1::uuid AND number = $2`, parts[4], parts[6])
		}
		return storeCode, []byte(`{"done":true}`), nil
	}
	files, bucket := e.media.Private()
	s := orders.NewService(e.pg).WithStore(fake).WithFiles(files, bucket)
	ops := e.join(auth.RoleOperations)
	a := orders.Actor{ID: ops.id, Name: "Test Operations"}
	key := func() string { return "0193c2a4-" + randHex(2) + "-7000-8000-" + randHex(6) }

	t.Run("a scanned piece finds its line, and a fine one goes back in stock once", func(t *testing.T) {
		order, number, line := coming(t, "pickup_booked")
		found, err := s.FindReturnPieces(ctx, " "+code[:6]+"-"+code[6:]+" ")
		if err != nil || len(found) != 1 || found[0].OrderID != order || found[0].Number != number || found[0].Line != line || found[0].Left != 2 ||
			found[0].Name != "Return Boot" || found[0].Size != "M" {
			t.Fatalf("found: %+v %v", found, err)
		}
		if _, err := s.FindReturnPieces(ctx, "12345"); codeOf(err) != "BAD_BARCODE" {
			t.Errorf("a short number: %v", err)
		}
		other := "200999999999"
		if _, err := s.FindReturnPieces(ctx, other+string(catalog.CheckDigit(other))); codeOf(err) != "NOT_FOUND" {
			t.Errorf("a code no size has: %v", err)
		}

		before, k := stock(), key()
		asked = nil
		got, err := s.CheckReturnPiece(ctx, a, order, strings.ToLower(number), orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 1, Key: k}, nil)
		if err != nil || got.Left != 1 || got.State != "arrived" {
			t.Fatalf("checked: %+v %v", got, err)
		}
		if len(asked) != 1 || !strings.HasPrefix(asked[0], "/internal/v1/orders/"+order+"/returns/"+number+"/arrived ") || !strings.Contains(asked[0], `"actor":"mc:`+ops.id) {
			t.Errorf("the store was told: %v", asked)
		}
		if n := stock(); n != before+1 {
			t.Errorf("stock %d, want %d", n, before+1)
		}
		if n := e.queryInt(`SELECT count(*) FROM catalog.stock_movements WHERE variant_id = $1::uuid AND reason = 'return' AND order_id = $2::uuid AND note = $3`,
			variant, order, "Returned, "+number); n != 1 {
			t.Errorf("return movements = %d", n)
		}
		// A second tap, or a retry, records nothing again.
		if again, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 1, Key: k}, nil); err != nil || again.Left != 1 {
			t.Errorf("the same tap again: %+v %v", again, err)
		}
		if n := stock(); n != before+1 {
			t.Errorf("stock after a retry %d, want %d", n, before+1)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action = 'order.return_piece_checked' AND actor_id = $2::uuid`, order, ops.id); n != 1 {
			t.Errorf("audit rows = %d", n)
		}

		// The other piece is worn: kept out of stock, with why, the note and its photo, which only some may see.
		got, err = s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "not_fine", Quantity: 1, Why: "worn", Note: " Sole scuffed ", Key: key()}, jpg.Bytes())
		if err != nil || got.Left != 0 {
			t.Fatalf("not fine: %+v %v", got, err)
		}
		if n := stock(); n != before+1 {
			t.Errorf("a worn piece changed stock to %d", n)
		}
		d, err := s.Get(ctx, order, true)
		if err != nil || len(d.Returns) != 1 || len(d.Returns[0].Pieces) != 1 {
			t.Fatalf("the order: %v", err)
		}
		checks := d.Returns[0].Pieces[0].Checks
		if p := d.Returns[0].Pieces[0]; p.Line != line || p.Left != 0 || len(checks) != 2 || !checks[0].Fine || checks[1].Fine || checks[1].Why != "worn" ||
			checks[1].Note != "Sole scuffed" || !checks[1].Photo || checks[1].By != "Test Operations" {
			t.Fatalf("the order shows: %+v", p)
		}
		photo, err := s.ReturnCheckPhoto(ctx, order, checks[1].ID)
		if err != nil || !bytes.HasPrefix(photo, []byte{0xFF, 0xD8, 0xFF}) {
			t.Errorf("the photo: %d bytes, %v", len(photo), err)
		}
		if _, err := s.ReturnCheckPhoto(ctx, order, checks[0].ID); codeOf(err) != "NOT_FOUND" {
			t.Errorf("a check with no photo: %v", err)
		}
		// The photo may show the shopper's label: only the people who see the address open it.
		shot := "/v1/orders/" + order + "/return-checks/" + checks[1].ID + "/photo"
		for role, p := range map[string]*person{"editor": e.join(auth.RoleEditor), "viewer": e.join(auth.RoleViewer)} {
			if r := p.b.get(shot); r.code != 403 {
				t.Errorf("%s opens the photo: %d, want 403", role, r.code)
			}
		}
		if r := ops.b.get(shot); r.code != 200 || !bytes.HasPrefix(r.body, []byte{0xFF, 0xD8, 0xFF}) {
			t.Errorf("operations opens the photo: %d", r.code)
		}
		t.Cleanup(func() {
			k := e.queryStr(`SELECT photo_key FROM ops.return_checks WHERE id = $1::uuid`, checks[1].ID)
			_ = files.Delete(context.Background(), bucket, k)
		})

		// Every piece is checked: no more, and the scan no longer finds it.
		if _, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 1, Key: key()}, nil); codeOf(err) != "ALREADY_CHECKED" {
			t.Errorf("a third piece of two: %v", err)
		}
		if found, err := s.FindReturnPieces(ctx, code); err != nil || len(found) != 0 {
			t.Errorf("found after the check: %+v %v", found, err)
		}
	})

	t.Run("a check is refused when it does not add up", func(t *testing.T) {
		order, number, line := coming(t, "on_its_way")
		for name, in := range map[string]orders.ReturnCheckInput{
			"no outcome":            {Line: line, Quantity: 1, Key: key()},
			"none":                  {Line: line, Outcome: "fine", Quantity: 0, Key: key()},
			"not fine without why":  {Line: line, Outcome: "not_fine", Quantity: 1, Key: key()},
			"something else, bare":  {Line: line, Outcome: "not_fine", Why: "other", Quantity: 1, Key: key()},
			"no key":                {Line: line, Outcome: "fine", Quantity: 1},
			"a long note":           {Line: line, Outcome: "not_fine", Why: "damaged", Note: strings.Repeat("a", 301), Quantity: 1, Key: key()},
		} {
			if _, err := s.CheckReturnPiece(ctx, a, order, number, in, nil); codeOf(err) != "VALIDATION" {
				t.Errorf("%s: %v", name, err)
			}
		}
		if _, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 3, Key: key()}, nil); codeOf(err) != "ALREADY_CHECKED" {
			t.Errorf("more than came back: %v", err)
		}
		if _, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 1, Key: key()}, jpg.Bytes()); codeOf(err) != "VALIDATION" {
			t.Errorf("a photo of a fine piece: %v", err)
		}
		if _, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: "0193c2a4-0000-7000-8000-000000000000", Outcome: "fine", Quantity: 1, Key: key()}, nil); codeOf(err) != "ORDER_NOT_FOUND" {
			t.Errorf("a line not on the request: %v", err)
		}
		if n := e.queryInt(`SELECT count(*) FROM ops.return_checks WHERE order_id = $1::uuid`, order); n != 0 {
			t.Errorf("refused checks kept %d rows", n)
		}
		// A tap's key already kept on another line is refused, never answered "worked" with nothing saved.
		other, otherNumber, otherLine := coming(t, "on_its_way")
		used := key()
		if _, err := s.CheckReturnPiece(ctx, a, other, otherNumber, orders.ReturnCheckInput{Line: otherLine, Outcome: "fine", Quantity: 1, Key: used}, nil); err != nil {
			t.Fatalf("first use of the key: %v", err)
		}
		if _, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 1, Key: used}, nil); codeOf(err) != "KEY_USED" {
			t.Errorf("a key from another line: %v", err)
		}
	})

	t.Run("only a request coming back is checked, and a store that moved on changes nothing", func(t *testing.T) {
		for _, state := range []string{"asked", "refused"} {
			order, number, line := coming(t, state)
			if _, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 1, Key: key()}, nil); codeOf(err) != "NOT_COMING_BACK" {
				t.Errorf("%s: %v", state, err)
			}
		}
		order, number, line := coming(t, "approved")
		before := stock()
		storeCode = http.StatusConflict
		defer func() { storeCode = http.StatusOK }()
		if _, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 1, Key: key()}, nil); codeOf(err) != "RETURN_MOVED" {
			t.Errorf("the store moved on: %v", err)
		}
		if n := e.queryInt(`SELECT count(*) FROM ops.return_checks WHERE order_id = $1::uuid`, order); n != 0 || stock() != before {
			t.Errorf("a refused check kept %d rows, stock %d to %d", n, before, stock())
		}
	})

	t.Run("an arrival nobody checked is news for operations until a piece is checked", func(t *testing.T) {
		order, number, line := coming(t, "arrived")
		dot := func() map[string]any {
			for _, it := range ops.b.get("/v1/news").arr("items") {
				if m, _ := it.(map[string]any); m["kind"] == "return_arrived" && m["row"] == order {
					return m
				}
			}
			return nil
		}
		var orderNumber string
		if err := store.QueryRow(ctx, `SELECT number FROM commerce.orders WHERE id = $1::uuid`, order).Scan(&orderNumber); err != nil {
			t.Fatal(err)
		}
		want := "A return reached us, " + orderNumber + ", return " + number
		if d := dot(); d == nil || d["part"] != "return-request" || d["line"] != want {
			t.Errorf("the arrival's dot: %v, want %q", d, want)
		}
		asked = nil
		if _, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 2, Key: key()}, nil); err != nil {
			t.Fatal(err)
		}
		if len(asked) != 0 {
			t.Errorf("an arrived request asks the store again: %v", asked)
		}
		if d := dot(); d != nil {
			t.Errorf("a checked arrival is still news: %v", d)
		}
	})

	t.Run("two taps at once with the same key count once, and both hear it worked", func(t *testing.T) {
		order, number, line := coming(t, "arrived")
		before, k := stock(), key()
		errs := make(chan error, 2)
		for range 2 {
			go func() {
				_, err := s.CheckReturnPiece(ctx, a, order, number, orders.ReturnCheckInput{Line: line, Outcome: "fine", Quantity: 2, Key: k}, nil)
				errs <- err
			}()
		}
		for range 2 {
			if err := <-errs; err != nil {
				t.Errorf("a tap: %v", err)
			}
		}
		if n := stock(); n != before+2 {
			t.Errorf("stock %d, want %d", n, before+2)
		}
	})

	t.Run("only the people who pack and send check a returned piece", func(t *testing.T) {
		order, number, _ := coming(t, "arrived")
		for role, p := range map[string]*person{"finance": e.join(auth.RoleFinance), "editor": e.join(auth.RoleEditor), "viewer": e.join(auth.RoleViewer)} {
			if r := p.b.post("/v1/orders/"+order+"/returns/"+number+"/checks", map[string]any{}); r.code != 403 {
				t.Errorf("%s checks: %d, want 403", role, r.code)
			}
			if r := p.b.get("/v1/orders/return-pieces?code=" + code); r.code != 403 {
				t.Errorf("%s scans: %d, want 403", role, r.code)
			}
		}
		if r := ops.b.get("/v1/orders/return-pieces?code=" + code); r.code != 200 {
			t.Errorf("operations scans: %d %s", r.code, r.body)
		}
	})
}
