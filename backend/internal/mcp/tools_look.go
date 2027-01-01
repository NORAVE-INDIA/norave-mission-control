package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/aiwrite"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

var uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// allCards is every tool, in the fixed order tools/list sends them (an unchanged list costs an app nothing to reload).
func allCards() []Card {
	return []Card{
		whoamiCard, howtoCard, searchCard, whatsNewCard, markNewsSeenCard, checkWordsCard,
		getSiteCard, siteLinksCard, siteChangesCard, siteVersionsCard, savePageCard, updateSiteCard, previewLinkCard, previewEmailCard, testEmailCard,
		publishSiteCard, setStoreModeCard, discardDraftCard, restoreVersionCard,
		listProductsCard, getProductCard, createProductCard, updateProductCard, setProductPhotosCard, draftSEOCard, duplicateProductCard, updateSizesCard, setSizeSellingCard,
		schedulePriceCard, endPriceCard, getDiscountsCard, saveDiscountCard, setDiscountActiveCard,
		getSizeChartsCard, saveSizeChartCard, getSubBrandsCard, saveSubBrandCard,
		amazonCheckCard, runAmazonCheckCard, setAmazonSKUCard,
		listCollectionsCard, getCollectionCard, saveCollectionCard, setCollectionProductsCard, productCategoriesCard, setProductCategoryCard,
		getRailsCard, updateTrendingCard, updateClothingRailCard, getLooksCard, saveLookCard, setLookPinsCard, setLookPhotosCard, reorderCard,
		getShareLinksCard, saveShareLinkCard, setShareLinkActiveCard,
		getMediaCard, uploadPhotoCard, finishUploadCard, updateMediaCard, lookFitCard,
		findBarcodeCard, getBarcodesCard, assignBarcodeCard, changeBarcodeCard, adjustStockCard, receiveStockCard, countStockCard, getBatchesCard, planBatchCard, updateBatchCard, openBatchCard, closeBatchCard, goAheadCard, batchNewDateCard, batchArrivedCard, dispatchBatchCard, getDeliveryCard, updateDeliveryCard,
		listOrdersCard, ordersTodayCard, getOrderCard, paperLinkCard, getOrderAlertsCard, setOrderAlertsCard,
		packOrdersCard, shipOrdersCard, holdOrderCard, releaseOrderCard, changeAddressCard, markAddressRightCard, getCouriersCard, bookShiprocketCard, bookTogetherCard, askPickupAgainCard, cancelBookingCard, correctTrackingCard, markDeliveredCard,
		markCameBackCard, undoCameBackCard, sendAgainCard, keepOrderCard, answerReturnCard, bookReturnPickupCard, checkReturnPieceCard, addOrderNoteCard, setBoxCard,
		getComplaintsCard, answerComplaintCard, addComplaintNoteCard,
		getReviewsCard, answerReviewCard,
		dashboardCard, analyticsCard, getVisitCard,
		getPeopleCard, personActionCard, getListsCard, markListToldCard,
		getCampaignsCard, saveCampaignCard, campaignImagePromptCard, saveCampaignEmailCard, sendTestCampaignEmailCard, sendCampaignEmailCard, saveJourneyCard, switchJourneyCard,
		getLeadsCard, findLeadsCard, scrapeLeadsCard, saveLeadCard, importLeadsCard, deleteLeadCard,
		getInvoicesCard, saveInvoiceDraftCard, previewInvoiceCard, issueInvoiceCard, emailInvoiceCard, discardInvoiceDraftCard,
		gstReturnsCard, getSellerCard, changeSellerDetailsCard,
		moneyReportCard, checkPayoutsCard, markPayoutReviewedCard, getCostsCard, setCostCard,
		getExpensesCard, saveExpenseCard, markInputCreditCard, uploadBillCard, finishBillCard, readBillCard, getPartnersCard,
		saveRecurringExpenseCard, setRecurringStateCard, saveSettlementCard, deleteExpenseCard,
		getVendorsCard, saveVendorCard, vendorFromLeadCard, uploadLicenceFileCard, saveLicenceCard, removeLicenceCard,
		getPurchaseOrdersCard, savePurchaseOrderCard, setPurchaseOrderStateCard, receivePurchaseOrderCard,
		getBoardCard, saveBoardCardCard, moveBoardCardCard, removeBoardCardCard, qrLinkCard, getAISettingsCard, setAIBotCard, setAIModelCard,
		getSystemCard, getOutboxCard, outboxActionCard, getIntegrationsCard, getAuditCard,
		publishCard, unpublishCard, archiveCard, unarchiveCard, discardChangesCard, deleteCard, restoreDeletedCard,
	}
}

