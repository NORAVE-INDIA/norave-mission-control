package catalog

import (
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const someProduct = "11111111-1111-4111-8111-111111111111"

func goodCode() DiscountInput {
	return DiscountInput{Code: " welcome10 ", Kind: "percent", Value: 10, AppliesTo: "all", MaxPerPerson: 1}
}

// Every rule of a code, field by field, in the words the screen shows.
func TestCleanCode(t *testing.T) {
	ten, zero := 10, 0
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	before := start.Add(-time.Hour)
	for _, tc := range []struct {
		name  string
		edit  func(*DiscountInput)
		field string
	}{
		{"a good code, cleaned to upper case", func(*DiscountInput) {}, ""},
		{"too short", func(in *DiscountInput) { in.Code = "AB" }, "code"},
		{"a space inside", func(in *DiscountInput) { in.Code = "WELCOME 10" }, "code"},
		{"a dash at the end", func(in *DiscountInput) { in.Code = "WELCOME-" }, "code"},
		{"no kind", func(in *DiscountInput) { in.Kind = "" }, "kind"},
		{"percent above 90", func(in *DiscountInput) { in.Value = 91 }, "value"},
		{"percent of 0", func(in *DiscountInput) { in.Value = 0 }, "value"},
		{"a flat amount", func(in *DiscountInput) { in.Kind, in.Value = "flat", 200 }, ""},
		{"a flat amount too big", func(in *DiscountInput) { in.Kind, in.Value = "flat", MaxCodeFlat + 1 }, "value"},
		{"chosen with nothing chosen", func(in *DiscountInput) { in.AppliesTo = "chosen" }, "targets"},
		{"chosen with a product", func(in *DiscountInput) {
			in.AppliesTo, in.Targets = "chosen", []CodeTarget{{ProductID: someProduct}}
		}, ""},
		{"chosen with a broken id", func(in *DiscountInput) {
			in.AppliesTo, in.Targets = "chosen", []CodeTarget{{ProductID: "x"}}
		}, "targets.0"},
		{"neither all nor chosen", func(in *DiscountInput) { in.AppliesTo = "some" }, "applies_to"},
		{"a negative minimum", func(in *DiscountInput) { in.MinOrderRupees = -1 }, "min_order_rupees"},
		{"a limit of 0 uses", func(in *DiscountInput) { in.MaxUses = &zero }, "max_uses"},
		{"a limit of 10 uses", func(in *DiscountInput) { in.MaxUses = &ten }, ""},
		{"0 uses each", func(in *DiscountInput) { in.MaxPerPerson = 0 }, "max_per_person"},
		{"ends before it starts", func(in *DiscountInput) { in.StartsAt, in.EndsAt = &start, &before }, "ends_at"},
		{"a creator too long", func(in *DiscountInput) { in.Creator = strings.Repeat("a", MaxCodeCreator+1) }, "creator"},
	} {
		in := goodCode()
		tc.edit(&in)
		out, bad := cleanCode(in)
		if tc.field == "" && len(bad) != 0 {
			t.Errorf("%s: refused %v", tc.name, bad)
		}
		if tc.field != "" && bad[tc.field] == "" {
			t.Errorf("%s: no problem on %s (got %v)", tc.name, tc.field, bad)
		}
		if tc.field == "" && out.Code != "WELCOME10" {
			t.Errorf("%s: code kept as %q", tc.name, out.Code)
		}
	}
	// A code for every product forgets any products sent with it, so it can never cover only a few by mistake.
	in := goodCode()
	in.Targets = []CodeTarget{{ProductID: someProduct}}
	if out, _ := cleanCode(in); out.Targets != nil {
		t.Errorf("an all-products code kept targets %v", out.Targets)
	}
}

// What is kept is basis points and paise; what the screen shows is whole percent and rupees.
func TestCodeUnits(t *testing.T) {
	if got := codeUnits(15); got != 1500 {
		t.Errorf("15 percent kept as %d, want 1500 basis points", got)
	}
	v := codeView(dbq.CatalogDiscountCode{Kind: "flat", Value: 20000, MinOrderPaise: 150000, MaxPerPerson: 1}, 0)
	if v.Value != 200 || v.MinOrderRupees != 1500 {
		t.Errorf("flat ₹200 with a ₹1,500 minimum shows %d and %d", v.Value, v.MinOrderRupees)
	}
}

// Only owners and admins change codes; the others are told why.
func TestCanManageCodes(t *testing.T) {
	for role, ok := range map[string]bool{
		auth.RoleOwner: true, auth.RoleAdmin: true, auth.RoleEditor: false, auth.RoleOperations: false, auth.RoleFinance: false, auth.RoleViewer: false,
	} {
		err := canManageCodes(Actor{Role: role})
		if (err == nil) != ok {
			t.Errorf("%s: %v", role, err)
		}
		if err != nil && !strings.Contains(err.Error(), "Only owners and admins change prices and codes.") {
			t.Errorf("%s told %q", role, err)
		}
	}
}
