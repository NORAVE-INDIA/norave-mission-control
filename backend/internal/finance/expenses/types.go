// Package expenses keeps the company's costs (Phase 9, step 9b): added by hand, each split between the partners when
// saved, never removed (deleted with a reason). Every action is a service method with its permission and audit inside,
// so the MCP server (Phase 18) can call it as the screens do. Plan: norave-workspace/08-strategy/tech/PHASE-9-EXPENSES-PLAN.md.
package expenses

import (
	"fmt"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// Limits on what is typed.
const (
	MaxTotalPaise = 100_000_000_00 // ₹100 crore, far beyond any one expense
	maxVendor     = 120
	maxBill       = 40
	maxDesc       = 300
	maxNotes      = 500
	maxReason     = 300
	// The parts of a bill may differ from its total by up to ₹1 (bills round).
	roundingPaise = 100
)

// Actor is who is asking, with their role and whether they are a partner.
type Actor struct {
	ID      string
	Name    string
	Role    string
	Partner bool
}

// Part is one partner's part of a split: their percent in basis points, or their amount in paise, by the split mode.
type Part struct {
	PartnerID string `json:"partner_id" validate:"max=40"`
	Value     int64  `json:"value"`
}

// Input is an expense as typed. Version is the one the editor read (0 for a new one); PartnerRevision is the partners'
// revision the form split by (a new expense only).
type Input struct {
	Version         int    `json:"version" validate:"min=0,max=1000000"`
	PartnerRevision int    `json:"partner_revision" validate:"min=0,max=1000000"`
	ExpenseDate     string `json:"expense_date" validate:"max=10"`
	BillDate        string `json:"bill_date" validate:"max=10"`
	VendorName      string `json:"vendor_name" validate:"max=500"`
	VendorGSTIN     string `json:"vendor_gstin" validate:"max=40"`
	// VendorID names one of the vendors (11a), or is empty; the name typed is kept as saved either way.
	VendorID         string `json:"vendor_id" validate:"max=40"`
	BillNumber       string `json:"bill_number" validate:"max=200"`
	CategoryID       string `json:"category_id" validate:"max=40"`
	Description      string `json:"description" validate:"max=2000"`
	PaymentMode      string `json:"payment_mode" validate:"max=10"`
	PaidBy           string `json:"paid_by" validate:"max=10"`
	PaidByPartner    string `json:"paid_by_partner" validate:"max=40"`
	TaxablePaise     int64  `json:"taxable_paise"`
	CGSTPaise        int64  `json:"cgst_paise"`
	SGSTPaise        int64  `json:"sgst_paise"`
	IGSTPaise        int64  `json:"igst_paise"`
	CessPaise        int64  `json:"cess_paise"`
	TotalPaise       int64  `json:"total_paise"`
	PlaceOfSupply    string `json:"place_of_supply" validate:"max=4"`
	ReverseCharge    bool   `json:"reverse_charge"`
	InputCredit      string `json:"input_credit" validate:"max=10"`
	SplitMode        string `json:"split_mode" validate:"max=10"`
	Split            []Part `json:"split" validate:"max=50"`
	Notes            string `json:"notes" validate:"max=3000"`
	ConfirmDuplicate bool   `json:"confirm_duplicate"`
	// PurchaseOrderID names the order this pays (12b2), and PurchasePart whether it is the goods or freight and packing
	// ("extra"). Only people who see purchase orders set it; for anyone else the expense keeps what it had. Left out
	// (nil) also keeps what it had, so a caller that does not know about orders never clears a link.
	PurchaseOrderID *string `json:"purchase_order_id" validate:"omitempty,max=40"`
	PurchasePart    *string `json:"purchase_part" validate:"omitempty,max=10"`
	// AddBills are the person's own waiting bills to put on; RemoveBills are bills to take off (they are kept).
	AddBills    []string `json:"add_bills" validate:"max=10"`
	RemoveBills []string `json:"remove_bills" validate:"max=10"`
	// recurring is set only by the recurring costs worker (11c): the cost and month this expense is for. Never from JSON.
	recurring *recurringTag
}

// Share is one partner's part of a saved expense.
type Share struct {
	PartnerID   string `json:"partner_id"`
	Name        string `json:"name"`
	Weight      int64  `json:"weight"`
	AmountPaise int64  `json:"amount_paise"`
}

// Expense is one expense in full.
type Expense struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	ExpenseDate   string `json:"expense_date"`
	BillDate      string `json:"bill_date"`
	VendorName    string `json:"vendor_name"`
	VendorGSTIN   string `json:"vendor_gstin"`
	VendorID      string `json:"vendor_id"`
	BillNumber    string `json:"bill_number"`
	CategoryID    string `json:"category_id"`
	CategoryName  string `json:"category_name"`
	Description   string `json:"description"`
	PaymentMode   string `json:"payment_mode"`
	PaidBy        string `json:"paid_by"`
	PaidByPartner string `json:"paid_by_partner"`
	PaidByName    string `json:"paid_by_name"`
	TaxablePaise  int64  `json:"taxable_paise"`
	CGSTPaise     int64  `json:"cgst_paise"`
	SGSTPaise     int64  `json:"sgst_paise"`
	IGSTPaise     int64  `json:"igst_paise"`
	CessPaise     int64  `json:"cess_paise"`
	TotalPaise    int64  `json:"total_paise"`
	PlaceOfSupply string `json:"place_of_supply"`
	ReverseCharge bool   `json:"reverse_charge"`
	InputCredit   string `json:"input_credit"`
	// The purchase order it pays, as PO-0007, and goods or extra (12b2).
	PurchaseOrderID     string `json:"purchase_order_id"`
	PurchaseOrderNumber string `json:"purchase_order_number"`
	PurchasePart        string `json:"purchase_part"`
	// Credit is where its GST credit stands (11d).
	Credit          Credit     `json:"credit"`
	SplitMode       string     `json:"split_mode"`
	PartnerRevision int        `json:"partner_revision"`
	Notes           string     `json:"notes"`
	Version         int        `json:"version"`
	CreatedByName   string     `json:"created_by_name"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedByName   string     `json:"updated_by_name"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedByName   string     `json:"deleted_by_name,omitempty"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
	DeleteReason    string     `json:"delete_reason,omitempty"`
	Shares          []Share    `json:"shares"`
	Bills           []Bill     `json:"bills"`
	// CanChange says whether the person asking may edit or delete it (a partner without money rights: only their own).
	CanChange bool `json:"can_change"`
}

// Line is one expense in the list.
type Line struct {
	ID           string  `json:"id"`
	ExpenseDate  string  `json:"expense_date"`
	VendorName   string  `json:"vendor_name"`
	BillNumber   string  `json:"bill_number"`
	CategoryName string  `json:"category_name"`
	Description  string  `json:"description"`
	PaidBy       string  `json:"paid_by"`
	PaidByName   string  `json:"paid_by_name"`
	TotalPaise   int64   `json:"total_paise"`
	GSTPaise     int64   `json:"gst_paise"`
	Shares       []Share `json:"shares"`
}

// Category is a kind of expense, with whether its GST may be claimed back.
type Category struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	InputCredit string `json:"input_credit"`
}

// RecentPayee is someone paid lately and the category they had last time.
type RecentPayee struct {
	Name       string `json:"name"`
	VendorID   string `json:"vendor_id"`
	CategoryID string `json:"category_id"`
}

// Recent is the Quick add defaults: recent payees, and the payment mode the person asking used last ("" for none).
type Recent struct {
	Payees      []RecentPayee `json:"payees"`
	PaymentMode string        `json:"payment_mode"`
}

// PurchasePick is an order an expense may name (12b2).
type PurchasePick struct {
	ID         string `json:"id"`
	Number     string `json:"number"`
	VendorName string `json:"vendor_name"`
}

// VendorPick is an active vendor the form picks from (11a), filling the name and GSTIN.
type VendorPick struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	GSTIN string `json:"gstin"`
}

// PartnerNow is an active partner, as a new expense splits between them.
type PartnerNow struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	ShareBP int    `json:"share_bp"`
	// Me is the person asking.
	Me bool `json:"me"`
}

// Month is the tiles: the month, everything spent in it, the GST in it, and the asking partner's share.
type Month struct {
	Month      string `json:"month"`
	TotalPaise int64  `json:"total_paise"`
	GSTPaise   int64  `json:"gst_paise"`
	SharePaise *int64 `json:"share_paise"`
	Expenses   int    `json:"expenses"`
	// ByCategory is the month's spend per category, largest first, for the chart (9e3).
	ByCategory []CategoryTotal `json:"by_category"`
}

// CategoryTotal is one bar of the month's chart.
type CategoryTotal struct {
	CategoryID string `json:"category_id"`
	Name       string `json:"name"`
	TotalPaise int64  `json:"total_paise"`
	Expenses   int    `json:"expenses"`
}

// List is a page of expenses, with what the form and the tiles need.
type List struct {
	Items      []Line       `json:"items"`
	Total      int          `json:"total"`
	Month      Month        `json:"month"`
	Categories []Category   `json:"categories"`
	Partners   []PartnerNow `json:"partners"`
	Vendors    []VendorPick `json:"vendors"`
	// Recent is what Quick add (9e1) fills from: the last payees with their last category, and how the person asking paid last.
	Recent Recent `json:"recent"`
	// PurchaseOrders are the orders an expense may name (12b2); nil for someone who does not see purchase orders.
	PurchaseOrders []PurchasePick `json:"purchase_orders"`
	// ScanReady says whether Scan a bill (9e2) can read a photo now: file storage and a Groq key.
	ScanReady bool `json:"scan_ready"`
	Revision  int  `json:"revision"`
	Equal     bool `json:"equal"`
}

// Filter is the list's settings: a month (YYYY-MM), a category, a partner, a search, and the page.
type Filter struct {
	Month      string
	CategoryID string
	PartnerID  string
	Q          string
	Page       int
	Size       int
}

var payModes = map[string]bool{"upi": true, "bank": true, "card": true, "cash": true, "other": true}

func parseDay(s string) (time.Time, bool) {
	t, err := time.ParseInLocation(time.DateOnly, s, gst.IST)
	return t, err == nil
}

// clean checks a typed expense and returns it tidied, with the problem per field. Partners, the category and the split
// are checked against the database in the service.
func clean(in Input, now time.Time) (Input, map[string]string) {
	bad := map[string]string{}
	out := in
	out.VendorName = strings.TrimSpace(in.VendorName)
	out.VendorID = strings.TrimSpace(in.VendorID)
	out.BillNumber = strings.TrimSpace(in.BillNumber)
	out.Description = strings.TrimSpace(in.Description)
	out.Notes = strings.TrimSpace(in.Notes)
	tomorrow := now.In(gst.IST).AddDate(0, 0, 1)
	if d, ok := parseDay(in.ExpenseDate); !ok {
		bad["expense_date"] = "Choose the day the money went out."
	} else if d.After(tomorrow) {
		bad["expense_date"] = "That day has not come yet."
	}
	if in.BillDate != "" {
		if d, ok := parseDay(in.BillDate); !ok || d.After(tomorrow) {
			bad["bill_date"] = "Choose the date on the bill, or leave it empty."
		}
	}
	switch n := len([]rune(out.VendorName)); {
	case n == 0:
		bad["vendor_name"] = "Write who was paid."
	case n > maxVendor:
		bad["vendor_name"] = fmt.Sprintf("Keep it to %d letters.", maxVendor)
	}
	if strings.TrimSpace(in.VendorGSTIN) != "" {
		reg, err := gst.ParseGSTIN(in.VendorGSTIN)
		if err != nil {
			bad["vendor_gstin"] = strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
		} else {
			out.VendorGSTIN = reg.Number
		}
	} else {
		out.VendorGSTIN = ""
	}
	if len([]rune(out.BillNumber)) > maxBill {
		bad["bill_number"] = fmt.Sprintf("Keep it to %d letters.", maxBill)
	}
	if len([]rune(out.Description)) > maxDesc {
		bad["description"] = fmt.Sprintf("Keep it to %d letters.", maxDesc)
	}
	if len([]rune(out.Notes)) > maxNotes {
		bad["notes"] = fmt.Sprintf("Keep it to %d letters.", maxNotes)
	}
	// Said with the other fields, so an empty form names every gap at once (the service checks the category is real).
	if strings.TrimSpace(in.CategoryID) == "" {
		bad["category_id"] = "Choose a category."
	}
	if !payModes[in.PaymentMode] {
		bad["payment_mode"] = "Choose how it was paid."
	}
	switch in.PaidBy {
	case "company":
		out.PaidByPartner = ""
	case "partner":
		if in.PaidByPartner == "" {
			bad["paid_by_partner"] = "Choose the partner who paid."
		}
	default:
		bad["paid_by"] = "Choose who paid: the company or a partner."
	}
	switch {
	case in.TotalPaise <= 0:
		bad["total_paise"] = "Give the amount paid."
	case in.TotalPaise > MaxTotalPaise:
		bad["total_paise"] = "That is more than one expense can be. Check the amount for an extra zero."
	}
	for f, v := range map[string]int64{"taxable_paise": in.TaxablePaise, "cgst_paise": in.CGSTPaise, "sgst_paise": in.SGSTPaise,
		"igst_paise": in.IGSTPaise, "cess_paise": in.CessPaise} {
		if v < 0 || v > MaxTotalPaise {
			bad[f] = "Give an amount, or 0."
		}
	}
	if in.IGSTPaise > 0 && (in.CGSTPaise > 0 || in.SGSTPaise > 0) {
		bad["igst_paise"] = "A bill has CGST and SGST, or IGST, not both."
	}
	// A bill whose parts are given must add up to what was paid, give or take ₹1 of rounding.
	if parts := in.TaxablePaise + in.CGSTPaise + in.SGSTPaise + in.IGSTPaise + in.CessPaise; parts > 0 && bad["total_paise"] == "" {
		if d := parts - in.TotalPaise; d > roundingPaise || d < -roundingPaise {
			bad["total_paise"] = fmt.Sprintf("The bill's parts add to %s, not %s. Check the amounts.", rupees(parts), rupees(in.TotalPaise))
		}
	}
	if in.PlaceOfSupply != "" && !gst.KnownState(in.PlaceOfSupply) {
		bad["place_of_supply"] = "Choose the state from the list."
	}
	if in.PurchaseOrderID != nil {
		id := strings.TrimSpace(strings.ToLower(*in.PurchaseOrderID))
		part := ""
		if in.PurchasePart != nil {
			part = *in.PurchasePart
		}
		switch {
		case id == "":
			part = ""
		case !auth.IsUUID(id):
			bad["purchase_order_id"] = "Choose an order from the list, or none."
		case part != "goods" && part != "extra":
			bad["purchase_part"] = "Choose whether it pays for the goods, or freight and packing."
		}
		out.PurchaseOrderID, out.PurchasePart = &id, &part
	}
	if in.InputCredit != "" && in.InputCredit != "eligible" && in.InputCredit != "blocked" {
		bad["input_credit"] = "Choose whether its GST may be claimed back."
	}
	switch in.SplitMode {
	case "shares", "percent", "amount":
	default:
		bad["split_mode"] = "Choose how to split it."
	}
	return out, bad
}

// rupees is paise as people read it in a message (the catalog formatter): ₹2,950 or ₹2,950.50.
func rupees(p int64) string { return catalog.FormatRupees(p) }