func object(required []string, props map[string]any) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

func text(desc string, maxLen int) map[string]any {
	return map[string]any{"type": "string", "description": desc, "maxLength": maxLen}
}

func argString(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

var whoamiCard = Card{
	Name: "whoami", Title: "Who am I", Part: "Help", Kind: Read,
	Does:    "Says who you act for in Mission Control: their name, role, whether they are a partner, the connection (Look only or Look and change) and the environment.",
	When:    "Use it first in a conversation, and before any change, to say which environment you are in.",
	Returns: "the name, role, partner, connection, whether everyday changes ask first, app and environment (Production is the real store).",
	Screen:  "Account shows your name and role.",
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		p, _ := auth.FromContext(ctx)
		c, _ := connFrom(ctx)
		kind := "Look only"
		if c.CanChange {
			kind = "Look and change"
		}
		return map[string]any{"name": p.FullName, "role": p.Role, "partner": p.Partner, "connection": kind, "asks_before_everyday_changes": c.AskFirst, "app": c.App, "environment": s.environment()}, nil
	},
}

var howtoCard = Card{
	Name: "how_to_in_mission_control", Title: "How to do it in Mission Control", Part: "Help", Kind: Read,
	Does:    "Gives the exact steps in Mission Control for something this connection does not do, such as refunds, the Vault, the team, keys, downloads, or anything your role may not do here.",
	When:    "Use it whenever no tool does what the person asks, instead of looking for a way around.",
	Returns: "what it is, why it is not done through the app, who can do it and whether the person's role can, the numbered steps with the page and button names, whether it asks for a fresh code, and a link to the page.",
	Next:    "Give the person the steps and the link as they are.",
	Screen:  "Every page of Mission Control.",
	Input:   object([]string{"task"}, map[string]any{"task": text("What the person wants, in their words, for example \"refund NRV-1004\" or \"add Harman to the team\".", 300)}),
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		p, _ := auth.FromContext(ctx)
		hits := matchHowto(argString(args, "task"))
		if len(hits) == 0 {
			c, _ := connFrom(ctx)
			if card, ok := s.blockedTool(p, c.CanChange, argString(args, "task")); ok {
				return map[string]any{"found": true, "best": s.blockedAnswer(p, c.CanChange, card)}, nil
			}
			titles := make([]string, len(howtos))
			for i, h := range howtos {
				titles[i] = h.Title
			}
			return map[string]any{"found": false, "note": "Nothing matched. These are the things done only in Mission Control; ask the person which one they mean.", "topics": titles}, nil
		}
		out := map[string]any{"found": true, "best": s.howtoAnswer(p, hits[0])}
		if len(hits) > 1 {
			out["also"] = []string{hits[1].Title}
		}
		return out, nil
	},
}

var searchCard = Card{
	Name: "search", Title: "Search Mission Control", Part: "Search", Kind: Read,
	Does:    "Searches Mission Control like the search bar: products, collections, orders, people, pages and more, close spellings included, only what the person's role may see.",
	When:    "Use it to find something by name, number or word before reading it with its own tool.",
	Returns: "the matches by kind, each with its name and where it lives in Mission Control; emails are masked.",
	Screen:  "The search bar at the top of every page.",
	Input:   object([]string{"query"}, map[string]any{"query": text("The words or number to look for, for example \"chelsea\" or \"NRV-1004\".", 100)}),
	Covers:  []string{"GET /search"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		q := argString(args, "query")
		if q == "" {
			return nil, plainError("Say what to look for.")
		}
		raw, err := s.get(ctx, "/search", url.Values{"q": {q}})
		if err != nil {
			return nil, err
		}
		return json.RawMessage(maskEmails(raw)), nil
	},
}

