package catalog

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Redeem codes (Phase 7, step 7a): a percent or a flat amount off the pieces a code covers. Pricing, not content: live
// when saved, switched off at once, never deleted, so an order always keeps the code it used. Owners and admins change
// codes (price.change); every role sees them. The store reads active codes from catalog_public and counts their uses
// from its own orders. Plan: norave-workspace/08-strategy/tech/PHASE-7-CODES-PLAN.md.

// Limits of a code, in the units the screen shows (whole percent, whole rupees).
const (
	MaxCodeTargets  = 200
	MaxCodePercent  = 100 // up to all of it (owner, 9 Dec 2026): the store still keeps ₹1 a piece, so payment works
	MaxCodeFlat     = 100000
	MaxCodeMinOrder = 10000000
	MaxCodeUses     = 1000000
	// MaxBatchCodes and MaxBatchStart bound a batch of one-off codes (7e2): codes at a time, and the start's length.
	MaxBatchCodes    = 500
	MaxBatchStart    = 15
	MaxCodePerPerson = 100
	MaxCodeCreator   = 60
	MaxCodeNote      = 400
)

var codeRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{2,22}[A-Z0-9]$`)

// The refusals of a code kept for one shopper.
const (
	forOneBatch = "A batch gives one code to each person, so it is not kept for one shopper."
	forOneGone  = "That shopper is not in People any more. Choose them again."
	forOneSent  = "A campaign carries this code to many people. Take it off the campaign first, or make a new code for this shopper."
)

// CodeTarget is a product a chosen code covers, and inside it one size or colour (VariantID set) or every one.
type CodeTarget struct {
	ProductID    string `json:"product_id"`
	VariantID    string `json:"variant_id"`
	ProductName  string `json:"product_name,omitempty"`
	VariantLabel string `json:"variant_label,omitempty"`
	// Kind and Value are this product's own saving on a code with one on each product (applies_to each): whole
	// percent, or whole rupees off each piece. Empty and 0 on every other code.
	Kind  string `json:"kind,omitempty"`
	Value int64  `json:"value,omitempty"`
}

// DiscountCode is a code as the screen shows it. Value is whole percent for percent, whole rupees for flat.
type DiscountCode struct {
	ID             string       `json:"id"`
	Code           string       `json:"code"`
	Kind           string       `json:"kind"`
	Value          int64        `json:"value"`
	AppliesTo      string       `json:"applies_to"`
	TargetCount    int          `json:"target_count"`
	Targets        []CodeTarget `json:"targets,omitempty"`
	MinOrderRupees int64        `json:"min_order_rupees"`
	MaxUses        *int         `json:"max_uses"`
	MaxPerPerson   int          `json:"max_per_person"`
	StartsAt       *time.Time   `json:"starts_at"`
	EndsAt         *time.Time   `json:"ends_at"`
	FirstOrderOnly bool         `json:"first_order_only"`
	Active         bool         `json:"active"`
	Creator        string       `json:"creator"`
	Note           string       `json:"note"`
	Version        int          `json:"version"`
	UpdatedByName  string       `json:"updated_by_name"`
	UpdatedAt      time.Time    `json:"updated_at"`
	// BatchSize is how many one-off codes the offer holds (7e2), nil for a single code; CodesUsed how many of them
	// were used at least once.
	BatchSize *int `json:"batch_size"`
	CodesUsed int  `json:"codes_used"`
	// Uses are the code's paid orders, not cancelled, returned or refunded (Phase 7e); SalesPaise what they came to,
	// only for roles that see money.
	Uses       int    `json:"uses"`
	SalesPaise *int64 `json:"sales_paise,omitempty"`
	// ForPerson is the one shopper the code is kept for (owner, 9 Dec 2026), nil for everyone. Gone is set when they
	// were forgotten from People since: the code then works for nobody.
	ForPerson *CodePerson `json:"for_person"`
	// Offered shows the code in the store's bag to every shopper who can use it (G2); false keeps it for those told of it.
	Offered bool `json:"offered"`
	// EmailedTo is the masked address a save just told of the code; EmailProblem says the email did not go.
	EmailedTo    string `json:"emailed_to,omitempty"`
	EmailProblem string `json:"email_problem,omitempty"`
}

// CodePerson is a shopper a code is kept for, or one to choose.
type CodePerson struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone,omitempty"`
	// Place is the city and pincode of their latest order, to tell two people of one name apart.
	Place string `json:"place,omitempty"`
	Gone  bool   `json:"gone,omitempty"`
	// Hidden is set for a role that may not see People: the code says it is kept for one shopper, never who.
	Hidden bool `json:"hidden,omitempty"`
}

