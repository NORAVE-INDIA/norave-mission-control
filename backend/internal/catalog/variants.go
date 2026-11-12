package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const (
	defaultThreshold = 5
	maxThreshold     = 10000
	maxOptionLen     = 30
	skuIndex         = "variants_sku_key"
	comboIndex       = "variants_active_combo_key"
)

// variantViews reads every variant of a product with its stock numbers and prices.
func (s *Service) variantViews(ctx context.Context, productID string) ([]Variant, error) {
	rows, err := s.q.ListProductVariants(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("read variants: %w", err)
	}
	priceRows, err := s.q.ListProductPriceRows(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("read prices: %w", err)
	}
	byVariant := map[string][]PriceRow{}
	for _, r := range priceRows {
		byVariant[r.VariantID] = append(byVariant[r.VariantID], PriceRow{
			Kind: r.Kind, Price: r.PricePaise, MRP: r.MrpPaise, Starts: r.StartsAt, Ends: r.EndsAt,
		})
	}
	now := s.now()
	out := make([]Variant, 0, len(rows))
	for _, r := range rows {
		avail := Available(int(r.StockOnHand), int(r.Reserved))
		v := Variant{
			ID: r.ID, SKU: r.Sku, Size: r.Size, Colour: r.Colour, Status: r.Status, Position: int(r.Position),
			LowStockThreshold: int(r.LowStockThreshold), StockOnHand: int(r.StockOnHand), Reserved: int(r.Reserved),
			Available: avail, StockState: VariantStockState(avail, int(r.LowStockThreshold)),
		}
		if e := EffectivePrice(byVariant[r.ID], now); e != nil {
			v.Price = &PriceView{PricePaise: e.Price, MRPPaise: e.MRP, Kind: e.Kind, StartsAt: e.Starts.UTC(), EndsAt: utc(e.Ends)}
		}
		if n := NextChange(byVariant[r.ID], now); n != nil {
			v.NextChange = &NextChangeView{PricePaise: n.Price, Kind: n.Kind, StartsAt: n.Starts.UTC()}
		}
		out = append(out, v)
	}
	return out, nil
}

// GenerateInput asks for every combination of the sizes and colours. SKUs may name a SKU per combination,
// keyed "Size|Colour" (for example "M|Tan", "|Tan" for colour only, "M|" for size only, "|" for none).
type GenerateInput struct {
	Sizes             []string
	Colours           []string
	SKUs              map[string]string
	LowStockThreshold *int
}

type combo struct{ size, colour string }

func (c combo) key() string { return strings.ToLower(c.size) + "|" + strings.ToLower(c.colour) }

// cleanOptionValues trims the typed values and refuses empty, long or repeated ones (ignoring case).
func cleanOptionValues(field string, in []string, bad map[string]string) []string {
	if len(in) > MaxOptionValues {
		bad[field] = fmt.Sprintf("Use at most %d values.", MaxOptionValues)
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		v, ok := CleanText(raw, false)
		switch {
		case !ok || v == "" || tooLong(v, maxOptionLen):
			bad[field] = fmt.Sprintf("Each value is 1 to %d characters.", maxOptionLen)
			return nil
		case seen[strings.ToLower(v)]:
			bad[field] = v + " is there twice."
			return nil
		}
		seen[strings.ToLower(v)] = true
		out = append(out, v)
	}
	return out
}

// combos lists sizes then colours in the order typed. With neither there is one plain variant.
func combos(sizes, colours []string) []combo {
	if len(sizes) == 0 {
		sizes = []string{""}
	}
	if len(colours) == 0 {
		colours = []string{""}
	}
	out := make([]combo, 0, len(sizes)*len(colours))
	for _, s := range sizes {
		for _, c := range colours {
			out = append(out, combo{s, c})
		}
	}
	return out
}

