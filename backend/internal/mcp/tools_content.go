package mcp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Store content changes (Phase 18, F1b): pages and site words save into the site's draft, which shoppers never see
// until it is published; publishing, discarding the draft and bringing back an old version ask the person first.

// siteView reads the site as Mission Control shows it (the draft when there is one).
func siteView(ctx context.Context, s *Server) (map[string]json.RawMessage, error) {
	raw, err := s.get(ctx, "/site", nil)
	if err != nil {
		return nil, err
	}
	var view map[string]json.RawMessage
	return view, json.Unmarshal(raw, &view)
}

// draftRevision is the draft's revision to save over, or nil when there is no draft yet.
func draftRevision(view map[string]json.RawMessage) *int {
	var rev *int
	_ = json.Unmarshal(view["draft_revision"], &rev)
	return rev
}

const base32 = "abcdefghijklmnopqrstuvwxyz234567"

// newID makes an id like the screens do: p_k3x9a2bq for a page, s_ for a section.
func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	out := make([]byte, len(b))
	for i, c := range b {
		out[i] = base32[int(c)%32]
	}
	return prefix + "_" + string(out)
}

// withSectionIDs gives a new section (no id) its id, keeping every other id as it is.
func withSectionIDs(sections []map[string]any) []map[string]any {
	for _, sec := range sections {
		if id, _ := sec["id"].(string); id == "" {
			sec["id"] = newID("s")
		}
	}
	return sections
}

func sectionsArg(args map[string]any) ([]map[string]any, bool, error) {
	raw, ok := args["sections"]
	if !ok {
		return nil, false, nil
	}
	b, _ := json.Marshal(raw)
	var out []map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, true, plainError("sections must be a list of sections, as get_site part page returns them.")
	}
	return withSectionIDs(out), true, nil
}

var savePageCard = Card{
	Name: "save_page", Title: "Save a page", Part: "Store content", Kind: Draft, Perm: auth.PermContentEdit,
	Does: "Saves one store page into the site's draft: its title, whether it is hidden, its search title and description, its sections and its Journal story, or makes a new page at a new address. slug home saves the home page's sections, and slug women the front page of the women's side. On the home page a door section ({type: door, eyebrow, heading, button_label, asset_id, alt}) leads to the women's side; on the women's front page a journal section ({type: journal, heading, view_all}) shows its newest stories.",
	When: "Read the page with get_site part page first and send back only what changes; sections replace the page's sections in the order given. Use publish_site afterwards to make it live. " +
		"To write a new Journal story: find its photographs with get_media or add them with upload_photo and finish_upload, then send a new slug with title, story true, excerpt, cover_id, cover_alt, seo_title, seo_description and sections. " +
		"To change a story, send its slug and only the parts that change.",
	Returns: "the saved draft's revision and whether the site has unpublished changes.",
	Rules:   "Store text is Markdown. Run check_words on every text first. A section keeps its id; a new section is sent without one.",
	Next:    "Tell the person it is saved as a draft, and offer publish_site.",
	Screen:  "Pages, open the page, edit, Save.",
	Input: object([]string{"slug"}, map[string]any{
		"slug":            text("The page's address after /pages/, for example \"about\"; home for the home page, women for the women's front page; a new address makes a new page.", 120),
		"title":           text("The page's title.", 120),
		"hidden":          map[string]any{"type": "boolean", "description": "true hides the page from the store."},
		"seo_title":       text("The search title; check_words kind seo_title checks its length.", 120),
		"seo_description": text("The search description; check_words kind seo_description checks its length.", 300),
		"sections":        map[string]any{"type": "array", "items": map[string]any{"type": "object"}, "maxItems": 40, "description": "The page's sections in order, each as get_site returns it; leave out to keep them. The ones a story uses: {type: text, heading, body (Markdown, up to 2,000 letters), align: left}, {type: photo, asset_id, alt, caption} and {type: featured, product_slug} for one piece from the store."},
		"story":           map[string]any{"type": "boolean", "description": "true shows the page as a story on the store's Journal (/journal) too, false takes it off the Journal and keeps its cover and excerpt."},
		"story_date":      text("The story's day as YYYY-MM-DD, today or earlier; left out, publishing it the first time sets the day.", 10),
		"excerpt":         text("Up to 200 letters of plain text under the story on the Journal; without it the search description shows.", 300),
		"cover_id":        text("The id of the story's cover photograph in Media; a story needs one before publishing.", 60),
		"story_side":      map[string]any{"type": "string", "enum": []string{"men", "women", "both"}, "description": "Whose Journal the story is in; both when left out."},
		"cover_alt":       text("What the cover shows, for people who cannot see it; a story needs it before publishing.", 200),
	}),
	Covers: []string{"GET /site", "PUT /site/draft"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		view, err := siteView(ctx, s)
		if err != nil {
			return nil, err
		}
		var pages struct {
			Home struct {
				Sections []map[string]any `json:"sections"`
			} `json:"home"`
			Women struct {
				Sections []map[string]any `json:"sections"`
			} `json:"women"`
			List []map[string]any `json:"list"`
		}
		if err := json.Unmarshal(view["pages"], &pages); err != nil {
			return nil, err
		}
		sections, hasSections, err := sectionsArg(args)
		if err != nil {
			return nil, err
		}
		slug := argString(args, "slug")
		if slug == "home" || slug == "women" {
			if !hasSections {
				return nil, plainError("For a front page send its sections.")
			}
			if slug == "women" {
				pages.Women.Sections = sections
			} else {
				pages.Home.Sections = sections
			}
		} else {
			var page map[string]any
			for _, p := range pages.List {
				if p["slug"] == slug {
					page = p
				}
			}
			if page == nil {
				if argString(args, "title") == "" {
					return nil, plainError("A new page needs a title.")
				}
				page = map[string]any{"id": newID("p"), "slug": slug, "hidden": false, "seo": map[string]any{"title": "", "description": ""}, "sections": []any{}}
				pages.List = append(pages.List, page)
			}
			if t, ok := args["title"].(string); ok {
				page["title"] = t
			}
			if h, ok := args["hidden"].(bool); ok {
				page["hidden"] = h
			}
			seo, _ := page["seo"].(map[string]any)
			if seo == nil {
				seo = map[string]any{}
			}
			if t, ok := args["seo_title"].(string); ok {
				seo["title"] = t
			}
			if d, ok := args["seo_description"].(string); ok {
				seo["description"] = d
			}
			page["seo"] = seo
			if hasSections {
				page["sections"] = sections
			}
			setStory(page, args)
		}
		return saveDraft(ctx, s, view, map[string]any{"pages": pages})
	},
}

