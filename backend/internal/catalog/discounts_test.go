package catalog

import (
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const (
	someProduct  = "11111111-1111-4111-8111-111111111111"
	otherProduct = "22222222-2222-4222-8222-222222222222"
)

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
		{"percent of 100 is allowed", func(in *DiscountInput) { in.Value = 100 }, ""},
		{"percent above 100", func(in *DiscountInput) { in.Value = 101 }, "value"},
		{"percent of 0", func(in *DiscountInput) { in.Value = 0 }, "value"},
		{"a flat amount", func(in *DiscountInput) { in.Kind, in.Value = "flat", 200 }, ""},
		{"a flat amount too big", func(in *DiscountInput) { in.Kind, in.Value = "flat", MaxCodeFlat+1 }, "value"},
		{"chosen with nothing chosen", func(in *DiscountInput) { in.AppliesTo = "chosen" }, "targets"},
		{"chosen with a product", func(in *DiscountInput) {
			in.AppliesTo, in.Targets = "chosen", []CodeTarget{{ProductID: someProduct}}
		}, ""},
		{"chosen with a broken id", func(in *DiscountInput) {
			in.AppliesTo, in.Targets = "chosen", []CodeTarget{{ProductID: "x"}}
		}, "targets.0"},
		{"neither all nor chosen", func(in *DiscountInput) { in.AppliesTo = "some" }, "applies_to"},
		{"a saving on each product", func(in *DiscountInput) {
			in.AppliesTo, in.Kind, in.Value = "each", "", 0
			in.Targets = []CodeTarget{{ProductID: someProduct, Kind: "flat", Value: 300}, {ProductID: otherProduct, Kind: "percent", Value: 15}}
		}, ""},
		{"each with nothing chosen", func(in *DiscountInput) { in.AppliesTo = "each" }, "targets"},
		{"each with a product without a saving", func(in *DiscountInput) {
			in.AppliesTo, in.Targets = "each", []CodeTarget{{ProductID: someProduct}}
		}, "targets.0"},
		{"each with one size", func(in *DiscountInput) {
			in.AppliesTo, in.Targets = "each", []CodeTarget{{ProductID: someProduct, VariantID: otherProduct, Kind: "percent", Value: 10}}
		}, "targets.0"},
		{"each with a percent above 100", func(in *DiscountInput) {
			in.AppliesTo, in.Targets = "each", []CodeTarget{{ProductID: someProduct, Kind: "percent", Value: 101}}
		}, "targets.0"},
		{"one product twice", func(in *DiscountInput) {
			in.AppliesTo = "each"
			in.Targets = []CodeTarget{{ProductID: someProduct, Kind: "percent", Value: 10}, {ProductID: someProduct, Kind: "flat", Value: 100}}
		}, "targets.1"},
		{"a negative minimum", func(in *DiscountInput) { in.MinOrderRupees = -1 }, "min_order_rupees"},
		{"a limit of 0 uses", func(in *DiscountInput) { in.MaxUses = &zero }, "max_uses"},
		{"a limit of 10 uses", func(in *DiscountInput) { in.MaxUses = &ten }, ""},
		{"0 uses each", func(in *DiscountInput) { in.MaxPerPerson = 0 }, "max_per_person"},
		{"ends before it starts", func(in *DiscountInput) { in.StartsAt, in.EndsAt = &start, &before }, "ends_at"},
		{"a creator too long", func(in *DiscountInput) { in.Creator = strings.Repeat("a", MaxCodeCreator+1) }, "creator"},
		{"kept for one shopper", func(in *DiscountInput) { in.ForCustomerID = strPtr(someProduct) }, ""},
		{"left out keeps the shopper as it was", func(in *DiscountInput) { in.ForCustomerID = nil }, ""},
		{"everyone again", func(in *DiscountInput) { in.ForCustomerID = strPtr("") }, ""},
		{"kept for a broken id", func(in *DiscountInput) { in.ForCustomerID = strPtr("riya") }, "for_customer_id"},
		{"a batch kept for one shopper", func(in *DiscountInput) {
			n := 50
			in.Code, in.BatchSize, in.MaxUses, in.ForCustomerID = "DIWALI", &n, &ten, strPtr(someProduct)
		}, "for_customer_id"},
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
	// A code with a saving on each product takes the first one's as its own, so older readers see a valid code, and a
	// chosen code drops any saving sent with a product: it gives the code's one saving.
	each := goodCode()
	each.AppliesTo, each.Kind, each.Value = "each", "", 0
	each.Targets = []CodeTarget{{ProductID: someProduct, Kind: "flat", Value: 300}, {ProductID: otherProduct, Kind: "percent", Value: 15}}
	if out, _ := cleanCode(each); out.Kind != "flat" || out.Value != 300 || out.Targets[1].Value != 15 {
		t.Errorf("a code with a saving on each kept %s %d, targets %v", out.Kind, out.Value, out.Targets)
	}
	chosen := goodCode()
	chosen.AppliesTo, chosen.Targets = "chosen", []CodeTarget{{ProductID: someProduct, Kind: "flat", Value: 300}}
	if out, _ := cleanCode(chosen); out.Targets[0].Kind != "" || out.Targets[0].Value != 0 || out.Kind != "percent" {
		t.Errorf("a chosen code kept a saving on its product: %v", out.Targets)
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

// Phase 7e2: a batch's codes are the start, a dash and 8 letters and numbers without look-alikes, and differ.
func TestBatchCode(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c, err := batchCode("DIWALI")
		if err != nil {
			t.Fatal(err)
		}
		tail, ok := strings.CutPrefix(c, "DIWALI-")
		if !ok || len(tail) != batchTail || strings.ContainsAny(tail, "0O1IL") || !codeRe.MatchString(c) {
			t.Fatalf("code %q", c)
		}
		seen[c] = true
	}
	if len(seen) < 199 {
		t.Errorf("only %d different codes in 200", len(seen))
	}
}

// A batch asks for 1 to 500 codes, a start short enough to type, and a limit on each code.
func TestCleanBatch(t *testing.T) {
	one := 1
	for name, c := range map[string]struct {
		size, uses *int
		code       string
		bad        string
	}{
		"fine":            {size: ptrInt(200), uses: &one, code: "DIWALI"},
		"none":            {size: ptrInt(0), uses: &one, code: "DIWALI", bad: "batch_size"},
		"too many":        {size: ptrInt(501), uses: &one, code: "DIWALI", bad: "batch_size"},
		"long start":      {size: ptrInt(5), uses: &one, code: "SIXTEENLETTERSXX", bad: "code"},
		"no limit a code": {size: ptrInt(5), uses: nil, code: "DIWALI", bad: "max_uses"},
	} {
		in := goodCode()
		in.Code, in.BatchSize, in.MaxUses = c.code, c.size, c.uses
		_, bad := cleanCode(in)
		if c.bad == "" && len(bad) != 0 || c.bad != "" && bad[c.bad] == "" {
			t.Errorf("%s: %v", name, bad)
		}
	}
}

func ptrInt(n int) *int { return &n }

// Who a code is kept for is said only to roles that see People; the rest learn only that it is kept for one shopper.
func TestHidePerson(t *testing.T) {
	for _, tc := range []struct {
		role string
		see  bool
	}{{auth.RoleOwner, true}, {auth.RoleAdmin, true}, {auth.RoleOperations, true}, {auth.RoleEditor, false}, {auth.RoleFinance, false}, {auth.RoleViewer, false}} {
		c := DiscountCode{ForPerson: &CodePerson{ID: someProduct, Name: "Riya Sharma", Email: "riya@example.com"}}
		hidePerson(tc.role, &c)
		if got := c.ForPerson.Email != "" && c.ForPerson.ID != ""; got != tc.see || c.ForPerson.Hidden == tc.see {
			t.Errorf("%s: person %+v", tc.role, c.ForPerson)
		}
	}
	everyone := DiscountCode{}
	hidePerson(auth.RoleViewer, &everyone)
	if everyone.ForPerson != nil {
		t.Error("a code for everyone gained a person")
	}
}

func strPtr(s string) *string { return &s }
