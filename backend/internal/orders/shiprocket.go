package orders

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Batch day (13b-4b): the packed orders as Shiprocket's own bulk order file, to upload in Shiprocket (Orders, Add
// Order, Bulk Order). The columns are Shiprocket's, in its order, from its template of 3 Dec 2026 (kept in the
// workspace, 06-operations/shiprocket). Shiprocket sends the shopper nothing: no email in the file and Send
// Notification false, so every message a shopper gets comes from NORAVÉ.

// shiprocketHead is Shiprocket's header row, exactly as its template has it; a test compares the two.
var shiprocketHead = []string{"*Order Id", "Order Date as dd-mm-yyyy hh:MM", "*Channel", "*Payment Method(COD/Prepaid)", "*Customer First Name",
	"Customer Last Name", "Email (Optional)", "*Customer Mobile", "Customer Alternate Mobile", "*Shipping Address Line 1", "Shipping Address Line 2",
	"*Shipping Address Country", "*Shipping Address State", "*Shipping Address City", "*Shipping Address Postcode", "Billing Address Line 1",
	"Billing Address Line 2", "Billing Address Country", "Billing Address State", "Billing Address City", "Billing Address Postcode", "*Master SKU",
	"*Product Name", "*Product Quantity", "Tax %", "*Selling Price(Per Unit Item, Inclusive of Tax)", "Discount(Per Unit Item)",
	"Shipping Charges(Per Order)", "COD Charges(Per Order)", "Gift Wrap Charges(Per Order)", "Total Discount (Per Order)", "*Partial COD (Yes/No)",
	"Paid Amount (Rs.)", "*Length (cm)", "*Breadth (cm)", "*Height (cm)", "*Weight Of Shipment(kg)", "Send Notification(True/False)", "Comment",
	"HSN Code", "Location Id", "Reseller Name", "Company Name", "latitude", "longitude", "Verified Order", "Is documents", "Order Type", "Order tag",
	"Fulfillment Tat", "Appointment Date", "Marketplace Name", "Po Expiry Date", "Po Units", "Advance AWB"}

// cell keeps a typed name or address from being read as a spreadsheet formula when the file is opened before
// uploading: a leading =, + or @ is dropped, and a leading - unless a digit follows (a house number like -12 is rare,
// a formula like -cmd is not).
func cell(s string) string {
	s = strings.TrimSpace(s)
	for s != "" {
		switch {
		case strings.ContainsRune("=+@", rune(s[0])):
			s = s[1:]
		case s[0] == '-' && (len(s) == 1 || s[1] < '0' || s[1] > '9'):
			s = s[1:]
		default:
			return s
		}
	}
	return s
}

// digits keeps only the digits of s.
func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// mobile is a phone as Shiprocket takes it: the ten digits without 91 or a leading 0, or "" when it is not ten digits.
func mobile(phone string) string {
	d := digits(phone)
	if len(d) == 12 && strings.HasPrefix(d, "91") {
		d = d[2:]
	}
	if len(d) == 11 && d[0] == '0' {
		d = d[1:]
	}
	if len(d) != 10 {
		return ""
	}
	return d
}

// ShiprocketFile is the chosen packed orders as Shiprocket's bulk order file. An order not packed, or packed without
// its box (Shiprocket needs the weight), is refused by name, and nothing is written until it is put right or left out.
// The file holds shoppers' addresses and phones, so every download is in the audit log.
func (s *Service) ShiprocketFile(ctx context.Context, a Actor, list string) (name string, body []byte, err error) {
	ids, err := chosenIDs(list)
	if err != nil {
		return "", nil, err
	}
	rows, err := s.q.ShiprocketLines(ctx, ids)
	if err != nil {
		return "", nil, fmt.Errorf("read the orders for Shiprocket: %w", err)
	}
	found := map[string]bool{}
	var numbers []string
	out := [][]string{shiprocketHead}
	for _, r := range rows {
		number := v(r.Number)
		if found[r.ID] {
			// The order's saving belongs to the order, written on its first row only, so it is never taken twice.
			r.DiscountPaise = nil
		} else {
			found[r.ID] = true
			numbers = append(numbers, number)
		}
		if err := readyForShiprocket(r, " Leave it out."); err != nil {
			return "", nil, err
		}
		out = append(out, shiprocketRow(r))
	}
	if len(found) != len(ids) {
		return "", nil, notFound()
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.WriteAll(out); err != nil {
		return "", nil, err
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionShiprocketFile, Entity: "order",
		After: map[string]any{"orders": numbers, "rows": len(out) - 1}}); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("Shiprocket-%d-orders.csv", len(ids)), buf.Bytes(), nil
}