// setStory puts the Journal arguments that were sent on a page, keeping what it had for the rest.
func setStory(page, args map[string]any) {
	story, _ := page["story"].(map[string]any)
	if story == nil {
		story = map[string]any{"on": false}
	}
	cover, _ := story["cover"].(map[string]any)
	if cover == nil {
		cover = map[string]any{}
	}
	sent := false
	set := func(into map[string]any, key, arg string) {
		if v, ok := args[arg]; ok {
			into[key], sent = v, true
		}
	}
	set(story, "on", "story")
	set(story, "date", "story_date")
	set(story, "excerpt", "excerpt")
	set(story, "side", "story_side")
	if id, ok := args["cover_id"]; ok && id != cover["asset_id"] {
		// The old photograph's description and focus point say nothing true about a new one.
		cover = map[string]any{}
	}
	set(cover, "asset_id", "cover_id")
	set(cover, "alt", "cover_alt")
	if sent {
		story["cover"] = cover
		page["story"] = story
	}
}

// saveDraft saves parts of the site over the draft's current revision; a change someone else saved first gets the
// screen's conflict words.
func saveDraft(ctx context.Context, s *Server, view map[string]json.RawMessage, parts map[string]any) (any, error) {
	parts["revision"] = draftRevision(view)
	raw, err := s.call(ctx, http.MethodPut, "/site/draft", nil, parts)
	if err != nil {
		return nil, err
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return map[string]json.RawMessage{"draft_revision": out["draft_revision"], "has_unpublished_changes": out["has_unpublished_changes"], "readiness": out["readiness"]}, nil
}

// siteWordParts are the parts update_site saves whole, in the same shape get_site reads them.
var siteWordParts = []string{"footer", "announcement", "notice", "notify", "checkout", "nav", "brand", "contact", "fonts", "theme", "emails", "seo", "mode", "design", "frame", "app", "season", "women", "redirects"}

var updateSiteCard = Card{
	Name: "update_site", Title: "Change site words and settings", Part: "Store content", Kind: Draft, Perm: auth.PermContentEdit,
	Does:    "Saves one part of the site into its draft, from footer to redirects (the list in part). Theme holds the greys and the new store's highlight (red or ink); design is which store people see (current, team, everyone), moved by owners and admins; frame is the new store's dock and search words, plus the piece notes (few left, how many left with {count}, when an offer ends with {date}), the Delivery and returns lines (delivery_1 to delivery_4, delivery_read), the pre-order promise (preorder_promise, up to 120) and the Journal's line (journal_intro, up to 160); app is the Home Screen app card: on shows or hides it, an empty word is the store's own (keep the phone's button names). Season is the festive look (men_only keeps it off the women's side): owners and admins move it, editors its words and words_women. Women is the women's side: owners and admins move its state (off, team, everyone) and wall (moving, still), editors its words. Opening or closing the store is set_store_mode.",
	When:    "Read the part with get_site first, change only what was asked, and send the whole part back. Pages and the home page use save_page. Use publish_site to make it live.",
	Returns: "the saved draft's revision and whether the site has unpublished changes.",
	Rules:   "Store text is Markdown with links only to store paths or https. Run check_words on every text first.",
	Next:    "Tell the person it is saved as a draft, and offer publish_site.",
	Screen:  "Site, the part's card, Save draft.",
	Input: object([]string{"part", "value"}, map[string]any{
		"part":  map[string]any{"type": "string", "enum": siteWordParts, "description": "Which part to save."},
		"value": map[string]any{"description": "The whole part, as get_site returned it, with the change made."},
	}),
	Covers: []string{"PUT /site/draft"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		part := argString(args, "part")
		if !contains(siteWordParts, part) {
			return nil, plainError("part must be one of: " + strings.Join(siteWordParts, ", ") + ".")
		}
		if part == "mode" {
			return nil, plainError("Opening or closing the store is set_store_mode, which only owners can use. Nothing changed.")
		}
		value, ok := args["value"]
		if !ok || value == nil {
			return nil, plainError("Send the whole part as value.")
		}
		view, err := siteView(ctx, s)
		if err != nil {
			return nil, err
		}
		return saveDraft(ctx, s, view, map[string]any{part: value})
	},
}

type siteChange struct {
	Field string `json:"field"`
	Label string `json:"label"`
}

// siteDiff lists the draft's changes against the live site.
func siteDiff(ctx context.Context, s *Server) ([]siteChange, error) {
	raw, err := s.get(ctx, "/site/diff", nil)
	if err != nil {
		return nil, err
	}
	var d struct {
		Changes []siteChange `json:"changes"`
	}
	return d.Changes, json.Unmarshal(raw, &d)
}

// isModeChange reports a change to the store's mode or its closed page (fields mode_state, mode_title, mode_body).
func isModeChange(c siteChange) bool { return strings.HasPrefix(c.Field, "mode_") }

// labelsWords joins change labels for a preview, eight at most.
func labelsWords(changes []siteChange) string {
	labels := make([]string, 0, len(changes))
	for _, c := range changes {
		labels = append(labels, c.Label)
	}
	if len(labels) > 8 {
		labels = append(labels[:8], fmt.Sprintf("and %d more", len(labels)-8))
	}
	return strings.Join(labels, ", ")
}

// changesWords sums up the draft's changes against the live site, for a preview.
func changesWords(ctx context.Context, s *Server) (string, error) {
	changes, err := siteDiff(ctx, s)
	return changesText(changes), err
}

func changesText(changes []siteChange) string {
	if len(changes) == 0 {
		return "nothing differs from the live site"
	}
	return labelsWords(changes) + " changed"
}

var errModeOwnersOnly = plainError("Opening or closing the store from a connected app is for owners only. Ask an owner, who can use set_store_mode. Nothing changed.")

// errModeAsksFirst keeps opening and closing the store behind its own question, even for an app that no longer asks.
var errModeAsksFirst = plainError("This draft opens or closes the store, and this app makes everyday changes without asking, so it is not published here. Publish it on the Site screen, or use set_store_mode, which always asks. Nothing changed.")

// publishableChanges reads the draft's changes and refuses them when they would open or close the store and the
// person is not an owner.
func publishableChanges(ctx context.Context, s *Server) ([]siteChange, error) {
	changes, err := siteDiff(ctx, s)
	if err != nil {
		return nil, err
	}
	if p, ok := auth.FromContext(ctx); slices.ContainsFunc(changes, isModeChange) && (!ok || !p.May(auth.PermStoreMode)) {
		return nil, errModeOwnersOnly
	}
	return changes, nil
}

var publishSiteCard = Card{
	Name: "publish_site", Title: "Publish the site", Part: "Store content", Kind: Confirm, Everyday: true, Perm: auth.PermPublishRun,
	Does:    "Publishes the site: every saved draft change to pages, menu, footer and site words goes live on the store for shoppers.",
	When:    "Use it when the person asks to make draft changes live; site_changes shows what will change first.",
	Returns: "the new live version and when shoppers see it. If someone published in between, it says so; read site_changes again.",
	Next:    "Say what went live.",
	Screen:  "Site, Publish.",
	Input:   object(nil, map[string]any{"note": text("A short note for the version history, for example \"New shipping words\".", 200)}),
	Covers:  []string{"GET /site/diff", "POST /site/publish"},
	Preview: func(ctx context.Context, s *Server, _ map[string]any) (string, error) {
		changes, err := publishableChanges(ctx, s)
		if err != nil {
			return "", err
		}
		return "Publish the site: " + changesText(changes) + ".", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		view, err := siteView(ctx, s)
		if err != nil {
			return nil, err
		}
		// Checked again after reading the revision: a draft saved since is refused by the publish as out of date.
		changes, err := publishableChanges(ctx, s)
		if err != nil {
			return nil, err
		}
		if c, _ := connFrom(ctx); !c.AskFirst && slices.ContainsFunc(changes, isModeChange) {
			return nil, errModeAsksFirst
		}
		rev := draftRevision(view)
		if rev == nil {
			return nil, plainError("There is no draft to publish: the live site already has every saved change.")
		}
		raw, err := s.call(ctx, http.MethodPost, "/site/publish", nil, map[string]any{"revision": *rev, "note": argString(args, "note")})
		if err != nil {
			return nil, err
		}
		// The answer is the whole site; the agent needs only which version went live and when.
		var v struct {
			Version     *int    `json:"published_version"`
			PublishedAt *string `json:"published_at"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return map[string]any{"live_version": v.Version, "published_at": v.PublishedAt, "shoppers_see_it": "within a minute"}, nil
	},
}

var discardDraftCard = Card{
	Name: "discard_site_draft", Title: "Throw away the site's draft", Part: "Store content", Kind: Confirm, Perm: auth.PermContentEdit,
	Does:    "Throws away every unpublished change to the site, so the draft matches what is live again.",
	When:    "Use it only when the person asks to drop the draft; site_changes shows what would be lost.",
	Returns: "that the draft is gone.",
	Screen:  "Site, Discard.",
	Covers:  []string{"GET /site/diff", "DELETE /site/draft"},
	Preview: func(ctx context.Context, s *Server, _ map[string]any) (string, error) {
		w, err := changesWords(ctx, s)
		return "Throw away the site's draft, which cannot be undone: " + w + ".", err
	},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		if _, err := s.call(ctx, http.MethodDelete, "/site/draft", nil, nil); err != nil {
			return nil, err
		}
		return "The draft is gone; the site's working copy matches what is live.", nil
	},
}

var restoreVersionCard = Card{
	Name: "restore_version", Title: "Bring back an old version", Part: "Store content", Kind: Confirm, Everyday: true, Perm: auth.PermPublishRestore,
	StillAsks: func(args map[string]any) bool {
		replace, _ := args["replace_draft"].(bool)
		return replace
	},
	Does:    "Brings back an old published version of the site, or of one product or collection, as the new draft, ready to publish.",
	When:    "Find the version with list_site_versions, or get_product or get_collection include versions (send its id and current_version, the record's version now). A site draft that already exists is replaced only with replace_draft true.",
	Returns: "the new draft, and any photograph that no longer exists and was left out.",
	Next:    "Offer publish_site, or publish for a product, to make it live.",
	Screen:  "Site, Version history, or the product's or collection's Versions, open the version, Restore.",
	Input: object([]string{"kind", "version"}, map[string]any{
		"kind":            map[string]any{"type": "string", "enum": []string{"site", "product", "collection"}, "description": "What to bring back: site, product or collection."},
		"version":         map[string]any{"type": "integer", "minimum": 1, "description": "The version number to bring back."},
		"id":              text("product or collection: its id.", 36),
		"current_version": map[string]any{"type": "integer", "minimum": 1, "description": "product or collection: its version now, from get_product or get_collection, so a change saved since is refused, never overwritten."},
		"replace_draft":   map[string]any{"type": "boolean", "description": "site: true to replace a draft that already exists."},
	}),
	Covers: []string{"POST /site/versions/{n}/restore", "GET /products/{id}", "POST /products/{id}/versions/{n}/restore", "GET /collections/{id}", "POST /collections/{id}/versions/{n}/restore"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		n, ok := intArg(args, "version")
		if !ok || n < 1 {
			return "", plainError("version must be a version number.")
		}
		if k := argString(args, "kind"); k == "product" || k == "collection" {
			name, err := versionedName(ctx, s, args)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("Bring back version %d of %s as its draft.", n, name), nil
		}
		return fmt.Sprintf("Bring back version %d of the site as the draft.", n), nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		n, _ := intArg(args, "version")
		if k := argString(args, "kind"); k == "product" || k == "collection" {
			return restoreRecordVersion(ctx, s, args, n)
		}
		replace, _ := args["replace_draft"].(bool)
		return s.call(ctx, http.MethodPost, "/site/versions/"+strconv.Itoa(n)+"/restore", nil, map[string]any{"replace_draft": replace})
	},
}

var previewLinkCard = Card{
	Name: "site_preview_link", Title: "Preview link for the draft", Part: "Store content", Kind: Direct, Perm: auth.PermContentEdit,
	Does:    "Makes a short lived link that shows the store with the site's draft, so the person can look before publishing.",
	When:    "Use it after saving changes, before publish_site.",
	Returns: "the link and when it stops working.",
	Screen:  "Site, Preview on the store.",
	Covers:  []string{"POST /site/preview-link"},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		raw, err := s.call(ctx, http.MethodPost, "/site/preview-link", nil, nil)
		if err != nil {
			return nil, err
		}
		return raw, nil
	},
}

func emailDraftArgs(args map[string]any) map[string]any {
	return map[string]any{"kind": argString(args, "kind"), "subject": argString(args, "subject"), "body": argString(args, "body")}
}

var emailInput = object([]string{"kind", "subject", "body"}, map[string]any{
	"kind":    text("Which email, as get_site part emails names it, for example \"order_paid\".", 60),
	"subject": text("The subject line.", 200),
	"body":    text("The email's words in Markdown, with its placeholders kept.", 10000),
})

var previewEmailCard = Card{
	Name: "preview_email", Title: "Preview an email", Part: "Store content", Kind: Read, Perm: auth.PermContentView,
	Does:    "Shows an email's words as a shopper would get it, with sample details, without sending it.",
	When:    "Use it before saving new email words with update_site part emails.",
	Returns: "the subject and the email as a shopper reads it.",
	Screen:  "Site, Emails, the email, Preview.",
	Input:   emailInput,
	Covers:  []string{"POST /site/emails/preview"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		raw, err := s.call(ctx, http.MethodPost, "/site/emails/preview", nil, emailDraftArgs(args))
		if err != nil {
			return nil, err
		}
		return raw, nil
	},
}

var testEmailCard = Card{
	Name: "send_test_email", Title: "Send a test email to yourself", Part: "Store content", Kind: Direct, Perm: auth.PermContentEdit,
	Does:    "Sends one test of an email to the person's own address, never a shopper's.",
	When:    "Use it when the person wants to see an email in their own inbox.",
	Returns: "that it was sent, and to which of their addresses.",
	Screen:  "Site, Emails, the email, Send a test.",
	Input:   emailInput,
	Covers:  []string{"POST /site/emails/test"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		raw, err := s.call(ctx, http.MethodPost, "/site/emails/test", nil, emailDraftArgs(args))
		if err != nil {
			return nil, err
		}
		return raw, nil
	},
}
