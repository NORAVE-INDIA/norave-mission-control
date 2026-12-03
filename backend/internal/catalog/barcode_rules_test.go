package catalog

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestNormalizeBarcode(t *testing.T) {
	cases := []struct {
		in, want string
		err      error
	}{
		{"4006381333931", "4006381333931", nil},
		{"400-638 133 3931", "4006381333931", nil},
		{"036000291452", "0036000291452", nil}, // a UPC is the same item with a 0 in front
		{"2000000000015", "2000000000015", nil},
		{"4006381333932", "", ErrBarcodeCheck},
		{"40063813339", "", ErrBarcodeLength},
		{"40063813339310", "", ErrBarcodeLength},
		{"40063813339A1", "", ErrBarcodeDigits},
		{"  ", "", ErrBarcodeEmpty},
		{"", "", ErrBarcodeEmpty},
	}
	for _, c := range cases {
		got, err := NormalizeBarcode(c.in)
		if got != c.want || !errors.Is(err, c.err) {
			t.Errorf("NormalizeBarcode(%q) = %q, %v; want %q, %v", c.in, got, err, c.want, c.err)
		}
	}
}

func TestInHouseBarcode(t *testing.T) {
	got, err := InHouseBarcode(1)
	if err != nil || got != "2000000000015" {
		t.Fatalf("InHouseBarcode(1) = %q, %v", got, err)
	}
	if _, err := NormalizeBarcode(got); err != nil || BarcodeKindOf(got) != BarcodeInHouse {
		t.Fatalf("an in-house code must be valid and filed as in-house: %v, %s", err, BarcodeKindOf(got))
	}
	last, err := InHouseBarcode(maxInHouse)
	if err != nil || last != "200999999999"+string(CheckDigit("200999999999")) {
		t.Fatalf("InHouseBarcode(max) = %q, %v", last, err)
	}
	for _, n := range []int64{0, -1, maxInHouse + 1} {
		if _, err := InHouseBarcode(n); err == nil {
			t.Errorf("InHouseBarcode(%d) should be refused", n)
		}
	}
	if BarcodeKindOf("4006381333931") != BarcodeGS1 {
		t.Error("a code not starting with 2 is a GS1 barcode")
	}
}

// The same list is checked by the TypeScript rule (frontend barcode.test.ts) and by catalog.ean13_ok in the database
// test, so the three never disagree.
func TestBarcodeVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/barcodes.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		In   string `json:"in"`
		Code string `json:"code"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) < 1000 {
		t.Fatalf("want at least 1000 vectors, got %d", len(vectors))
	}
	for _, v := range vectors {
		got, err := NormalizeBarcode(v.In)
		if err != nil {
			got = ""
		}
		if got != v.Code {
			t.Errorf("NormalizeBarcode(%q) = %q, want %q", v.In, got, v.Code)
		}
	}
}

func FuzzNormalizeBarcode(f *testing.F) {
	for _, s := range []string{"4006381333931", "036000291452", "2000000000015", "", "12 34-56", "x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, in string) {
		code, err := NormalizeBarcode(in)
		if err != nil {
			return
		}
		if len(code) != 13 || code[12] != CheckDigit(code[:12]) {
			t.Fatalf("%q became %q, which is not a valid code", in, code)
		}
		if again, err := NormalizeBarcode(code); err != nil || again != code {
			t.Fatalf("reading %q twice changed it: %q, %v", code, again, err)
		}
	})
}