// DiscountInput is a code as typed. Version is the one the editor read (0 for a new code).
type DiscountInput struct {
	Code           string       `json:"code" validate:"max=60"`
	Kind           string       `json:"kind" validate:"max=10"`
	Value          int64        `json:"value"`
	AppliesTo      string       `json:"applies_to" validate:"max=10"`
	Targets        []CodeTarget `json:"targets" validate:"max=500"`
	MinOrderRupees int64        `json:"min_order_rupees"`
	MaxUses        *int         `json:"max_uses"`
	MaxPerPerson   int          `json:"max_per_person"`
	StartsAt       *time.Time   `json:"starts_at"`
	EndsAt         *time.Time   `json:"ends_at"`
	FirstOrderOnly bool         `json:"first_order_only"`
	Creator        string       `json:"creator" validate:"max=300"`
	Note           string       `json:"note" validate:"max=2000"`
	Version        int          `json:"version" validate:"min=0"`
	// BatchSize makes a batch of one-off codes (7e2), read only when the code is made; Code is then how they start.
	BatchSize *int `json:"batch_size"`
	// ForCustomerID keeps the code for one shopper with an account, "" for everyone; left out (nil), a change keeps
	// whom the code was kept for, so an edit that does not know the field never opens a code to everyone.
	ForCustomerID *string `json:"for_customer_id" validate:"omitempty,max=40"`
	// Offered shows the code in the bag; left out (nil), a change keeps it as it was. A batch or a code kept for one
	// shopper is never shown, whatever is sent.
	Offered *bool `json:"offered"`
}

// cleanCode checks a typed code and returns it cleaned, with the problem per field (targets.2). Whether the chosen
// products and sizes exist is checked against the database in SaveDiscountCode.
func cleanCode(in DiscountInput) (DiscountInput, map[string]string) {
	bad := map[string]string{}
	out := in
	out.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if !codeRe.MatchString(out.Code) {
		bad["code"] = "Use 4 to 24 letters, numbers or dashes, like WELCOME10."
	}
	out.Targets = cleanTargets(out, bad)
	if out.AppliesTo == "each" && len(out.Targets) > 0 {
		// The code's own saving is the first product's, so every older reader still sees a valid code.
		out.Kind, out.Value = out.Targets[0].Kind, out.Targets[0].Value
	}
	if why := savingProblem(out.Kind, out.Value); why != "" && out.AppliesTo != "each" {
		if out.Kind == "percent" || out.Kind == "flat" {
			bad["value"] = why
		} else {
			bad["kind"] = why
		}
	}
	if out.MinOrderRupees < 0 || out.MinOrderRupees > MaxCodeMinOrder {
		bad["min_order_rupees"] = "Give the smallest bag in whole rupees, or 0 for none."
	}
	if out.MaxUses != nil && (*out.MaxUses < 1 || *out.MaxUses > MaxCodeUses) {
		bad["max_uses"] = "Give how many times in all it may be used, or leave it empty for no limit."
	}
	if out.BatchSize != nil {
		if *out.BatchSize < 1 || *out.BatchSize > MaxBatchCodes {
			bad["batch_size"] = fmt.Sprintf("Make 1 to %d codes at a time.", MaxBatchCodes)
		}
		// One-off codes need a limit on each: without one, a card given to one person works for everyone it is shown to.
		if out.MaxUses == nil {
			bad["max_uses"] = "Give how many times each code may be used, like 1."
		}
		// The start, a dash and 8 letters and numbers must stay within a code's 24.
		if len(out.Code) > MaxBatchStart {
			bad["code"] = fmt.Sprintf("Keep the start to %d letters or numbers, so each code stays short enough to type.", MaxBatchStart)
		}
		if keptFor(out) != "" {
			bad["for_customer_id"] = forOneBatch
		}
	} else if keptFor(out) != "" && !auth.IsUUID(keptFor(out)) {
		bad["for_customer_id"] = forOneGone
	}
	if out.MaxPerPerson < 1 || out.MaxPerPerson > MaxCodePerPerson {
		bad["max_per_person"] = fmt.Sprintf("Give 1 to %d uses for each person.", MaxCodePerPerson)
	}
	if out.StartsAt != nil && out.EndsAt != nil && !out.EndsAt.After(*out.StartsAt) {
		bad["ends_at"] = "The end has to come after the start."
	}
	out.Creator = storyLine(in.Creator, MaxCodeCreator, false, "creator", bad)
	out.Note = storyLine(in.Note, MaxCodeNote, true, "note", bad)
	return out, bad
}