// readyForShiprocket refuses, by the order's number, an order Shiprocket cannot take: not waiting in Packed, a test
// order (it would book a pickup for nothing), an incomplete address or phone, or no box to weigh. leave is said after
// the first two (the bulk file asks to leave the order out).
func readyForShiprocket(r dbq.ShiprocketLinesRow, leave string) error {
	number := v(r.Number)
	if v(r.Status) != "packed" {
		return problem(http.StatusConflict, "NOT_PACKED", number+" is not waiting in Packed."+leave)
	}
	if v(r.IsTest) {
		return problem(http.StatusConflict, "TEST_ORDER", number+" is a test order and never goes to Shiprocket."+leave)
	}
	if mobile(r.ShipPhone) == "" || strings.TrimSpace(r.ShipName) == "" || strings.TrimSpace(r.ShipLine1) == "" || strings.TrimSpace(r.ShipCity) == "" ||
		gst.StateName(r.ShipStateCode) == "" || len(digits(r.ShipPincode)) != 6 {
		return problem(http.StatusConflict, "ADDRESS_INCOMPLETE", number+"'s delivery address or phone is incomplete. Put it right on its page first.")
	}
	if r.WeightG == nil || r.LengthCm == nil || r.WidthCm == nil || r.HeightCm == nil || v(r.WeightG) <= 0 {
		return problem(http.StatusConflict, "NO_BOX", number+" was packed without its box. Record the box on its page first: Shiprocket needs the weight.")
	}
	return nil
}

// shiprocketRow is one line of an order as Shiprocket's columns want it.
func shiprocketRow(r dbq.ShiprocketLinesRow) []string {
	first, last, _ := strings.Cut(strings.TrimSpace(r.ShipName), " ")
	line2 := strings.Join(nonEmptyStr(r.ShipLine2, r.ShipLandmark), ", ")
	name := strings.Join(nonEmptyStr(v(r.ProductName), v(r.Size), v(r.Colour)), ", ")
	paid := ""
	if r.PaidAt.Valid {
		paid = r.PaidAt.Time.In(gst.IST).Format("02-01-2006 15:04")
	}
	row := make([]string, len(shiprocketHead))
	set := func(col, val string) {
		for i, h := range shiprocketHead {
			if h == col {
				row[i] = val
				return
			}
		}
		panic("shiprocket: no column " + col) // a typo here is caught by the tests, never by a shopper
	}
	set("*Order Id", v(r.Number))
	set("Order Date as dd-mm-yyyy hh:MM", paid)
	set("*Channel", "Custom")
	set("*Payment Method(COD/Prepaid)", "Prepaid")
	set("*Customer First Name", cell(first))
	set("Customer Last Name", cell(last))
	set("*Customer Mobile", mobile(r.ShipPhone))
	set("*Shipping Address Line 1", cell(r.ShipLine1))
	set("Shipping Address Line 2", cell(line2))
	set("*Shipping Address Country", "India")
	set("*Shipping Address State", gst.StateName(r.ShipStateCode))
	set("*Shipping Address City", cell(r.ShipCity))
	set("*Shipping Address Postcode", digits(r.ShipPincode))
	set("*Master SKU", cell(v(r.Sku)))
	set("*Product Name", cell(name))
	set("*Product Quantity", strconv.Itoa(int(v(r.Quantity))))
	set("*Selling Price(Per Unit Item, Inclusive of Tax)", rupees(v(r.UnitPricePaise)))
	set("Discount(Per Unit Item)", "0")
	set("Shipping Charges(Per Order)", "0")
	set("COD Charges(Per Order)", "0")
	set("Gift Wrap Charges(Per Order)", "0")
	set("Total Discount (Per Order)", rupees(v(r.DiscountPaise))) // what the shopper saved, so the declared value is what was paid
	set("*Partial COD (Yes/No)", "No")
	set("*Length (cm)", strconv.Itoa(int(v(r.LengthCm))))
	set("*Breadth (cm)", strconv.Itoa(int(v(r.WidthCm))))
	set("*Height (cm)", strconv.Itoa(int(v(r.HeightCm))))
	set("*Weight Of Shipment(kg)", strconv.FormatFloat(float64(v(r.WeightG))/1000, 'f', 3, 64))
	set("Send Notification(True/False)", "False")
	set("HSN Code", digits(r.Hsn))
	return row
}

func nonEmptyStr(ss ...string) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
