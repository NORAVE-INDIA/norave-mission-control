package campaigns

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const thumbField = "thumbnail"

func thumbUsage(id, assetID, title string) media.Usage {
	return media.Usage{AssetID: assetID, Entity: audit.EntityCampaign, EntityID: id, Field: thumbField, Label: "Campaign: " + title + ", thumbnail"}
}

func record(ctx context.Context, q *dbq.Queries, a Actor, action, id string, before, after any) error {
	return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: audit.EntityCampaign, EntityID: id, Before: before, After: after})
}

func invalid(bad map[string]string) error {
	return problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", bad)
}

// checkThumb makes sure the chosen picture is a ready image in the media library.
func checkThumb(ctx context.Context, q *dbq.Queries, assetID string) error {
	rows, err := q.ListImageAssets(ctx, []string{assetID})
	if err != nil {
		return err
	}
	if len(rows) == 0 || rows[0].Status != "ready" || rows[0].DeletedAt != nil || rows[0].ContentType == nil || !strings.HasPrefix(*rows[0].ContentType, "image/") {
		return invalid(map[string]string{"thumb_asset_id": "That picture is not in the media library any more. Choose another."})
	}
	return nil
}

// pieceNames checks the chosen pieces exist and answers their names in the order chosen.
func pieceNames(ctx context.Context, q *dbq.Queries, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return []string{}, nil
	}
	rows, err := q.LiveProductNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(rows))
	for _, r := range rows {
		names[r.ID] = r.Name
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		n, ok := names[id]
		if !ok {
			return nil, invalid(map[string]string{"product_ids": "One of the pieces is not in the catalog any more. Choose the pieces again."})
		}
		out = append(out, n)
	}
	return out, nil
}

// freeCode is the code, or with -2, -3 and on added when another campaign has it (made codes only).
func freeCode(ctx context.Context, q *dbq.Queries, code string, self *string) (string, error) {
	for n := 1; n <= 100; n++ {
		try := code
		if n > 1 {
			end := fmt.Sprintf("-%d", n)
			try = strings.TrimRight(code[:min(len(code), MaxCode-len(end))], "-") + end
		}
		taken, err := q.CampaignCodeTaken(ctx, dbq.CampaignCodeTakenParams{Code: try, ID: self})
		if err != nil {
			return "", err
		}
		if !taken {
			return try, nil
		}
	}
	return "", invalid(map[string]string{"code": "Write a code of your own; the ones made from this title are taken."})
}

func setPieces(ctx context.Context, q *dbq.Queries, id string, products []string) error {
	if err := q.DeleteCampaignProducts(ctx, id); err != nil {
		return err
	}
	for i, p := range products {
		if err := q.InsertCampaignProduct(ctx, dbq.InsertCampaignProductParams{CampaignID: id, ProductID: p, Position: int32(i)}); err != nil { //nolint:gosec // at most MaxPieces
			return err
		}
	}
	return nil
}

// snapshot is a campaign as the audit log keeps it: its words, dates, picture, pieces and discount code, never the
// prompt.
func snapshot(c clean, names []string, discount string) map[string]any {
	return map[string]any{"title": c.title, "offer": c.offer, "campaign_code": c.code, "starts_on": day(c.starts), "ends_on": day(c.ends),
		"thumbnail": c.thumb, "pieces": names, "discount_code": discount}
}

// checkDiscount makes sure a newly picked code is in Discounts and works, and answers it.
func checkDiscount(ctx context.Context, q *dbq.Queries, id string) (string, error) {
	r, err := q.DiscountForCampaign(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", invalid(map[string]string{"discount_id": "That code is not in Discounts. Choose another."})
	case err != nil:
		return "", err
	case r.Off:
		return "", invalid(map[string]string{"discount_id": "That code is switched off. Switch it on in Discounts, or choose another."})
	case r.Ended:
		return "", invalid(map[string]string{"discount_id": "That code has ended. Choose another."})
	case r.Batch:
		return "", invalid(map[string]string{"discount_id": "That is a batch of one-off codes. Choose a code everyone can use."})
	case r.ForOne:
		return "", invalid(map[string]string{"discount_id": "That code is kept for one shopper. Choose a code everyone can use."})
	}
	return r.Code, nil
}