// cleanTargets checks what a code covers: none for every product; for chosen ones at least one, each a product or
// one of its sizes; for its own saving on each product, each also with a percent or an amount off each piece.
func cleanTargets(in DiscountInput, bad map[string]string) []CodeTarget {
	switch in.AppliesTo {
	case "all":
		return nil
	case "chosen", "each":
	default:
		bad["applies_to"] = "Choose every product, chosen ones, or a saving on each."
		return in.Targets
	}
	if len(in.Targets) == 0 {
		bad["targets"] = "Pick at least one product, or let the code cover every product."
	} else if len(in.Targets) > MaxCodeTargets {
		bad["targets"] = fmt.Sprintf("Keep to %d products and sizes.", MaxCodeTargets)
	}
	out := make([]CodeTarget, len(in.Targets))
	seen := make(map[string]bool, len(in.Targets))
	for i, t := range in.Targets {
		f := fmt.Sprintf("targets.%d", i)
		if !auth.IsUUID(t.ProductID) || (t.VariantID != "" && !auth.IsUUID(t.VariantID)) {
			bad[f] = "Pick the product again from the list."
		}
		if key := t.ProductID + "/" + t.VariantID; seen[key] {
			bad[f] = "This product is on the code twice. Keep one."
		} else {
			seen[key] = true
		}
		switch {
		case in.AppliesTo == "chosen":
			t.Kind, t.Value = "", 0
		case t.VariantID != "":
			// One saving per whole product, so a shopper never reads two savings for one piece.
			bad[f] = "A saving is for the whole product. Choose the product, not one size."
		default:
			if why := savingProblem(t.Kind, t.Value); why != "" {
				bad[f] = why
			}
		}
		out[i] = t
	}
	return out
}

// savingProblem says what is wrong with a percent or an amount off, "" when it is fine.
func savingProblem(kind string, value int64) string {
	switch kind {
	case "percent":
		if value < 1 || value > MaxCodePercent {
			return fmt.Sprintf("Give 1 to %d percent.", MaxCodePercent)
		}
	case "flat":
		if value < 1 || value > MaxCodeFlat {
			return "Give an amount in whole rupees, like 200."
		}
	default:
		return "Choose percent off or an amount off."
	}
	return ""
}

// keptFor is the shopper a typed code is kept for, "" for everyone or when left out.
func keptFor(in DiscountInput) string {
	if in.ForCustomerID == nil {
		return ""
	}
	return *in.ForCustomerID
}

// codeUnits turns the screen's whole percent or rupees into what is kept (basis points or paise).
func codeUnits(v int64) int32 {
	return int32(v * 100) //nolint:gosec // checked by cleanCode: at most 100000 rupees
}

func codeView(c dbq.CatalogDiscountCode, targets int) DiscountCode {
	out := DiscountCode{ID: c.ID, Code: c.Code, Kind: c.Kind, Value: int64(c.Value) / 100, AppliesTo: c.AppliesTo, TargetCount: targets,
		MinOrderRupees: c.MinOrderPaise / 100, MaxPerPerson: int(c.MaxPerPerson), StartsAt: c.StartsAt, EndsAt: c.EndsAt,
		FirstOrderOnly: c.FirstOrderOnly, Active: c.Active, Note: c.Note, Version: int(c.Version), UpdatedByName: c.UpdatedByName,
		UpdatedAt: c.UpdatedAt.UTC(), Offered: c.Offered}
	if c.MaxUses != nil {
		n := int(*c.MaxUses)
		out.MaxUses = &n
	}
	if c.Creator != nil {
		out.Creator = *c.Creator
	}
	if c.BatchSize != nil {
		n := int(*c.BatchSize)
		out.BatchSize = &n
	}
	if c.ForCustomerID != nil {
		out.ForPerson = &CodePerson{ID: *c.ForCustomerID, Gone: true}
	}
	return out
}