// GenerateVariants saves the option values and creates the missing combinations in one transaction.
// Calling it twice creates nothing the second time.
func (s *Service) GenerateVariants(ctx context.Context, actor Actor, productID string, in GenerateInput) (*GenerateResult, error) {
	bad := map[string]string{}
	sizes := cleanOptionValues("sizes", in.Sizes, bad)
	colours := cleanOptionValues("colours", in.Colours, bad)
	threshold := defaultThreshold
	if in.LowStockThreshold != nil {
		threshold = *in.LowStockThreshold
		if threshold < 0 || threshold > maxThreshold {
			bad["low_stock_threshold"] = fmt.Sprintf("Use a number from 0 to %d.", maxThreshold)
		}
	}
	custom := map[string]string{}
	for k, v := range in.SKUs {
		sku := strings.ToUpper(strings.TrimSpace(v))
		if !ValidSKU(sku) {
			bad["skus"] = "A SKU is 2 to 40 capital letters, numbers or hyphens."
		}
		size, colour, _ := strings.Cut(k, "|")
		custom[combo{strings.TrimSpace(size), strings.TrimSpace(colour)}.key()] = sku
	}
	if len(bad) > 0 {
		return nil, fieldsProblem(bad)
	}

	var created []string
	existing := 0
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		p, err := lockDraftProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		have, err := q.ListProductVariantKeys(ctx, productID)
		if err != nil {
			return err
		}
		plan, err := planGenerate(p, have, combos(sizes, colours), custom)
		if err != nil {
			return err
		}
		existing = plan.existing
		for _, id := range plan.unarchive {
			err := q.SetVariantStatus(ctx, dbq.SetVariantStatusParams{ID: id, Status: "active"})
			if uniqueOn(err, comboIndex) {
				return variantExists()
			}
			if err != nil {
				return err
			}
			created = append(created, id)
		}
		taken, err := q.ExistingSkus(ctx, skusOf(plan.add))
		if err != nil {
			return err
		}
		if len(taken) > 0 {
			return skuTaken(taken[0])
		}
		if err := saveOptions(ctx, q, productID, sizes, colours, plan.stillUsed); err != nil {
			return err
		}
		for i, n := range plan.add {
			id, err := q.InsertVariant(ctx, dbq.InsertVariantParams{
				ProductID: productID, Sku: n.sku, Size: n.size, Colour: n.colour,
				Position: plan.nextPosition + int32(i), LowStockThreshold: int32(threshold), //nolint:gosec // bounded above
			})
			if uniqueOn(err, skuIndex) {
				return skuTaken(n.sku)
			}
			if uniqueOn(err, comboIndex) {
				return variantExists()
			}
			if err != nil {
				return fmt.Errorf("create variant: %w", err)
			}
			created = append(created, id)
		}
		if err := q.SetProductUses(ctx, dbq.SetProductUsesParams{ID: productID, UsesSize: plan.usesSize, UsesColour: plan.usesColour}); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionVariantGenerated, audit.EntityProduct, productID, nil, map[string]any{
			"name": p.Name, "skus": skusOf(plan.add), "restored": len(plan.unarchive), "existing": plan.existing, "sizes": sizes, "colours": colours,
		})
	})
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Variants generated by %s: %d new for product %s", actor.Name, len(created), productID))
	return s.generateResult(ctx, productID, created, existing)
}

func (s *Service) generateResult(ctx context.Context, productID string, created []string, existing int) (*GenerateResult, error) {
	p, err := s.GetProduct(ctx, productID)
	if err != nil {
		return nil, err
	}
	res := &GenerateResult{Created: []Variant{}, Existing: existing, Product: p}
	for _, v := range p.Variants {
		if slices.Contains(created, v.ID) {
			res.Created = append(res.Created, v)
		}
	}
	return res, nil
}

// variantExists is the answer when an active variant with the same size and colour is already there.
func variantExists() *httpapi.Problem {
	return problem(http.StatusConflict, "VARIANT_EXISTS", "A variant with that size and colour is already active.")
}

func skuTaken(sku string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusConflict, Code: "SKU_TAKEN", Message: "The SKU " + sku + " is already used.", Fields: map[string]string{"sku": sku}}
}

type newVariant struct{ sku, size, colour string }

type generatePlan struct {
	add          []newVariant
	unarchive    []string
	existing     int
	nextPosition int32
	usesSize     bool
	usesColour   bool
	stillUsed    []combo // active variants' values, kept in the option list even when not typed again
}

func skusOf(vs []newVariant) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.sku)
	}
	return out
}

