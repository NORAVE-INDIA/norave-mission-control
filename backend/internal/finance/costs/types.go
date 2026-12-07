// Package costs keeps what one piece of each size costs to buy (Phase 11, step 11b): the cost, the vendor and from which
// day (IST), as a history like prices. Only money roles see or set it, and it never reaches catalog reads, the store or
// MCP catalog tools. Every action is a service method with its permission and audit inside, so the MCP server (Phase 18)
// can call it as the screens do. Plan: norave-workspace/08-strategy/tech/PHASE-11-COSTS-PLAN.md.
package costs

import (
	"slices"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// Limits, the same as the table's.
const (
	// MaxCostPaise is the most one piece may cost to buy: ₹10,00,000.
	MaxCostPaise = 100_000_000
	maxNote      = 200
	maxSizes     = 200
)

// Actor is who is asking, with their role and whether they are a partner.
type Actor struct {
	ID      string
	Name    string
	Role    string
	Partner bool
}

// Input is a cost set for one or more sizes of a product. StartsOn is a day written 2026-12-06 (IST), today when empty.
type Input struct {
	VariantIDs []string `json:"variant_ids" validate:"max=200"`
	CostPaise  int64    `json:"cost_paise"`
	VendorID   string   `json:"vendor_id" validate:"max=40"`
	StartsOn   string   `json:"starts_on" validate:"max=10"`
	Note       string   `json:"note" validate:"max=1000"`
}

// Row is one purchase cost of a size. EndsOn is empty while it is the cost now; ReplacedAt is set when a cost with the
// same first day took its place.
type Row struct {
	ID            string     `json:"id"`
	VariantID     string     `json:"variant_id"`
	CostPaise     int64      `json:"cost_paise"`
	VendorID      string     `json:"vendor_id"`
	VendorName    string     `json:"vendor_name"`
	StartsOn      string     `json:"starts_on"`
	EndsOn        string     `json:"ends_on"`
	Note          string     `json:"note"`
	CreatedByName string     `json:"created_by_name"`
	CreatedAt     time.Time  `json:"created_at"`
	ReplacedAt    *time.Time `json:"replaced_at"`
}

// Pick is a vendor the cost form offers.
type Pick struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Costs is every purchase cost of a product's sizes, the vendors to pick from and whether the person may set one.
type Costs struct {
	Items     []Row  `json:"items"`
	Vendors   []Pick `json:"vendors"`
	CanManage bool   `json:"can_manage"`
}

// today is the day in IST.
func today(now time.Time) string { return now.In(gst.IST).Format(time.DateOnly) }

// clean checks a typed cost and returns it tidied, with the problem per field. The sizes and the vendor are checked
// against the database in the service.
func clean(in Input, now time.Time) (Input, map[string]string) {
	bad := map[string]string{}
	out := Input{CostPaise: in.CostPaise, VendorID: strings.TrimSpace(in.VendorID), StartsOn: strings.TrimSpace(in.StartsOn), Note: strings.TrimSpace(in.Note)}
	for _, id := range in.VariantIDs {
		id = strings.TrimSpace(id)
		if !auth.IsUUID(id) {
			bad["variant_ids"] = "Pick the sizes again."
			break
		}
		if !slices.Contains(out.VariantIDs, id) {
			out.VariantIDs = append(out.VariantIDs, id)
		}
	}
	if _, done := bad["variant_ids"]; !done && (len(out.VariantIDs) == 0 || len(out.VariantIDs) > maxSizes) {
		bad["variant_ids"] = "Pick at least one size."
	}
	slices.Sort(out.VariantIDs) // the same order every time, so two saves lock rows in the same order
	if in.CostPaise < 1 || in.CostPaise > MaxCostPaise {
		bad["cost_paise"] = "Write what one piece costs to buy, up to ₹10,00,000."
	}
	if out.VendorID != "" && !auth.IsUUID(out.VendorID) {
		bad["vendor_id"] = "Pick the vendor again."
	}
	day := today(now)
	if out.StartsOn == "" {
		out.StartsOn = day
	} else if _, err := time.Parse(time.DateOnly, out.StartsOn); err != nil {
		bad["starts_on"] = "Pick the day this cost starts."
	} else if out.StartsOn > day {
		bad["starts_on"] = "Pick today or an earlier day."
	}
	if len([]rune(out.Note)) > maxNote {
		bad["note"] = "Keep the note to 200 characters."
	}
	return out, bad
}