// hidePerson keeps who a code is for from a role that may not see People (editors, finance, viewers).
func hidePerson(role string, c *DiscountCode) {
	if c.ForPerson != nil && !auth.Can(role, auth.PermPeopleView) {
		c.ForPerson = &CodePerson{Hidden: true}
	}
}

// named fills in the name and email of the shopper a code is kept for; Gone stays set when they are no longer in People.
func named(p *CodePerson, name, email string) {
	if p != nil && email != "" {
		p.Name, p.Email, p.Gone = name, email, false
	}
}

// codeAudit is what the audit row keeps of a code: what it gives and covers, in words.
func codeAudit(c DiscountCode) map[string]any {
	return map[string]any{"redeem_code": c.Code, "kind": c.Kind, "value": c.Value, "applies_to": c.AppliesTo, "targets": c.Targets,
		"min_order_rupees": c.MinOrderRupees, "max_uses": c.MaxUses, "max_per_person": c.MaxPerPerson, "starts_at": c.StartsAt,
		"ends_at": c.EndsAt, "first_order_only": c.FirstOrderOnly, "creator": c.Creator, "active": c.Active, "batch_size": c.BatchSize,
		"for_customer_id": forID(c.ForPerson), "offered": c.Offered}
}

// forID is the id of the shopper a code is kept for, "" for everyone: the audit keeps who, never their details.
func forID(p *CodePerson) string {
	if p == nil {
		return ""
	}
	return p.ID
}

func canManageCodes(actor Actor) error {
	if !auth.Can(actor.Role, auth.PermPriceChange) {
		return problem(http.StatusForbidden, "FORBIDDEN", "Only owners and admins change prices and codes.")
	}
	return nil
}

// ListDiscountCodes answers every code, those on first, newest first, with its uses, and its sales for a role that
// sees money.
func (s *Service) ListDiscountCodes(ctx context.Context, role string) ([]DiscountCode, error) {
	rows, err := s.q.ListDiscountCodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list codes: %w", err)
	}
	used, err := s.q.DiscountCodeUses(ctx, s.withTest)
	if err != nil {
		return nil, fmt.Errorf("count code uses: %w", err)
	}
	uses := make(map[string]dbq.DiscountCodeUsesRow, len(used))
	for _, u := range used {
		uses[u.CodeID] = u
	}
	money := auth.Can(role, auth.PermMoneyView)
	out := make([]DiscountCode, 0, len(rows))
	for _, r := range rows {
		c := dbq.CatalogDiscountCode{ID: r.ID, Code: r.Code, Kind: r.Kind, Value: r.Value, AppliesTo: r.AppliesTo, MinOrderPaise: r.MinOrderPaise,
			MaxUses: r.MaxUses, MaxPerPerson: r.MaxPerPerson, StartsAt: r.StartsAt, EndsAt: r.EndsAt, FirstOrderOnly: r.FirstOrderOnly,
			Active: r.Active, Creator: r.Creator, Note: r.Note, Version: r.Version, UpdatedByName: r.UpdatedByName, UpdatedAt: r.UpdatedAt,
			BatchSize: r.BatchSize, ForCustomerID: r.ForCustomerID, Offered: r.Offered}
		v := codeView(c, int(r.Targets))
		named(v.ForPerson, r.ForName, r.ForEmail)
		hidePerson(role, &v)
		u := uses[c.ID]
		v.Uses, v.CodesUsed = int(u.Uses), int(u.CodesUsed)
		if money {
			sales := u.SalesPaise
			v.SalesPaise = &sales
		}
		out = append(out, v)
	}
	return out, nil
}