var emailShape = regexp.MustCompile(`([A-Za-z0-9])[A-Za-z0-9._%+-]*@([A-Za-z0-9.-]+\.[A-Za-z]{2,})`)

// maskEmails hides shoppers' emails in an answer (plan section 8, rule 3): a•••@gmail.com.
func maskEmails(b []byte) []byte { return emailShape.ReplaceAll(b, []byte("$1•••@$2")) }

var whatsNewCard = Card{
	Name: "whats_new", Title: "What is new", Part: "Search", Kind: Read,
	Does:    "Lists what is new for the person in Mission Control (their Blinking Dot news): new orders, complaints, stock and batch changes, failures and due dates, newest first.",
	When:    "Use it when the person asks what changed or what needs them, optionally since a time.",
	Returns: "the items, each with its line, when it happened, whether it is waiting on the team (loud) and the page it belongs to.",
	Screen:  "The Blinking Dot on each page of the menu.",
	Input:   object(nil, map[string]any{"since": text("Only news after this time: \"today\", \"yesterday\", a date like 2026-12-07, or a date and time in ISO form.", 40)}),
	Covers:  []string{"GET /news"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		raw, err := s.get(ctx, "/news", nil)
		if err != nil {
			return nil, err
		}
		var feed struct {
			Items []struct {
				Line string    `json:"line"`
				Tab  string    `json:"tab"`
				Loud bool      `json:"loud"`
				At   time.Time `json:"at"`
			} `json:"items"`
		}
		if err := json.Unmarshal(raw, &feed); err != nil {
			return nil, err
		}
		since, err := sinceTime(argString(args, "since"), s.Now())
		if err != nil {
			return nil, err
		}
		type item struct {
			Line string `json:"line"`
			At   string `json:"at"`
			Loud bool   `json:"waiting_on_us"`
			Page string `json:"page"`
			Tab  string `json:"tab"`
		}
		out := []item{}
		for _, it := range feed.Items {
			if !since.IsZero() && it.At.Before(since) {
				continue
			}
			out = append(out, item{Line: it.Line, At: it.At.In(ist).Format("2 Jan 2006, 3:04 PM"), Loud: it.Loud, Page: s.Issuer + it.Tab, Tab: it.Tab})
		}
		return map[string]any{"items": out, "count": len(out)}, nil
	},
}

var markNewsSeenCard = Card{
	Name: "mark_news_seen", Title: "Mark news as seen", Part: "Search", Kind: Direct,
	Does:    "Marks everything new on one page of Mission Control as seen for the person, so its Blinking Dot goes out.",
	When:    "Use it after telling the person about the news of a page, when they ask to clear it.",
	Returns: "how many items were marked as seen.",
	Screen:  "Mark all seen, on the page the news belongs to.",
	Input:   object([]string{"tab"}, map[string]any{"tab": text("The page, as whats_new gives it in tab, for example \"/orders\".", 60)}),
	Covers:  []string{"POST /news/seen-all"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		return s.call(ctx, http.MethodPost, "/news/seen-all", nil, map[string]string{"tab": argString(args, "tab")})
	},
}

var ist = time.FixedZone("IST", 5*3600+30*60)

// sinceTime reads "today", "yesterday", a date or a date and time, in IST.
func sinceTime(v string, now time.Time) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	day := now.In(ist)
	midnight := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, ist)
	switch strings.ToLower(v) {
	case "today":
		return midnight, nil
	case "yesterday":
		return midnight.AddDate(0, 0, -1), nil
	}
	if t, err := time.ParseInLocation("2006-01-02", v, ist); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	return time.Time{}, plainError("since must be today, yesterday, a date like 2026-12-07, or a date and time in ISO form.")
}

