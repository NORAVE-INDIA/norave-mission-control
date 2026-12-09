package orders

import (
	"bytes"
	"encoding/csv"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func never() bool { return false }

func TestRefundRound(t *testing.T) {
	todo := []Row{{ID: "a", Number: "NRV-1"}, {ID: "b", Number: "NRV-2"}, {ID: "c", Number: "NRV-3"}}
	clock := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }

	t.Run("refunds every order and notes a failure", func(t *testing.T) {
		got := refundRound(todo, now, time.Second, never, func(id string) error {
			if id == "b" {
				return &httpapi.Problem{Status: http.StatusConflict, Message: "It may be packed already."}
			}
			return nil
		})
		if got.Refunded != 2 || len(got.Failed) != 1 || got.Failed[0].Number != "NRV-2" || got.Failed[0].Message != "It may be packed already." {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("a plain error reads kindly", func(t *testing.T) {
		got := refundRound(todo[:1], now, time.Second, never, func(string) error { return errors.New("boom") })
		if len(got.Failed) != 1 || strings.Contains(got.Failed[0].Message, "boom") {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("stops starting refunds once the budget is spent", func(t *testing.T) {
		calls := 0
		got := refundRound(todo, now, time.Second, never, func(string) error {
			calls++
			clock = clock.Add(2 * time.Second)
			return nil
		})
		if calls != 1 || got.Refunded != 1 {
			t.Fatalf("calls %d, got %+v", calls, got)
		}
	})
	t.Run("stops when the person has gone", func(t *testing.T) {
		calls := 0
		got := refundRound(todo, now, time.Hour, func() bool { return calls > 0 }, func(string) error { calls++; return nil })
		if calls != 1 || got.Refunded != 1 {
			t.Fatalf("calls %d, got %+v", calls, got)
		}
	})
	t.Run("nothing to do", func(t *testing.T) {
		got := refundRound(nil, now, time.Second, never, func(string) error { t.Fatal("no call"); return nil })
		if got.Refunded != 0 || got.Failed == nil {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestBatchReason(t *testing.T) {
	if batchReason("  ok ") != "" {
		t.Fatal("too short must be refused")
	}
	if got := batchReason("maker closed"); got != "Batch called off: maker closed" {
		t.Fatalf("got %q", got)
	}
	long := batchReason(strings.Repeat("é", 1000))
	if utf8.RuneCountInString(long) != 300 {
		t.Fatalf("got %d letters", utf8.RuneCountInString(long))
	}
}

func TestIsLongRoute(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{http.MethodPost, "/v1/orders/abc/cancel", true},
		{http.MethodPost, "/v1/batches/abc/refund-orders", true},
		{http.MethodPost, "/v1/orders/abc/refund-after-left", true},
		{http.MethodPost, "/v1/orders/pack-many", true},
		{http.MethodPost, "/v1/orders/dispatch-many", true},
		{http.MethodPost, "/v1/orders/book-many", true},
		{http.MethodPost, "/v1/orders/abc/shiprocket/book", true},
		{http.MethodPost, "/v1/orders/abc/shiprocket/pickup", true},
		{http.MethodPost, "/v1/orders/abc/shiprocket/cancel", true},
		{http.MethodPost, "/v1/orders/abc/returns/R-1028/pickup", true},
		{http.MethodPost, "/v1/orders/abc/returns/R-1028/pickup/again", true},
		{http.MethodPost, "/v1/orders/abc/returns/R-1028/pickup/by-hand", false},
		{http.MethodPost, "/v1/orders/abc/returns/R-1028", false},
		{http.MethodPost, "/v1/orders/abc/returns/R-1028/settle", true},
		{http.MethodPost, "/v1/orders/abc/returns/R-1028/refund", true},
		{http.MethodPost, "/v1/orders/abc/returns/R-1028/checks", false},
		{http.MethodGet, "/v1/orders/abc/shiprocket/couriers", false},
		{http.MethodPost, "/v1/orders/abc/shiprocket/other", false},
		{http.MethodGet, "/v1/orders/pack-many", false},
		{http.MethodGet, "/v1/orders/abc/cancel", false},
		{http.MethodPost, "/v1/batches/abc/call-off", false},
		{http.MethodPost, "/v1/orders//cancel", false},
		{http.MethodPost, "/v1/orders/abc/refund-orders", false},
	} {
		r, _ := http.NewRequest(c.method, c.path, nil)
		if got := IsLongRoute(r); got != c.want {
			t.Errorf("%s %s = %v", c.method, c.path, got)
		}
	}
}

// TestClip keeps the reason sent to the store within its 300 bytes, never cutting a letter in two (13b-3d).
func TestClip(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{{"abc", 3, "abc"}, {"abcd", 3, "abc"}, {"aé", 2, "a"}, {"", 3, ""}} {
		if got := clip(c.in, c.n); got != c.want {
			t.Errorf("clip(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

// The Shiprocket file's header is Shiprocket's own, column for column, as its template of 3 Dec 2026 has it.
func TestShiprocketHeadIsShiprocketsTemplate(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "norave-workspace", "06-operations", "shiprocket", "bulk-order-template-2026-12-03.csv"))
	if err != nil {
		t.Skip("the workspace's Shiprocket template is needed")
	}
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil || len(rows) == 0 {
		t.Fatalf("read the template: %v", err)
	}
	if !slices.Equal(rows[0], shiprocketHead) {
		t.Fatalf("header differs from Shiprocket's template:\n got  %q\n want %q", shiprocketHead, rows[0])
	}
}

// A row puts each value in Shiprocket's column: the mobile without +91, the weight in kilograms, prepaid, no email
// and no Shiprocket messages to the shopper, and a typed formula never reaching a spreadsheet.
func TestShiprocketRow(t *testing.T) {
	num, ph, sku, qty, price := "NRV-1001", "+919876543210", "CLB-34", int32(2), int64(149900)
	w, l, wd, h := int32(450), int32(30), int32(20), int32(8)
	row := shiprocketRow(dbq.ShiprocketLinesRow{Number: &num, ShipName: "Asha Rao Kaur", ShipPhone: ph, ShipLine1: "=12 New Road", ShipLine2: "Sector 4",
		ShipLandmark: "Near the park", ShipCity: "Noida", ShipStateCode: "09", ShipPincode: "201301", Sku: &sku, ProductName: ptr("Classic Leather Belt"),
		Size: ptr("34"), Quantity: &qty, UnitPricePaise: &price, Hsn: "4203", WeightG: &w, LengthCm: &l, WidthCm: &wd, HeightCm: &h})
	got := map[string]string{}
	for i, c := range shiprocketHead {
		got[c] = row[i]
	}
	for col, want := range map[string]string{"*Order Id": num, "*Customer First Name": "Asha", "Customer Last Name": "Rao Kaur", "*Customer Mobile": "9876543210",
		"*Shipping Address Line 1": "12 New Road", "Shipping Address Line 2": "Sector 4, Near the park", "*Shipping Address State": "Uttar Pradesh",
		"*Product Name": "Classic Leather Belt, 34", "*Product Quantity": "2", "*Selling Price(Per Unit Item, Inclusive of Tax)": "1499.00",
		"*Payment Method(COD/Prepaid)": "Prepaid", "*Partial COD (Yes/No)": "No", "*Weight Of Shipment(kg)": "0.450", "*Breadth (cm)": "20",
		"Send Notification(True/False)": "False", "Email (Optional)": "", "HSN Code": "4203"} {
		if got[col] != want {
			t.Errorf("%s = %q, want %q", col, got[col], want)
		}
	}
}

// The mobile is ten digits however it was kept, or nothing (and the order is refused); a formula never starts a cell.
func TestShiprocketCells(t *testing.T) {
	for in, want := range map[string]string{"+919876543210": "9876543210", "919876543210": "9876543210", "09876543210": "9876543210",
		"+91 98765-43210": "9876543210", "98765": "", "": ""} {
		if got := mobile(in); got != want {
			t.Errorf("mobile(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"=HYPERLINK(1)": "HYPERLINK(1)", "+cmd": "cmd", "@x": "x", "-cmd": "cmd", "-12 Road": "-12 Road", "Asha": "Asha", " =-@": ""} {
		if got := cell(in); got != want {
			t.Errorf("cell(%q) = %q, want %q", in, got, want)
		}
	}
}

// Shiprocket's file (an AWB column, the order column found by its order numbers) and pasted lines both give pairs.
func TestReadPairs(t *testing.T) {
	file := "Shiprocket ID,Order ID,AWB Code,Courier Company\n123,NRV-1001,SR1234567890,Delhivery\n124,NRV-1002,,Delhivery\n"
	if got := readPairs(file); !slices.Equal(got, []pair{{"NRV-1001", "SR1234567890"}, {"NRV-1002", ""}}) {
		t.Errorf("file: %v", got)
	}
	pasted := "nrv-1003 SR99887766\nNRV-1004,\t1234567890123\nno order here\nNRV-1005\n"
	if got := readPairs(pasted); !slices.Equal(got, []pair{{"NRV-1003", "SR99887766"}, {"NRV-1004", "1234567890123"}, {"NRV-1005", ""}}) {
		t.Errorf("pasted: %v", got)
	}
}

// What the review found: a name or a date is never taken as a tracking number, the AWB column is never an AWB date,
// a header line in pasted text falls back to reading lines, and a tab-separated file reads too.
func TestReadPairsEdges(t *testing.T) {
	for text, want := range map[string][]pair{
		"NRV-1001, Priyanka, SR1234567890":                                        {{"NRV-1001", "SR1234567890"}},
		"NRV-1001 Delivered 2026-12-03":                                           {{"NRV-1001", ""}},
		"Order Id,AWB Assigned Date,AWB Code\nNRV-1001,2026-12-03,SR1234567890\n": {{"NRV-1001", "SR1234567890"}},
		"Order AWB\nNRV-1001 SR123456\nNRV-1002 SR123457":                         {{"NRV-1001", "SR123456"}, {"NRV-1002", "SR123457"}},
		"Order ID\tAWB Code\nNRV-1001\tSR1234567890\n":                            {{"NRV-1001", "SR1234567890"}},
	} {
		if got := readPairs(text); !slices.Equal(got, want) {
			t.Errorf("readPairs(%q) = %v, want %v", text, got, want)
		}
	}
}