// GetDiscountCode answers one code with what it covers, named, and who it is kept for when the role may see People.
func (s *Service) GetDiscountCode(ctx context.Context, role, id string) (DiscountCode, error) {
	if !auth.IsUUID(id) {
		return DiscountCode{}, notFound("code")
	}
	c, err := s.q.GetDiscountCode(ctx, id)
	if noRows(err) {
		return DiscountCode{}, notFound("code")
	}
	if err != nil {
		return DiscountCode{}, err
	}
	out, err := withTargets(ctx, s.q, c)
	hidePerson(role, &out)
	return out, err
}

func withTargets(ctx context.Context, q *dbq.Queries, c dbq.CatalogDiscountCode) (DiscountCode, error) {
	rows, err := q.DiscountCodeTargets(ctx, c.ID)
	if err != nil {
		return DiscountCode{}, fmt.Errorf("read what the code covers: %w", err)
	}
	out := codeView(c, len(rows))
	out.Targets = make([]CodeTarget, 0, len(rows))
	for _, r := range rows {
		out.Targets = append(out.Targets, CodeTarget{ProductID: r.ProductID, VariantID: r.VariantID, ProductName: r.ProductName, VariantLabel: r.VariantLabel,
			Kind: r.Kind, Value: int64(r.Value) / 100})
	}
	if out.ForPerson != nil {
		p, err := q.DiscountShopper(ctx, out.ForPerson.ID)
		if err != nil && !noRows(err) {
			return DiscountCode{}, fmt.Errorf("read who the code is for: %w", err)
		}
		named(out.ForPerson, p.FullName, p.Email)
	}
	return out, nil
}

// checkTargets refuses a product that is gone or a size that is not the product's own.
func checkTargets(ctx context.Context, q *dbq.Queries, targets []CodeTarget) error {
	for i, t := range targets {
		f := fmt.Sprintf("targets.%d", i)
		if ok, err := q.ProductExists(ctx, t.ProductID); err != nil {
			return err
		} else if !ok {
			return fieldProblem(f, "That product is not in Products any more.")
		}
		if t.VariantID == "" {
			continue
		}
		if ok, err := q.VariantOfProduct(ctx, dbq.VariantOfProductParams{VariantID: t.VariantID, ProductID: t.ProductID}); err != nil {
			return err
		} else if !ok {
			return fieldProblem(f, "That size is not one of the product's sizes.")
		}
	}
	return nil
}