var checkWordsCard = Card{
	Name: "check_words", Title: "Check words against the house rules", Part: "Help", Kind: Read,
	Does:    "Checks words before they are saved: NORAVÉ with the É, no long or double dashes, no place names, no email, phone or @ handle, no boasts, and for search titles and descriptions their length.",
	When:    "Use it on every text you are about to save to a page, product, collection or email.",
	Returns: "fine (true or false) and the problems in plain words.",
	Next:    "Fix each problem and check again before saving.",
	Screen:  "The editors in Mission Control show the same problems as you type.",
	Input: object([]string{"text"}, map[string]any{
		"text": text("The words to check.", 20000),
		"kind": map[string]any{"type": "string", "enum": []string{"words", "seo_title", "seo_description"}, "description": "words (default) for any text, seo_title or seo_description to also check the length search engines show."},
	}),
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		t := argString(args, "text")
		problems := aiwrite.CheckWords(t)
		n := utf8.RuneCountInString(t)
		switch argString(args, "kind") {
		case "seo_title":
			room := 51
			if s.TitleRoom != nil {
				room = s.TitleRoom(ctx)
			}
			if n > room {
				problems = append(problems, fmt.Sprintf("The title has %d letters; it may have %d before the store adds its name.", n, room))
			}
		case "seo_description":
			if n > aiwrite.MaxDescription {
				problems = append(problems, fmt.Sprintf("The description has %d letters; it may have %d.", n, aiwrite.MaxDescription))
			}
		}
		if problems == nil {
			problems = []string{}
		}
		return map[string]any{"fine": len(problems) == 0, "problems": problems}, nil
	},
}

// siteParts are the parts of the site get_site reads one at a time, so an answer stays small.
var siteParts = []string{"status", "pages", "page", "home", "footer", "announcement", "notice", "notify", "checkout", "nav", "brand", "contact", "fonts", "theme", "emails", "seo", "mode", "design", "frame", "app", "season", "women", "redirects", "readiness"}

var siteLinksCard = Card{
	Name: "site_links", Title: "Store pages a link can lead to", Part: "Store content", Kind: Read, Perm: auth.PermContentView,
	Does:    "Lists every store page a menu, footer, announcement or campaign link can lead to right now, each with its name and address. That is the fixed pages, the pages made in Pages, and the categories and products on the store.",
	When:    "Use it before setting any link, and pick an address from it, so the link never leads to a page that is not on the store. Publishing refuses a link that is not in this list.",
	Returns: "items, each with kind (page, content, category or product), label, href and a small photo address when it has one.",
	Screen:  "Site: the Choose a page button beside any link.",
	Covers:  []string{"GET /site/links"},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		return s.get(ctx, "/site/links", nil)
	},
}

var getSiteCard = Card{
	Name: "get_site", Title: "Read the site", Part: "Store content", Kind: Read, Perm: auth.PermContentView,
	Does:    "Reads one part of the store's site as Mission Control shows it: the draft when there is one, else what is live. Parts: status, pages (the list), page (one, by its address), home, footer, announcement, notice, notify, checkout, nav (the menu), brand, contact, fonts, theme, emails, seo, mode, design (which store people see), frame (dock and search words, piece notes, Delivery and returns lines), app (the Home Screen app card and its words), season (the Christmas and New Year look: off, christmas, new_year or dates, each look's dates, strength full or quiet, where the lights show, ledge the piece in the window by its address (with a see-through photo; empty is the hat), midnight (on, product: the piece the New Year button opens), evening, men_only keeps the look off the women's side, and words and words_women, which stand in for each side's opening words in a look, with closing, the line at the foot, and ribbon, the greetings across the top corner, with / between them; an empty word is the store's own; they never name an opening date or an offer that does not exist), women (the women's side: state off, team or everyone, wall moving or still, its menu and search words), redirects, readiness.",
	When:    "Use it before changing any words, and to answer what a page says. Use site_changes to see what differs from the live site.",
	Returns: "that part as JSON; status tells whether there are unpublished changes, the live version and when it was published.",
	Screen:  "Site and Pages in the menu.",
	Input: object([]string{"part"}, map[string]any{
		"part": map[string]any{"type": "string", "enum": siteParts, "description": "Which part to read."},
		"slug": text("For part page: the page's address, for example \"about\" or \"shipping\"; \"home\" for the home page, \"women\" for the front page of the women's side.", 120),
	}),
	Covers: []string{"GET /site"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		raw, err := s.get(ctx, "/site", nil)
		if err != nil {
			return nil, err
		}
		var view map[string]json.RawMessage
		if err := json.Unmarshal(raw, &view); err != nil {
			return nil, err
		}
		return sitePart(view, argString(args, "part"), argString(args, "slug"))
	},
}

