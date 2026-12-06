// Package vendors keeps the people and companies NORAVÉ buys from or pays (Phase 11, step 11a): added by hand or made
// from a lead, picked on an expense, switched off and never removed. Every action is a service method with its
// permission and audit inside, so the MCP server (Phase 18) can call it as the screens do.
// Plan: norave-workspace/08-strategy/tech/PHASE-11-COSTS-PLAN.md.
package vendors

import (
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// Limits on what is typed, the same as the table's.
const (
	maxName  = 120
	maxMakes = 200
	maxPhone = 40
	maxEmail = 200
	maxNotes = 500
)

// Actor is who is asking, with their role and whether they are a partner.
type Actor struct {
	ID      string
	Name    string
	Role    string
	Partner bool
}

// Input is a vendor as typed. Version is the one the editor read (0 for a new one).
type Input struct {
	Version int    `json:"version" validate:"min=0,max=1000000"`
	Name    string `json:"name" validate:"max=500"`
	GSTIN   string `json:"gstin" validate:"max=40"`
	Makes   string `json:"makes" validate:"max=1000"`
	Phone   string `json:"phone" validate:"max=200"`
	Email   string `json:"email" validate:"max=1000"`
	Notes   string `json:"notes" validate:"max=3000"`
	// Active left out keeps what is stored (a new vendor starts active), so a save that omits it never switches one off.
	Active *bool `json:"active"`
}

// Line is one vendor in the list.
type Line struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	GSTIN  string `json:"gstin"`
	Makes  string `json:"makes"`
	Phone  string `json:"phone"`
	Active bool   `json:"active"`
	// BIS is its BIS line (12d), nil for someone who does not see purchase orders.
	BIS *BIS `json:"bis"`
}

// List is a page of vendors.
type List struct {
	Items []Line `json:"items"`
	Total int    `json:"total"`
}

// SpendLine is one recent expense with a vendor.
type SpendLine struct {
	ID           string `json:"id"`
	ExpenseDate  string `json:"expense_date"`
	TotalPaise   int64  `json:"total_paise"`
	CategoryName string `json:"category_name"`
	Description  string `json:"description"`
}

// Spend is what was spent with a vendor, for people who see expenses.
type Spend struct {
	TotalPaise int64       `json:"total_paise"`
	Expenses   int         `json:"expenses"`
	Recent     []SpendLine `json:"recent"`
}

// VendorPO is one of a vendor's purchase orders, without amounts.
type VendorPO struct {
	ID         string `json:"id"`
	Number     string `json:"number"`
	State      string `json:"state"`
	ExpectedOn string `json:"expected_on"`
	Pieces     int    `json:"pieces"`
}

// Vendor is one vendor in full.
type Vendor struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	GSTIN         string    `json:"gstin"`
	Makes         string    `json:"makes"`
	Phone         string    `json:"phone"`
	Email         string    `json:"email"`
	Notes         string    `json:"notes"`
	Active        bool      `json:"active"`
	LeadID        string    `json:"lead_id"`
	LeadName      string    `json:"lead_name"`
	Version       int       `json:"version"`
	CreatedByName string    `json:"created_by_name"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedByName string    `json:"updated_by_name"`
	UpdatedAt     time.Time `json:"updated_at"`
	// Spend is nil for someone who does not see expenses (operations).
	Spend *Spend `json:"spend"`
	// PurchaseOrders are its POs, newest first (Phase 12a); nil for someone who does not see purchase orders.
	PurchaseOrders []VendorPO `json:"purchase_orders"`
	// CanChange says whether the person asking may edit it.
	CanChange bool `json:"can_change"`
	// Licences are its BIS licences kept (12d) and BIS its line today; nil for someone who does not see purchase orders.
	Licences          []Licence `json:"licences"`
	BIS               *BIS      `json:"bis"`
	CanChangeLicences bool      `json:"can_change_licences"`
}

func tooLong(s string, limit int) bool { return len([]rune(s)) > limit }

// clean checks a typed vendor and returns it tidied, with the problem per field.
func clean(in Input) (Input, map[string]string) {
	bad := map[string]string{}
	out := in
	out.Name = strings.Join(strings.Fields(in.Name), " ")
	out.Makes = strings.TrimSpace(in.Makes)
	out.Phone = strings.TrimSpace(in.Phone)
	out.Email = strings.TrimSpace(in.Email)
	out.Notes = strings.TrimSpace(in.Notes)
	switch {
	case out.Name == "":
		bad["name"] = "Write the vendor's name."
	case tooLong(out.Name, maxName):
		bad["name"] = fmt.Sprintf("Keep it to %d letters.", maxName)
	}
	out.GSTIN = ""
	if strings.TrimSpace(in.GSTIN) != "" {
		reg, err := gst.ParseGSTIN(in.GSTIN)
		if err != nil {
			bad["gstin"] = strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
		} else {
			out.GSTIN = reg.Number
		}
	}
	if tooLong(out.Makes, maxMakes) {
		bad["makes"] = fmt.Sprintf("Keep it to %d letters.", maxMakes)
	}
	if tooLong(out.Phone, maxPhone) {
		bad["phone"] = fmt.Sprintf("Keep it to %d letters.", maxPhone)
	}
	if out.Email != "" {
		if a, err := mail.ParseAddress(out.Email); err != nil || a.Address != out.Email || tooLong(out.Email, maxEmail) {
			bad["email"] = "Write one email address, like name@example.com."
		}
	}
	if tooLong(out.Notes, maxNotes) {
		bad["notes"] = fmt.Sprintf("Keep it to %d letters.", maxNotes)
	}
	return out, bad
}