// SaveDiscountCode adds a code (id empty) or changes one over the version its editor read. Live at once.
func (s *Service) SaveDiscountCode(ctx context.Context, actor Actor, id string, in DiscountInput) (DiscountCode, error) {
	if err := canManageCodes(actor); err != nil {
		return DiscountCode{}, err
	}
	in, bad := cleanCode(in)
	if len(bad) > 0 {
		return DiscountCode{}, fieldsProblem(bad)
	}
	if id != "" && !auth.IsUUID(id) {
		return DiscountCode{}, notFound("code")
	}
	taken := fieldProblem("code", "Another code is already "+in.Code+".")
	var maxUses *int32
	if in.MaxUses != nil {
		n := int32(*in.MaxUses) //nolint:gosec // checked by cleanCode
		maxUses = &n
	}
	var creator *string
	if in.Creator != "" {
		creator = &in.Creator
	}
	var forOne *string
	if id := keptFor(in); id != "" {
		forOne = &id
	}
	offered := in.Offered != nil && *in.Offered
	var out DiscountCode
	var wasFor string // who the code was kept for before this save, so only a newly kept shopper is emailed
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		self := id
		if self == "" {
			self = "00000000-0000-0000-0000-000000000000"
		}
		if err := q.LockCodeText(ctx, in.Code); err != nil {
			return err
		}
		if t, err := q.DiscountCodeTaken(ctx, dbq.DiscountCodeTakenParams{Code: in.Code, ID: self}); err != nil {
			return err
		} else if t {
			return taken
		}
		if err := checkTargets(ctx, q, in.Targets); err != nil {
			return err
		}
		if forOne != nil {
			if _, err := q.DiscountShopper(ctx, *forOne); noRows(err) {
				return fieldProblem("for_customer_id", forOneGone)
			} else if err != nil {
				return fmt.Errorf("read who the code is for: %w", err)
			}
		}
		var row dbq.CatalogDiscountCode
		var before map[string]any
		if id == "" {
			var batch *int32
			if in.BatchSize != nil {
				n := int32(*in.BatchSize) //nolint:gosec // checked by cleanCode
				batch = &n
			}
			c, err := q.InsertDiscountCode(ctx, dbq.InsertDiscountCodeParams{Code: in.Code, Kind: in.Kind, Value: codeUnits(in.Value),
				AppliesTo: in.AppliesTo, MinOrderPaise: in.MinOrderRupees * 100, MaxUses: maxUses, MaxPerPerson: int32(in.MaxPerPerson), //nolint:gosec // checked
				StartsAt: in.StartsAt, EndsAt: in.EndsAt, FirstOrderOnly: in.FirstOrderOnly, Creator: creator, Note: in.Note, BatchSize: batch,
				ForCustomerID: forOne, Offered: offered && batch == nil && forOne == nil, ByName: actor.Name})
			if uniqueOn(err, "discount_codes_code_key") {
				return taken // two saves of one code at once
			}
			if err != nil {
				return fmt.Errorf("add code: %w", err)
			}
			if batch != nil {
				if err := makeBatch(ctx, q, c.ID, c.Code, int(*batch)); err != nil {
					return err
				}
			}
			row = c
		} else {
			old, err := q.LockDiscountCode(ctx, id)
			if noRows(err) {
				return notFound("code")
			}
			if err != nil {
				return err
			}
			was, err := withTargets(ctx, q, old)
			if err != nil {
				return err
			}
			// A batch's codes were made from its start: the start stays as it was made.
			if old.BatchSize != nil && in.Code != old.Code {
				return fieldProblem("code", "A batch keeps the start its codes were made with.")
			}
			if old.BatchSize != nil && maxUses == nil {
				return fieldProblem("max_uses", "Give how many times each code may be used, like 1.")
			}
			if old.ForCustomerID != nil {
				wasFor = *old.ForCustomerID
			}
			if in.ForCustomerID == nil {
				forOne = old.ForCustomerID
			}
			if in.Offered == nil {
				offered = old.Offered
			}
			if old.BatchSize != nil && forOne != nil {
				return fieldProblem("for_customer_id", forOneBatch)
			}
			if forOne != nil {
				if sent, err := q.DiscountOnCampaign(ctx, id); err != nil {
					return err
				} else if sent {
					return fieldProblem("for_customer_id", forOneSent)
				}
			}
			before = codeAudit(was)
			c, err := q.UpdateDiscountCode(ctx, dbq.UpdateDiscountCodeParams{ID: id, Version: int32(in.Version), Code: in.Code, Kind: in.Kind, //nolint:gosec // a version is small
				Value: codeUnits(in.Value), AppliesTo: in.AppliesTo, MinOrderPaise: in.MinOrderRupees * 100, MaxUses: maxUses,
				MaxPerPerson: int32(in.MaxPerPerson), StartsAt: in.StartsAt, EndsAt: in.EndsAt, FirstOrderOnly: in.FirstOrderOnly, //nolint:gosec // checked
				Creator: creator, Note: in.Note, ForCustomerID: forOne, Offered: offered && old.BatchSize == nil && forOne == nil, ByName: actor.Name})
			if noRows(err) {
				return stale(old.Version)
			}
			if uniqueOn(err, "discount_codes_code_key") {
				return taken
			}
			if err != nil {
				return fmt.Errorf("save code: %w", err)
			}
			if err := q.ClearDiscountCodeTargets(ctx, id); err != nil {
				return err
			}
			row = c
		}
		for _, t := range in.Targets {
			var v *string
			if t.VariantID != "" {
				v = &t.VariantID
			}
			var kind *string
			var value *int32
			if t.Kind != "" {
				units := codeUnits(t.Value)
				kind, value = &t.Kind, &units
			}
			if err := q.AddDiscountCodeTarget(ctx, dbq.AddDiscountCodeTargetParams{CodeID: row.ID, ProductID: t.ProductID, VariantID: v, Kind: kind, Value: value}); err != nil {
				return fmt.Errorf("save what the code covers: %w", err)
			}
		}
		var err error
		if out, err = withTargets(ctx, q, row); err != nil {
			return err
		}
		action := audit.ActionDiscountCodeUpdated
		if id == "" {
			action = audit.ActionDiscountCodeCreated
		}
		return record(ctx, q, actor, action, audit.EntityDiscount, row.ID, before, codeAudit(out))
	})
	if err == nil {
		s.mailKeptCode(ctx, actor, &out, wasFor)
	}
	return out, err
}