func sitePart(view map[string]json.RawMessage, part, slug string) (any, error) {
	switch part {
	case "status":
		out := map[string]json.RawMessage{}
		for _, k := range []string{"draft_revision", "published_version", "published_at", "has_unpublished_changes", "can_edit", "can_publish"} {
			out[k] = view[k]
		}
		return out, nil
	case "pages", "page":
		var pages struct {
			Home  json.RawMessage `json:"home"`
			Women json.RawMessage `json:"women"`
			List  []struct {
				Slug   string `json:"slug"`
				Title  string `json:"title"`
				Hidden bool   `json:"hidden"`
			} `json:"list"`
		}
		var list struct {
			List []json.RawMessage `json:"list"`
		}
		if err := json.Unmarshal(view["pages"], &pages); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(view["pages"], &list)
		if part == "pages" {
			type row struct {
				Slug   string `json:"slug"`
				Title  string `json:"title"`
				Hidden bool   `json:"hidden"`
			}
			rows := []row{{Slug: "home", Title: "Home"}, {Slug: "women", Title: "Women's front page"}}
			for _, p := range pages.List {
				rows = append(rows, row{Slug: p.Slug, Title: p.Title, Hidden: p.Hidden})
			}
			return map[string]any{"pages": rows}, nil
		}
		switch slug {
		case "home":
			return pages.Home, nil
		case "women":
			return pages.Women, nil
		}
		for i, p := range pages.List {
			if p.Slug == slug && i < len(list.List) {
				return list.List[i], nil
			}
		}
		return nil, plainError(fmt.Sprintf("No page has the address %q. Read part pages for the list.", slug))
	}
	v, ok := view[part]
	if !ok || !contains(siteParts, part) {
		return nil, plainError("part must be one of: " + strings.Join(siteParts, ", ") + ".")
	}
	return v, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

var siteChangesCard = Card{
	Name: "site_changes", Title: "What the draft changes", Part: "Store content", Kind: Read, Perm: auth.PermContentView,
	Does:    "Shows what the site's draft changes compared with what is live, part by part.",
	When:    "Use it before publishing, and to tell the person what is waiting.",
	Returns: "the changed parts with what is live and what the draft says.",
	Screen:  "Site, the changes beside Publish.",
	Covers:  []string{"GET /site/diff"},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		return s.get(ctx, "/site/diff", nil)
	},
}

var siteVersionsCard = Card{
	Name: "list_site_versions", Title: "Site versions", Part: "Store content", Kind: Read, Perm: auth.PermContentView,
	Does:    "Lists the site's published versions, newest first, with who published each, when and why, or reads one version in full.",
	When:    "Use it to see what was live before, or which version to bring back.",
	Returns: "the versions 20 at a time (page for more), or with version set, that version in full.",
	Screen:  "Site, Version history.",
	Input: object(nil, map[string]any{
		"page":    map[string]any{"type": "integer", "minimum": 1, "description": "Which page of versions, from 1."},
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "Read this one version in full instead of the list."},
	}),
	Covers: []string{"GET /site/versions", "GET /site/versions/{n}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if n, ok := args["version"].(float64); ok && n >= 1 {
			return s.get(ctx, "/site/versions/"+strconv.Itoa(int(n)), nil)
		}
		page := 1
		if n, ok := args["page"].(float64); ok && n >= 1 {
			page = int(n)
		}
		return s.get(ctx, "/site/versions", url.Values{"page": {strconv.Itoa(page)}, "size": {"20"}})
	},
}
