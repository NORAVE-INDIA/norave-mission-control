package app_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// testBox is a packed box every test that packs an order sends (13b-3b: the box is asked at packing).
var testBox = map[string]any{"weight_g": 450, "length_cm": 30, "width_cm": 20, "height_cm": 10}

// Proof for a claim (13b-3b) through the real router: packing needs the box's weight and size, the order shows them,
// the people who pack correct them later (audited), and nobody else can.
func TestOrderBoxHTTP(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make paid test orders")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	paid := func() string {
		var id string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid").Scan(&id); err != nil {
			t.Fatalf("make a paid test order: %v", err)
		}
		if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
		  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 149900, 1, 149900, current_date + 3)`, id); err != nil {
			t.Fatalf("make its line: %v", err)
		}
		return id
	}
	one, waiting := paid(), paid()
	ops, viewer := e.join(auth.RoleOperations), e.join(auth.RoleViewer)
	read := func(id string) *resp {
		r := ops.b.get("/v1/orders/" + id)
		mustCode(t, "read order", r, 200, "")
		return r
	}

	t.Run("packing asks the box and the order shows it", func(t *testing.T) {
		r := ops.b.post("/v1/orders/"+one+"/pack", map[string]any{"version": int(read(one).num("version"))})
		mustCode(t, "pack without a box", r, 422, "VALIDATION")
		if r.field("box.weight_g") == "" || r.field("box.height_cm") == "" {
			t.Errorf("fields: %s", r.body)
		}
		mustCode(t, "pack", ops.b.post("/v1/orders/"+one+"/pack", map[string]any{"version": int(read(one).num("version")), "box": testBox}), 200, "")
		got := read(one)
		if got.num("box", "weight_g") != 450 || got.num("box", "length_cm") != 30 || got.str("box", "by") != ops.name {
			t.Errorf("box after packing: %s", got.body)
		}
		// A second Mark packed: the same box is done, another box is refused so it is never dropped without a word.
		v := int(got.num("version"))
		mustCode(t, "pack again, same box", ops.b.post("/v1/orders/"+one+"/pack", map[string]any{"version": v, "box": testBox}), 200, "")
		other := map[string]any{"weight_g": 999, "length_cm": 30, "width_cm": 20, "height_cm": 10}
		mustCode(t, "pack again, another box", ops.b.post("/v1/orders/"+one+"/pack", map[string]any{"version": v, "box": other}), 409, "ALREADY_PACKED")
	})

	t.Run("the people who pack correct it later, audited; nobody else can", func(t *testing.T) {
		fixed := map[string]any{"weight_g": 520, "length_cm": 30, "width_cm": 20, "height_cm": 12}
		if r := viewer.b.put("/v1/orders/"+one+"/box", fixed); r.code != 403 {
			t.Errorf("viewer: %d %s, want 403", r.code, r.body)
		}
		r := ops.b.put("/v1/orders/"+one+"/box", fixed)
		mustCode(t, "correct the box", r, 200, "")
		if got := read(one); got.num("box", "weight_g") != 520 || got.num("box", "height_cm") != 12 {
			t.Errorf("box after the correction: %s", got.body)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = 'order.parcel_recorded'`, r.header.Get("X-Request-ID")); n != 1 {
			t.Errorf("audit rows for the correction: %d", n)
		}
		again := ops.b.put("/v1/orders/"+one+"/box", fixed)
		mustCode(t, "save the same box", again, 200, "")
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = 'order.parcel_recorded'`, again.header.Get("X-Request-ID")); n != 0 {
			t.Errorf("an unchanged box wrote %d audit rows", n)
		}
		mustCode(t, "too heavy", ops.b.put("/v1/orders/"+one+"/box", map[string]any{"weight_g": 60000, "length_cm": 30, "width_cm": 20, "height_cm": 12}), 422, "VALIDATION")
		mustCode(t, "not packed yet", ops.b.put("/v1/orders/"+waiting+"/box", fixed), 409, "NOT_PACKED")
	})

	t.Run("a packing photo is kept privately and shown only to people who see the address", func(t *testing.T) {
		pic := image.NewRGBA(image.Rect(0, 0, 40, 30))
		for x := 0; x < 40; x++ {
			pic.Set(x, x%30, color.RGBA{R: 200, A: 255})
		}
		var jpg bytes.Buffer
		_ = jpeg.Encode(&jpg, pic, nil)
		upload := func(p *person, id string, data []byte) *resp {
			var body bytes.Buffer
			w := multipart.NewWriter(&body)
			part, _ := w.CreateFormFile("file", "box.jpg")
			_, _ = part.Write(data)
			_ = w.Close()
			return p.b.call("POST", "/v1/orders/"+id+"/box/photo", nil, func(r *http.Request) {
				r.Header.Set("Content-Type", w.FormDataContentType())
				r.Body = io.NopCloser(bytes.NewReader(body.Bytes()))
				r.ContentLength = int64(body.Len())
			})
		}
		if r := upload(viewer, one, jpg.Bytes()); r.code != 403 {
			t.Errorf("viewer adds a photo: %d, want 403", r.code)
		}
		mustCode(t, "not a picture", upload(ops, one, []byte("not a picture at all")), 422, "VALIDATION")
		mustCode(t, "no box yet", upload(ops, waiting, jpg.Bytes()), 409, "NOT_PACKED")
		r := upload(ops, strings.ToUpper(one), jpg.Bytes()) // an address typed in capitals works too
		mustCode(t, "add the photo", r, 200, "")
		// Replacing it removes the old file from the private bucket: each one shows the shopper's address.
		first := e.queryStr(`SELECT photo_key FROM ops.order_parcels WHERE order_id = $1::uuid`, one)
		mustCode(t, "replace the photo", upload(ops, one, jpg.Bytes()), 200, "")
		_, bucket := e.media.Private()
		if second := e.queryStr(`SELECT photo_key FROM ops.order_parcels WHERE order_id = $1::uuid`, one); second == first {
			t.Fatalf("the photo key did not change: %s", second)
		}
		if _, err := e.store.Head(context.Background(), bucket, first); err == nil {
			t.Errorf("the replaced photo %s is still in the private bucket", first)
		}
		if got := read(one); got.str("box", "photo_by") != ops.name || got.json["box"].(map[string]any)["has_photo"] != true {
			t.Errorf("box after the photo: %s", got.body)
		}
		shown := ops.b.get("/v1/orders/" + one + "/box/photo")
		if shown.code != 200 || shown.header.Get("Content-Type") != "image/jpeg" || shown.header.Get("Cache-Control") != "private, no-store" {
			t.Errorf("photo for operations: %d %s %s", shown.code, shown.header.Get("Content-Type"), shown.header.Get("Cache-Control"))
		}
		if r := viewer.b.get("/v1/orders/" + one + "/box/photo"); r.code != 403 {
			t.Errorf("viewer sees the photo: %d, want 403 (the label shows the address)", r.code)
		}
	})
}
