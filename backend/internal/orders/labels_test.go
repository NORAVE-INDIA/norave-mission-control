package orders

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func labelRow() dbq.OrderPieceLabelsRow {
	s := func(v string) *string { return &v }
	two, one, mrp := int32(2), int32(1), int64(1_299_900)
	return dbq.OrderPieceLabelsRow{
		ProductName: s("Chelsea Boot"), Sku: s("NRV-CB-42-BLK"), Size: s("UK 8"), Colour: s("Black"), Quantity: &two,
		PieceNos: []int32{7, 8}, BatchNumber: 1, ProductID: "p1", MrpPaise: &mrp,
		NetQuantityCount: &one, NetQuantityUnit: s("pair"),
		MadeOn: pgtype.Date{Time: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Valid: true}, MadeKind: s("manufacture"),
		MakerName: s("NORAVE"), MakerAddress: s("Workshop address"), CountryOfOrigin: "India",
		CareName: s("NORAVÉ care"), CareEmail: s("care@norave.in"),
	}
}

// One label per piece, each with its own piece number, and the declarations in words.
func TestPieceLabelsOnePerPiece(t *testing.T) {
	got, err := pieceLabels([]dbq.OrderPieceLabelsRow{labelRow()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Piece != "No. 07 of Batch 01" || got[1].Piece != "No. 08 of Batch 01" {
		t.Fatalf("pieces: %+v", got)
	}
	if l := got[0]; l.Net != "1 pair" || l.Made != "Nov 2026" || l.MadeKind != "Manufactured" || l.MRPPaise != 1_299_900 {
		t.Errorf("declarations: %+v", l)
	}
}

// A product without its legal details refuses the whole print, naming the product and each missing detail.
func TestPieceLabelsRefusedWithoutLegalDetails(t *testing.T) {
	bare := labelRow()
	bare.MakerAddress, bare.CareName, bare.MadeOn = nil, nil, pgtype.Date{}
	gone := labelRow()
	old := "Old Hat"
	gone.ProductName, gone.ProductID = &old, ""
	noMRP := labelRow()
	noMRP.ProductName, noMRP.MrpPaise = &old, nil
	noMRP.ProductID = "p2"
	other := "Desert Belt"
	noMRP.ProductName = &other
	_, err := pieceLabels([]dbq.OrderPieceLabelsRow{labelRow(), bare, bare, gone, noMRP})
	var p *httpapi.Problem
	if !errors.As(err, &p) || p.Code != "LABEL_DETAILS_MISSING" {
		t.Fatalf("got %v", err)
	}
	for _, want := range []string{"Chelsea Boot needs the month of making, the maker's name and address and consumer care details", "Old Hat is no longer in the catalogue, so its label cannot be printed.", "Desert Belt needs an MRP"} {
		if !strings.Contains(p.Message, want) {
			t.Errorf("message %q lacks %q", p.Message, want)
		}
	}
	// The same product on two lines (two sizes) is named once.
	if n := strings.Count(p.Message, "Chelsea Boot needs"); n != 1 {
		t.Errorf("Chelsea Boot named %d times: %q", n, p.Message)
	}
}

func TestNetQuantity(t *testing.T) {
	for _, tt := range []struct {
		n    int32
		unit string
		want string
	}{{1, "pair", "1 pair"}, {2, "unit", "2 pieces"}, {1, "set", "1 set"}, {1, "", "1 piece"}} {
		if got := netQuantity(tt.n, tt.unit); got != tt.want {
			t.Errorf("netQuantity(%d, %q) = %q, want %q", tt.n, tt.unit, got, tt.want)
		}
	}
}

// A gift card prints only for a paid gift with a note its typeface can print; each refusal names why.
func TestGiftCardCan(t *testing.T) {
	for _, tt := range []struct {
		name, note, status, code string
		gift                     bool
	}{
		{name: "a paid gift with a note", gift: true, note: "Happy birthday,\nwith love", status: "paid"},
		{name: "a packed gift", gift: true, note: "For you", status: "packed"},
		{name: "not a gift", note: "", status: "paid", code: "NOT_A_GIFT"},
		{name: "a gift without a note", gift: true, note: "  ", status: "paid", code: "NO_GIFT_NOTE"},
		{name: "a cancelled gift", gift: true, note: "For you", status: "cancelled", code: "NOT_LABELLED"},
		{name: "a note with an emoji", gift: true, note: "For you 🎁", status: "paid", code: "NOTE_CANNOT_PRINT"},
		// Every language a shopper might write (U7): the card's typeface prints Latin letters with their accents.
		{name: "french", gift: true, note: "Joyeux anniversaire, Élodie !\nÇa te va à ravir.", status: "paid"},
		{name: "french typed as letter plus accent", gift: true, note: "Rene\u0301e, ça va ?", status: "paid"},
		{name: "german and spanish", gift: true, note: "Für dich, Jürgen. ¡Feliz cumpleaños, Íñigo!", status: "paid"},
		{name: "japanese", gift: true, note: "お誕生日おめでとう", status: "paid", code: "NOTE_CANNOT_PRINT"},
		{name: "punjabi", gift: true, note: "ਜਨਮਦਿਨ ਮੁਬਾਰਕ", status: "paid", code: "NOTE_CANNOT_PRINT"},
		{name: "hindi", gift: true, note: "जन्मदिन मुबारक", status: "paid", code: "NOTE_CANNOT_PRINT"},
		{name: "arabic", gift: true, note: "عيد ميلاد سعيد", status: "paid", code: "NOTE_CANNOT_PRINT"},
		{name: "joined emoji", gift: true, note: "From us 👨\u200d👩\u200d👧", status: "paid", code: "NOTE_CANNOT_PRINT"},
		{name: "a heart with its colour sign", gift: true, note: "With love ❤️", status: "paid", code: "NOTE_CANNOT_PRINT"},
	} {
		err := giftCardCan(tt.gift, tt.note, tt.status)
		var p *httpapi.Problem
		switch {
		case tt.code == "" && err != nil:
			t.Errorf("%s: refused, %v", tt.name, err)
		case tt.code != "" && (!errors.As(err, &p) || p.Code != tt.code):
			t.Errorf("%s: %v, want %s", tt.name, err, tt.code)
		}
	}
}