// planGenerate decides, without touching the database, what each wanted combination needs.
func planGenerate(p dbq.CatalogProduct, have []dbq.ListProductVariantKeysRow, want []combo, custom map[string]string) (generatePlan, error) {
	var plan generatePlan
	active := map[string]bool{}
	archived := map[string]string{}
	activeCount := 0
	for _, v := range have {
		c := combo{v.Size, v.Colour}
		if v.Position >= plan.nextPosition {
			plan.nextPosition = v.Position + 1
		}
		if v.Status == "active" {
			active[c.key()] = true
			activeCount++
			plan.stillUsed = append(plan.stillUsed, c)
			plan.usesSize = plan.usesSize || v.Size != ""
			plan.usesColour = plan.usesColour || v.Colour != ""
		} else {
			archived[c.key()] = v.ID
		}
	}
	seenSKU := map[string]bool{}
	for _, c := range want {
		switch id, wasArchived := archived[c.key()]; {
		case active[c.key()]:
			plan.existing++
		case wasArchived:
			plan.unarchive = append(plan.unarchive, id)
			plan.usesSize = plan.usesSize || c.size != ""
			plan.usesColour = plan.usesColour || c.colour != ""
			delete(archived, c.key())
		default:
			sku, err := skuFor(p, c, custom)
			if err != nil {
				return plan, err
			}
			if seenSKU[sku] {
				return plan, skuTaken(sku)
			}
			seenSKU[sku] = true
			plan.add = append(plan.add, newVariant{sku: sku, size: c.size, colour: c.colour})
			plan.usesSize = plan.usesSize || c.size != ""
			plan.usesColour = plan.usesColour || c.colour != ""
		}
	}
	if activeCount+len(plan.unarchive)+len(plan.add) > MaxVariants {
		return plan, fieldProblem("sizes", fmt.Sprintf("A product can have at most %d variants.", MaxVariants))
	}
	return plan, nil
}

// skuFor is the typed SKU of a combination, or the suggestion made from the product's prefix.
func skuFor(p dbq.CatalogProduct, c combo, custom map[string]string) (string, error) {
	if sku, ok := custom[c.key()]; ok {
		return sku, nil
	}
	if deref(p.SkuPrefix) == "" {
		return "", problem(http.StatusUnprocessableEntity, "SKU_PREFIX_REQUIRED", "Set a SKU prefix on the product first, or type the SKUs.")
	}
	sku, ok := SuggestSKU(*p.SkuPrefix, c.size, c.colour)
	if !ok {
		return "", &httpapi.Problem{
			Status: http.StatusUnprocessableEntity, Code: "SKU_TOO_LONG", Message: "The SKU for " + c.size + " " + c.colour + " is too long. Type one.",
			Fields: map[string]string{"skus": c.size + "|" + c.colour},
		}
	}
	return sku, nil
}

// saveOptions replaces the product's option rows with the typed values plus any value an active variant still uses.
func saveOptions(ctx context.Context, q *dbq.Queries, productID string, sizes, colours []string, used []combo) error {
	if err := q.DeleteProductOptions(ctx, productID); err != nil {
		return err
	}
	add := func(kind string, typed []string, pick func(combo) string) error {
		seen := map[string]bool{}
		values := slices.Clone(typed)
		for _, c := range used {
			if v := pick(c); v != "" {
				values = append(values, v)
			}
		}
		pos := 0
		for _, v := range values {
			if seen[strings.ToLower(v)] {
				continue
			}
			seen[strings.ToLower(v)] = true
			if err := q.InsertProductOption(ctx, dbq.InsertProductOptionParams{ProductID: productID, Kind: kind, Value: v, Position: int32(pos)}); err != nil { //nolint:gosec // at most a few dozen
				return err
			}
			pos++
		}
		return nil
	}
	if err := add("size", sizes, func(c combo) string { return c.size }); err != nil {
		return err
	}
	return add("colour", colours, func(c combo) string { return c.colour })
}

// UpdateVariantInput changes a variant's low stock threshold or archives and restores it.
type UpdateVariantInput struct {
	LowStockThreshold *int
	Status            *string
}