// SetDiscountCodeActive switches a code on or off, at once. Never a delete: orders keep the code they used.
func (s *Service) SetDiscountCodeActive(ctx context.Context, actor Actor, id string, active bool) (DiscountCode, error) {
	if err := canManageCodes(actor); err != nil {
		return DiscountCode{}, err
	}
	if !auth.IsUUID(id) {
		return DiscountCode{}, notFound("code")
	}
	var out DiscountCode
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		old, err := q.LockDiscountCode(ctx, id)
		if noRows(err) {
			return notFound("code")
		}
		if err != nil {
			return err
		}
		if old.Active == active { // a second tap changes nothing and writes no second audit row
			out, err = withTargets(ctx, q, old)
			return err
		}
		c, err := q.SetDiscountCodeActive(ctx, dbq.SetDiscountCodeActiveParams{ID: id, Active: active, ByName: actor.Name})
		if err != nil {
			return err
		}
		if out, err = withTargets(ctx, q, c); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionDiscountCodeSwitched, audit.EntityDiscount, id,
			map[string]any{"redeem_code": old.Code, "active": old.Active}, map[string]any{"redeem_code": c.Code, "active": c.Active})
	})
	return out, err
}

// PickSize is a size to choose for a code, with today's price for the live example.
type PickSize struct {
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	VariantID   string `json:"variant_id"`
	Label       string `json:"label"`
	PricePaise  int64  `json:"price_paise"`
	// ThumbURL is the product's main photo, nil when it has none.
	ThumbURL *string `json:"thumb_url"`
}

// DiscountPickable finds sizes by product name or SKU for a code to cover (catalog.view).
func (s *Service) DiscountPickable(ctx context.Context, q string) ([]PickSize, error) {
	q = strings.TrimSpace(q)
	if len([]rune(q)) > 100 {
		return nil, fieldProblem("q", "Search with up to 100 characters.")
	}
	rows, err := s.q.DiscountPickable(ctx, likeSafe(q))
	if err != nil {
		return nil, fmt.Errorf("find sizes for a code: %w", err)
	}
	out := make([]PickSize, 0, len(rows))
	for _, r := range rows {
		out = append(out, PickSize{ProductID: r.ProductID, ProductName: r.ProductName, VariantID: r.VariantID, Label: r.Label, PricePaise: r.PricePaise,
			ThumbURL: s.imageURLPtr(r.ThumbVariants, 320)})
	}
	return out, nil
}

// DiscountShoppers finds shoppers with an account to keep a code for, by name, email, phone or the address of an
// order (price.change: only who makes codes looks people up here).
func (s *Service) DiscountShoppers(ctx context.Context, actor Actor, q string) ([]CodePerson, error) {
	if err := canManageCodes(actor); err != nil {
		return nil, err
	}
	q = strings.TrimSpace(q)
	if len([]rune(q)) > 100 {
		return nil, fieldProblem("q", "Search with up to 100 characters.")
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, q)
	if len(digits) < 4 { // a house number or a year would match half the phones
		digits = ""
	}
	// shortcut: a scan of shoppers and their orders, fine for thousands; pg_trgm indexes when People grows past that.
	rows, err := s.q.DiscountShoppers(ctx, dbq.DiscountShoppersParams{Q: likeSafe(q), Digits: digits})
	if err != nil {
		return nil, fmt.Errorf("find shoppers for a code: %w", err)
	}
	out := make([]CodePerson, 0, len(rows))
	for _, r := range rows {
		out = append(out, CodePerson{ID: r.ID, Name: r.FullName, Email: r.Email, Phone: r.Phone, Place: r.Place})
	}
	return out, nil
}

// likeSafe keeps a search's % and _ as plain letters inside LIKE.
func likeSafe(q string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
}