// discountName is a code's words for the audit log, "" for none.
func discountName(ctx context.Context, q *dbq.Queries, id *string) (string, error) {
	if id == nil {
		return "", nil
	}
	r, err := q.DiscountForCampaign(ctx, *id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return r.Code, err
}

// Create makes a campaign. A code left empty is made from the title.
func (s *Service) Create(ctx context.Context, a Actor, in Input) (Campaign, error) {
	if !s.mayEdit(a) {
		return Campaign{}, forbidden(noEdit)
	}
	c, bad := check(in)
	if len(bad) > 0 {
		return Campaign{}, invalid(bad)
	}
	var id string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockCampaigns(ctx); err != nil {
			return err
		}
		if c.code == "" {
			code, err := freeCode(ctx, q, CodeFrom(c.title), nil)
			if err != nil {
				return err
			}
			c.code = code
		} else if taken, err := q.CampaignCodeTaken(ctx, dbq.CampaignCodeTakenParams{Code: c.code}); err != nil || taken {
			if err != nil {
				return err
			}
			return invalid(map[string]string{"code": "Another campaign uses this code."})
		}
		if c.thumb != nil {
			if err := checkThumb(ctx, q, *c.thumb); err != nil {
				return err
			}
		}
		names, err := pieceNames(ctx, q, c.products)
		if err != nil {
			return err
		}
		discount := ""
		if c.discount != nil {
			if discount, err = checkDiscount(ctx, q, *c.discount); err != nil {
				return err
			}
		}
		if id, err = q.InsertCampaign(ctx, dbq.InsertCampaignParams{Title: c.title, Offer: c.offer, Code: c.code, StartsOn: c.starts,
			EndsOn: c.ends, ThumbAssetID: c.thumb, DiscountID: c.discount, ByName: a.Name}); err != nil {
			return fmt.Errorf("save campaign: %w", err)
		}
		if err := setPieces(ctx, q, id, c.products); err != nil {
			return err
		}
		if c.thumb != nil {
			if err := media.Use(ctx, q, thumbUsage(id, *c.thumb, c.title)); err != nil {
				return mediaProblem(err)
			}
		}
		return record(ctx, q, a, audit.ActionCampaignCreated, id, nil, snapshot(c, names, discount))
	})
	if err != nil {
		return Campaign{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Campaign %s made by %s", c.title, a.Name), "code", c.code)
	return s.get(ctx, s.q, id, true)
}

func mediaProblem(err error) error {
	if errors.Is(err, media.ErrNotUsable) {
		return invalid(map[string]string{"thumb_asset_id": "That picture is not in the media library any more. Choose another."})
	}
	return err
}

// lockLive locks a campaign that is not deleted, at any version.
func lockLive(ctx context.Context, q *dbq.Queries, id string) (dbq.LockCampaignRow, error) {
	if !auth.IsUUID(id) {
		return dbq.LockCampaignRow{}, errNotFound
	}
	cur, err := q.LockCampaign(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && cur.DeletedAt != nil) {
		return dbq.LockCampaignRow{}, errNotFound
	}
	return cur, err
}

// lock locks a live campaign at the version the page read.
func lock(ctx context.Context, q *dbq.Queries, id string, version int) (dbq.LockCampaignRow, error) {
	cur, err := lockLive(ctx, q, id)
	if err != nil {
		return dbq.LockCampaignRow{}, err
	}
	if int(cur.Version) != version {
		return dbq.LockCampaignRow{}, errStale
	}
	return cur, nil
}

// Update saves the whole campaign from its sheet. Nothing changed is not saved and not audited.
func (s *Service) Update(ctx context.Context, a Actor, id string, in Input) (Campaign, error) {
	if !s.mayEdit(a) {
		return Campaign{}, forbidden(noEdit)
	}
	c, bad := check(in)
	if len(bad) > 0 {
		return Campaign{}, invalid(bad)
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockCampaigns(ctx); err != nil {
			return err
		}
		cur, err := lock(ctx, q, id, in.Version)
		if err != nil {
			return err
		}
		if c.code == "" { // cleared on the sheet: made from the title again, as on create
			if c.code, err = freeCode(ctx, q, CodeFrom(c.title), &id); err != nil {
				return err
			}
		}
		oldPieces, err := q.ListCampaignProducts(ctx, id)
		if err != nil {
			return err
		}
		oldIDs, oldNames := make([]string, len(oldPieces)), make([]string, len(oldPieces))
		for i, p := range oldPieces {
			oldIDs[i], oldNames[i] = p.ProductID, p.Name
		}
		before := clean{title: cur.Title, offer: cur.Offer, code: cur.Code, starts: cur.StartsOn, ends: cur.EndsOn, thumb: cur.ThumbAssetID,
			discount: cur.DiscountID, products: oldIDs}
		samePieces := slices.Equal(oldIDs, c.products)
		if same(before, c) && samePieces {
			return nil
		}
		if c.code != cur.Code {
			if taken, err := q.CampaignCodeTaken(ctx, dbq.CampaignCodeTakenParams{Code: c.code, ID: &id}); err != nil || taken {
				if err != nil {
					return err
				}
				return invalid(map[string]string{"code": "Another campaign uses this code."})
			}
		}
		newThumb := text(c.thumb) != text(cur.ThumbAssetID)
		if newThumb && c.thumb != nil {
			if err := checkThumb(ctx, q, *c.thumb); err != nil {
				return err
			}
		}
		oldDiscount, err := discountName(ctx, q, cur.DiscountID)
		if err != nil {
			return err
		}
		// Only a newly picked code is checked: one switched off since it was picked stays, shown as off.
		discount := oldDiscount
		if text(c.discount) != text(cur.DiscountID) {
			discount = ""
			if c.discount != nil {
				if discount, err = checkDiscount(ctx, q, *c.discount); err != nil {
					return err
				}
			}
		}
		names := oldNames
		if !samePieces {
			if names, err = pieceNames(ctx, q, c.products); err != nil {
				return err
			}
			if err := setPieces(ctx, q, id, c.products); err != nil {
				return err
			}
		}
		if err := q.UpdateCampaign(ctx, dbq.UpdateCampaignParams{Title: c.title, Offer: c.offer, Code: c.code, StartsOn: c.starts, EndsOn: c.ends,
			ThumbAssetID: c.thumb, DiscountID: c.discount, ByName: a.Name, ID: id}); err != nil {
			return fmt.Errorf("save campaign: %w", err)
		}
		if newThumb && cur.ThumbAssetID != nil {
			if err := media.Unuse(ctx, q, thumbUsage(id, *cur.ThumbAssetID, cur.Title)); err != nil {
				return err
			}
		}
		if c.thumb != nil && (newThumb || c.title != cur.Title) { // a new title renames the line in Media's usage list
			if err := media.Use(ctx, q, thumbUsage(id, *c.thumb, c.title)); err != nil {
				return mediaProblem(err)
			}
		}
		return record(ctx, q, a, audit.ActionCampaignUpdated, id, snapshot(before, oldNames, oldDiscount), snapshot(c, names, discount))
	})
	if err != nil {
		return Campaign{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Campaign %s changed by %s", c.title, a.Name))
	return s.get(ctx, s.q, id, true)
}

// same says the words, dates and picture are unchanged (the pieces are compared apart).
func same(a, b clean) bool {
	return a.title == b.title && a.offer == b.offer && a.code == b.code && text(day(a.starts)) == text(day(b.starts)) &&
		text(day(a.ends)) == text(day(b.ends)) && text(a.thumb) == text(b.thumb) && text(a.discount) == text(b.discount)
}

// Delete removes a campaign (soft) and frees its thumbnail and its code.
func (s *Service) Delete(ctx context.Context, a Actor, id string, version int) error {
	if !s.mayEdit(a) {
		return forbidden(noEdit)
	}
	var title string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		cur, err := lock(ctx, q, id, version)
		if err != nil {
			return err
		}
		title = cur.Title
		// The store keeps sending an email that is going, so a campaign with one waiting or going is kept.
		if busy, err := q.CampaignEmailsBusy(ctx, id); err != nil {
			return err
		} else if busy > 0 {
			return problem(http.StatusConflict, "EMAILS_GOING", "An email of this campaign waits for its time or is going out. Call it back or stop it first.", nil)
		}
		people, err := q.CampaignPeopleCount(ctx, id)
		if err != nil {
			return err
		}
		if err := q.SoftDeleteCampaign(ctx, dbq.SoftDeleteCampaignParams{ByName: a.Name, ID: id}); err != nil {
			return err
		}
		// Its people go with it: nobody is kept on a campaign that is gone.
		if err := q.CampaignRemoveAllPeople(ctx, id); err != nil {
			return err
		}
		if cur.ThumbAssetID != nil {
			if err := media.Unuse(ctx, q, thumbUsage(id, *cur.ThumbAssetID, cur.Title)); err != nil {
				return err
			}
		}
		return record(ctx, q, a, audit.ActionCampaignDeleted, id, map[string]any{"title": cur.Title, "campaign_code": cur.Code, "people": people}, nil)
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Campaign %s deleted by %s", title, a.Name))
	return nil
}

// PromptResult is the campaign after its prompt was written, with any rule the prompt still breaks.
type PromptResult struct {
	Campaign Campaign `json:"campaign"`
	Problems []string `json:"problems"`
}

// WritePrompt asks the Campaign image bot for the prompt and saves it on the campaign. idea is the person's own picture
// idea, or empty for a fresh close shot of the pieces. The bot is called outside the transaction; the answer is saved
// only if nobody changed the campaign meanwhile.
func (s *Service) WritePrompt(ctx context.Context, a Actor, id string, version int, idea string) (PromptResult, error) {
	if !s.mayEdit(a) {
		return PromptResult{}, forbidden(noEdit)
	}
	idea = strings.Join(strings.Fields(idea), " ")
	if utf8.RuneCountInString(idea) > aiwrite.MaxIdea {
		return PromptResult{}, invalid(map[string]string{"idea": fmt.Sprintf("Use at most %d letters.", aiwrite.MaxIdea)})
	}
	c, err := s.get(ctx, s.q, id, true)
	if err != nil {
		return PromptResult{}, err
	}
	if c.Version != version {
		return PromptResult{}, errStale
	}
	f := aiwrite.CampaignFacts{Title: c.Title, Offer: c.Offer, Idea: idea}
	for _, p := range c.Pieces {
		pf, err := s.facts(ctx, p.ProductID)
		if err != nil {
			return PromptResult{}, fmt.Errorf("read piece %s: %w", p.Name, err)
		}
		// Only what the piece is: never its search words.
		f.Pieces = append(f.Pieces, aiwrite.Facts{Kind: "product", Name: pf.Name, SubBrand: pf.SubBrand, Colours: pf.Colours, Details: pf.Details})
	}
	d, err := s.writer.CampaignImagePrompt(ctx, f)
	if err != nil {
		return PromptResult{}, aiwrite.Problem(err)
	}
	if utf8.RuneCountInString(d.Text) > aiwrite.MaxImagePrompt {
		d.Text = string([]rune(d.Text)[:aiwrite.MaxImagePrompt])
	}
	if err := s.savePrompt(ctx, a, id, version, d.Text, audit.ActionCampaignPromptWritten); err != nil {
		return PromptResult{}, err
	}
	out, err := s.get(ctx, s.q, id, true)
	if err != nil {
		return PromptResult{}, err
	}
	problems := d.Problems
	if problems == nil {
		problems = []string{}
	}
	return PromptResult{Campaign: out, Problems: problems}, nil
}

// SetPrompt saves the prompt as the person edited it.
func (s *Service) SetPrompt(ctx context.Context, a Actor, id string, version int, prompt string) (Campaign, error) {
	if !s.mayEdit(a) {
		return Campaign{}, forbidden(noEdit)
	}
	prompt = strings.TrimSpace(prompt)
	if utf8.RuneCountInString(prompt) > aiwrite.MaxImagePrompt {
		return Campaign{}, invalid(map[string]string{"image_prompt": fmt.Sprintf("Use at most %d letters.", aiwrite.MaxImagePrompt)})
	}
	if err := s.savePrompt(ctx, a, id, version, prompt, audit.ActionCampaignPromptEdited); err != nil {
		return Campaign{}, err
	}
	return s.get(ctx, s.q, id, true)
}

func (s *Service) savePrompt(ctx context.Context, a Actor, id string, version int, prompt, action string) error {
	return s.inTx(ctx, func(q *dbq.Queries) error {
		cur, err := lock(ctx, q, id, version)
		if err != nil {
			return err
		}
		if cur.ImagePrompt == prompt {
			return nil
		}
		if err := q.SetCampaignPrompt(ctx, dbq.SetCampaignPromptParams{ImagePrompt: prompt, ByName: a.Name, ID: id}); err != nil {
			return err
		}
		// The prompt is kept once, as it is now; the one before is in the entry before this.
		return record(ctx, q, a, action, id, nil, map[string]any{"title": cur.Title, "prompt": prompt})
	})
}