// UpdateVariant changes the two editable fields. SKU, size and colour never change.
func (s *Service) UpdateVariant(ctx context.Context, actor Actor, id string, in UpdateVariantInput) (*Variant, error) {
	if !auth.IsUUID(id) {
		return nil, notFound("variant")
	}
	bad := map[string]string{}
	if in.LowStockThreshold == nil && in.Status == nil {
		bad["low_stock_threshold"] = "Send a threshold or a status to change."
	}
	if t := in.LowStockThreshold; t != nil && (*t < 0 || *t > maxThreshold) {
		bad["low_stock_threshold"] = fmt.Sprintf("Use a number from 0 to %d.", maxThreshold)
	}
	if st := in.Status; st != nil && *st != "active" && *st != "archived" {
		bad["status"] = "Choose active or archived."
	}
	if len(bad) > 0 {
		return nil, fieldsProblem(bad)
	}
	var productID string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		// Always lock the product first and the variant second, the order every product level write uses.
		owner, err := q.VariantProductID(ctx, id)
		if noRows(err) {
			return notFound("variant")
		}
		if err != nil {
			return err
		}
		if _, err := lockDraftProduct(ctx, q, owner); err != nil {
			return err
		}
		v, err := q.LockVariant(ctx, id)
		if noRows(err) || (err == nil && v.ProductID != owner) {
			return notFound("variant")
		}
		if err != nil {
			return err
		}
		productID = v.ProductID
		next := dbq.UpdateVariantFieldsParams{ID: id, LowStockThreshold: v.LowStockThreshold, Status: v.Status}
		if in.LowStockThreshold != nil {
			next.LowStockThreshold = int32(*in.LowStockThreshold) //nolint:gosec // bounded above
		}
		if in.Status != nil {
			next.Status = *in.Status
		}
		if err := checkStatusMove(ctx, q, v, next.Status); err != nil {
			return err
		}
		if next.LowStockThreshold == v.LowStockThreshold && next.Status == v.Status {
			return nil
		}
		if err := q.UpdateVariantFields(ctx, next); err != nil {
			if uniqueOn(err, comboIndex) {
				return variantExists()
			}
			return fmt.Errorf("update variant: %w", err)
		}
		if err := q.TouchProduct(ctx, v.ProductID); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionVariantUpdated, audit.EntityVariant, id,
			map[string]any{"name": v.ProductName, "sku": v.Sku, "low_stock_threshold": v.LowStockThreshold, "status": v.Status},
			map[string]any{"name": v.ProductName, "sku": v.Sku, "low_stock_threshold": next.LowStockThreshold, "status": next.Status})
	})
	if err != nil {
		return nil, err
	}
	vs, err := s.variantViews(ctx, productID)
	if err != nil {
		return nil, err
	}
	for i := range vs {
		if vs[i].ID == id {
			return &vs[i], nil
		}
	}
	return nil, notFound("variant")
}

// checkStatusMove refuses archiving a variant that carts hold, and restoring one whose size and colour are taken.
func checkStatusMove(ctx context.Context, q *dbq.Queries, v dbq.LockVariantRow, to string) error {
	switch {
	case v.Status == "active" && to == "archived":
		held, err := q.VariantHeldStock(ctx, v.ID)
		if err != nil {
			return err
		}
		if held > 0 {
			return hasReservations()
		}
	case v.Status == "archived" && to == "active":
		n, err := q.VariantActiveCombo(ctx, dbq.VariantActiveComboParams{ProductID: v.ProductID, ExceptID: v.ID, Size: v.Size, Colour: v.Colour})
		if err != nil {
			return err
		}
		if n > 0 {
			return variantExists()
		}
	}
	return nil
}

// SetVariantOrder sets the display order of the active variants. ids must be all of them.
func (s *Service) SetVariantOrder(ctx context.Context, actor Actor, productID string, ids []string) error {
	return s.inTx(ctx, func(q *dbq.Queries) error {
		p, err := lockDraftProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		current, err := q.ListVariantsForOrder(ctx, productID)
		if err != nil {
			return err
		}
		if !sameSet(current, ids) {
			return problem(http.StatusConflict, "STALE_ORDER", "The list changed. Reload and try again.")
		}
		for i, id := range ids {
			if err := q.SetVariantPosition(ctx, dbq.SetVariantPositionParams{ID: id, Position: int32(i)}); err != nil { //nolint:gosec // at most 60
				return err
			}
		}
		if err := q.TouchProduct(ctx, productID); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionVariantOrderUpdated, audit.EntityProduct, productID,
			map[string]any{"name": p.Name, "order": current}, map[string]any{"name": p.Name, "order": ids})
	})
}

// sameSet reports whether a and b hold the same ids, each once.
func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]bool{}
	for _, id := range a {
		seen[id] = true
	}
	for _, id := range b {
		if !seen[id] {
			return false
		}
		delete(seen, id)
	}
	return len(seen) == 0
}
