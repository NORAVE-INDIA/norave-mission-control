package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// siteEntityID is the constant id the media usage rows of the site use.
const siteEntityID = "00000000-0000-0000-0000-000000000001"

// Actor is the signed in person behind a change (the same shape the catalog uses).
type Actor = catalog.Actor

// Service holds the site rules. It keeps no state, so two servers can run side by side.
type Service struct {
	db        auth.DB
	q         *dbq.Queries
	mediaBase string
	now       func() time.Time
	out       *outbox.Dispatcher
	// Preview link settings (WithPreview) and a stand in for reading the draft's version and revision (tests only).
	previewKeys []outbox.Key
	storeBase   string
	mcBase      string
	draftRef    func(ctx context.Context) (version, revision int, ok bool, err error)
	// The test email sender (WithMailer) and stand ins for reading the published payload and for counting and
	// logging test emails (tests only).
	mailer           func(ctx context.Context) (Mailer, error)
	publishedPayload func(ctx context.Context) (map[string]any, bool, error)
	emailTestCount   func(ctx context.Context, actorID string, since time.Time) (int64, error)
	emailTestLog     func(ctx context.Context, actor Actor, kind, masked string) error
}

// NewService builds the service. mediaBaseURL is the public address in front of media keys.
func NewService(d auth.DB, mediaBaseURL string, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), mediaBase: strings.TrimRight(mediaBaseURL, "/"), now: now}
}

// WithOutbox sets the dispatcher that sends the store call right after a publish.
func (s *Service) WithOutbox(d *outbox.Dispatcher) *Service {
	s.out = d
	return s
}

func (s *Service) with(q *dbq.Queries) *Service {
	c := *s
	c.q = q
	return &c
}

func (s *Service) inTx(ctx context.Context, fn func(q *dbq.Queries) error) error {
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error { return fn(dbq.New(tx)) })
}

func problem(status int, code, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: message}
}

func fieldProblem(field, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the highlighted fields.", Fields: map[string]string{field: message}}
}

func staleProblem(current int) *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusConflict, Code: "STALE_VERSION", Message: "Someone else changed this. Reload to see their changes.",
		Fields: map[string]string{"current_version": fmt.Sprint(current)},
	}
}

func nothingToPublish() *httpapi.Problem {
	return problem(http.StatusConflict, "NOTHING_TO_PUBLISH", "There are no changes to publish.")
}

func versionNotFound() *httpapi.Problem {
	return problem(http.StatusNotFound, "VERSION_NOT_FOUND", "That version was not found.")
}

func record(ctx context.Context, q *dbq.Queries, actor Actor, action, id string, before, after any) error { //nolint:unparam // same shape as the other audit helpers; home is the only page today
	return audit.Record(ctx, q, audit.Entry{
		ActorID: actor.ID, ActorLabel: actor.Name, Action: action, Entity: audit.EntitySite, EntityID: id, Before: before, After: after,
	})
}

// ---- reading -------------------------------------------------------------------------------------------

// document is a stored row with its payload and editor notes decoded.
type document struct {
	row     dbq.ContentSiteVersion
	payload map[string]any
	meta    map[string]any
}

func decode(row dbq.ContentSiteVersion) (document, error) {
	d := document{row: row, payload: map[string]any{}, meta: map[string]any{}}
	if err := json.Unmarshal(row.Payload, &d.payload); err != nil {
		return d, fmt.Errorf("read site payload: %w", err)
	}
	if len(row.EditorMeta) > 0 {
		if err := json.Unmarshal(row.EditorMeta, &d.meta); err != nil {
			return d, fmt.Errorf("read site notes: %w", err)
		}
	}
	return d, nil
}

func (d document) home() map[string]any {
	h, _ := d.payload["home"].(map[string]any)
	if h == nil {
		h = map[string]any{}
	}
	return h
}

func (d document) heroAsset() string { return str(d.meta["hero_asset_id"]) }

func (d document) focus() Focus {
	m, _ := d.meta["hero_focus"].(map[string]any)
	f := Focus{X: 50, Y: 50}
	if x, ok := m["x"].(float64); ok {
		f.X = int(x)
	}
	if y, ok := m["y"].(float64); ok {
		f.Y = int(y)
	}
	return f
}

// loadDoc reads the draft or the published row, or false when there is none.
func loadDoc(row dbq.ContentSiteVersion, err error) (document, bool, error) {
	if noRows(err) {
		return document{}, false, nil
	}
	if err != nil {
		return document{}, false, err
	}
	d, err := decode(row)
	return d, err == nil, err
}

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func (s *Service) draft(ctx context.Context) (document, bool, error) {
	row, err := s.q.GetSiteDraft(ctx)
	return loadDoc(row, err)
}

func (s *Service) published(ctx context.Context) (document, bool, error) {
	row, err := s.q.GetPublishedSite(ctx)
	return loadDoc(row, err)
}

// flat is the home of a document as flat fields, for the history, the diff and the "same as published" check.
// Alt text is read from the library for a draft (a published row keeps the alt it was published with).
func (s *Service) flat(ctx context.Context, d document) (map[string]any, error) { //nolint:unparam // callers already handle an error for when more sections are read
	h := d.home()
	out := map[string]any{"eyebrow": str(h["eyebrow"]), "headline": str(h["headline"]), "body": str(h["body"])}
	if c, ok := h["cta"].(map[string]any); ok {
		out["cta_label"], out["cta_href"] = str(c["label"]), str(c["href"])
	}
	if id := d.heroAsset(); id != "" {
		out["hero_asset_id"] = id
		alt := ""
		if hero, ok := h["hero"].(map[string]any); ok {
			alt = str(hero["alt"])
		} else if a, err := s.q.SiteHeroAsset(ctx, id); err == nil {
			alt = a.AltText
		}
		f := d.focus()
		out["hero_alt"], out["hero_focus"] = alt, fmt.Sprintf("%d%% %d%%", f.X, f.Y)
	}
	footerFlat(footerOf(d.payload), out)
	announcementFlat(announcementOf(d.payload), out)
	noticeFlat(noticeOf(d.payload), out)
	notifyFlat(notifyOf(d.payload), out)
	checkoutFlat(checkoutOf(d.payload), out)
	navFlat(navOf(d.payload), out)
	brandFlat(brandOf(d.payload), contactOf(d.payload), out)
	fontsFlat(fontsOf(d.payload), out)
	themeFlat(themeOf(d.payload), out)
	emailsFlat(emailsOf(d.payload), out)
	seoFlat(seoOf(d.payload), out)
	modeFlat(modeOf(d.payload), out)
	designFlat(designOf(d.payload), out)
	frameFlat(frameOf(d.payload), out)
	redirectsFlat(redirectsOf(d.payload), out)
	pagesFlat(pagesOf(d.payload), out)
	return out, nil
}

// homeView turns a document into the home the editor shows.
func (s *Service) homeView(ctx context.Context, d document) (Home, error) {
	h := d.home()
	out := Home{Eyebrow: str(h["eyebrow"]), Headline: str(h["headline"]), Body: str(h["body"])}
	if c, ok := h["cta"].(map[string]any); ok {
		out.CTA = &CTA{Label: str(c["label"]), Href: str(c["href"])}
	}
	if id := d.heroAsset(); id != "" {
		a, err := s.q.SiteHeroAsset(ctx, id)
		if err != nil && !noRows(err) {
			return out, err
		}
		if err == nil {
			out.Hero = &Hero{AssetID: id, URL: previewURL(s.mediaBase, a.Variants), Alt: a.AltText, Focus: d.focus()}
		}
	}
	return out, nil
}

// Get reads the site as the editor shows it: the working draft when there is one, else the published home.
func (s *Service) Get(ctx context.Context) (*View, error) {
	draft, hasDraft, err := s.draft(ctx)
	if err != nil {
		return nil, err
	}
	pub, hasPub, err := s.published(ctx)
	if err != nil {
		return nil, err
	}
	v := &View{Home: Home{}, Readiness: []Item{}, Defaults: SiteDefaults}
	shown := document{payload: map[string]any{}, meta: map[string]any{}}
	switch {
	case hasDraft:
		shown = draft
		rev := int(draft.row.Revision)
		v.DraftRevision = &rev
	case hasPub:
		shown = pub
	}
	if hasPub {
		n := int(pub.row.Version)
		v.PublishedVersion, v.PublishedAt = &n, pub.row.PublishedAt
	}
	if v.Home, err = s.homeView(ctx, shown); err != nil {
		return nil, err
	}
	flatShown, err := s.flat(ctx, shown)
	if err != nil {
		return nil, err
	}
	if v.Readiness, err = s.readinessOf(ctx, shown, flatShown); err != nil {
		return nil, err
	}
	v.Footer = footerOf(shown.payload)
	v.Announcement = announcementOf(shown.payload)
	v.Notice = noticeOf(shown.payload)
	v.Notify = notifyOf(shown.payload)
	v.Checkout = checkoutOf(shown.payload)
	v.Nav = navOf(shown.payload)
	v.Brand, v.Contact = brandOf(shown.payload), contactOf(shown.payload)
	v.Fonts = fontsOf(shown.payload)
	v.Theme = themeOf(shown.payload)
	v.Emails, v.EmailKinds = emailsOf(shown.payload), emailKindInfos()
	v.SEO = seoOf(shown.payload)
	v.Mode = modeOf(shown.payload)
	v.Design = designOf(shown.payload)
	v.Frame = frameOf(shown.payload)
	v.Redirects = redirectsOf(shown.payload)
	v.Pages = pagesOf(shown.payload)
	if hasDraft {
		v.HasUnpublished = true
		if hasPub {
			flatPub, err := s.flat(ctx, pub)
			if err != nil {
				return nil, err
			}
			v.HasUnpublished = !sameFlat(flatShown, flatPub)
		}
	}
	if pr, ok := auth.FromContext(ctx); ok {
		v.CanEdit, v.CanPublish = auth.Can(pr.Role, auth.PermContentEdit), auth.Can(pr.Role, auth.PermPublishRun)
	}
	return v, nil
}

// readinessOf is everything the site still needs: the home items and every link in the menu, the footer, the
// texts and the announcement bar that leads nowhere.
func (s *Service) readinessOf(ctx context.Context, d document, flat map[string]any) ([]Item, error) {
	out := readiness(flat)
	f := footerOf(d.payload)
	c := contactOf(d.payload)
	doc := pagesOf(d.payload)
	p := pages{q: s.q, contact: c.hasPage(), officer: c.Grievance.Email != "", slugs: liveSlugs(doc)}
	legacyBody := str(flat["body"])
	if sectionsHome(flat) {
		legacyBody = "" // the old home text is not shown, so its links do not count
	}
	pub, hasPub, err := s.published(ctx)
	if err != nil {
		return nil, err
	}
	var pubDoc *PagesDoc
	if hasPub {
		pd := pagesOf(pub.payload)
		pubDoc = &pd
	}
	out = append(out, contactReadiness(c)...)
	out = append(out, modeReadiness(modeOf(d.payload))...)
	out = append(out, designReadiness(designOf(d.payload))...)
	for _, part := range []func() ([]Item, error){
		func() ([]Item, error) {
			return textLinkReadiness(ctx, p, legacyBody, "the text under the headline", "text")
		},
		func() ([]Item, error) { return textLinkReadiness(ctx, p, f.Note, "the footer note", "footer") },
		func() ([]Item, error) { return footerReadiness(ctx, p, f) },
		func() ([]Item, error) { return announcementReadiness(ctx, p, announcementOf(d.payload)) },
		func() ([]Item, error) { return navReadiness(ctx, p, navOf(d.payload)) },
		func() ([]Item, error) { return redirectsReadiness(ctx, p, redirectsOf(d.payload)) },
		func() ([]Item, error) { return pagesReadiness(ctx, p, doc, pubDoc) },
	} {
		more, err := part()
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

func sameFlat(a, b map[string]any) bool {
	ra, _ := json.Marshal(a)
	rb, _ := json.Marshal(b)
	return string(ra) == string(rb)
}

// ---- the working draft ---------------------------------------------------------------------------------

// checkHome validates what a person typed and returns the home map of the payload and the editor notes.
func checkHome(in HomeInput) (home map[string]any, meta map[string]any, bad map[string]string, p error) {
	bad = map[string]string{}
	home = map[string]any{}
	values := map[string]string{"eyebrow": in.Eyebrow, "headline": in.Headline, "body": in.Body}
	for _, r := range textRules {
		v, ok := catalog.CleanText(values[r.key], r.key == "body")
		switch {
		case !ok:
			bad["home."+r.key] = "Remove the special characters."
		default:
			kind := mdLine
			if r.key == "body" {
				kind = mdText
			}
			if msg := markdownField(v, kind, strings.ToLower(r.label), r.max); msg != "" {
				bad["home."+r.key] = msg
			}
		}
		home[r.key] = v
	}
	home["cta"] = nil
	if in.CTA != nil {
		label, ok := catalog.CleanText(in.CTA.Label, false)
		href := strings.TrimSpace(in.CTA.Href)
		switch {
		case !ok || utf8.RuneCountInString(label) > maxButtonLabel:
			bad["home.cta.label"] = fmt.Sprintf("Keep the button text to %d characters or fewer.", maxButtonLabel)
		case (label == "") != (href == ""):
			p = &httpapi.Problem{
				Status: http.StatusUnprocessableEntity, Code: "CTA_INCOMPLETE", Message: "A button needs both its text and its link.",
				Fields: map[string]string{"home.cta": "Fill in both the button text and the link, or leave both empty."},
			}
		case label != "" && !validLink(href):
			p = &httpapi.Problem{
				Status: http.StatusUnprocessableEntity, Code: "BAD_LINK", Message: "Use a page on this store like /products or an https address.",
				Fields: map[string]string{"home.cta.href": "Use a page on this store like /products or an https address."},
			}
		case label != "":
			home["cta"] = map[string]any{"label": label, "href": href}
		}
	}
	meta = map[string]any{}
	if in.Hero != nil {
		if !auth.IsUUID(in.Hero.AssetID) {
			bad["home.hero.asset_id"] = "Choose a photograph from the library."
		} else {
			f := Focus{X: 50, Y: 50}
			if in.Hero.Focus != nil {
				f = *in.Hero.Focus
			}
			if f.X < 0 || f.X > 100 || f.Y < 0 || f.Y > 100 {
				bad["home.hero.focus"] = "The focus point is a number from 0 to 100 for across and down."
			}
			meta["hero_asset_id"] = strings.ToLower(in.Hero.AssetID)
			meta["hero_focus"] = map[string]any{"x": f.X, "y": f.Y}
		}
	}
	return home, meta, bad, p
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// heroUsage is the media usage row of the site photograph.
func heroUsage(assetID string) media.Usage {
	return media.Usage{AssetID: assetID, Entity: audit.EntitySite, EntityID: siteEntityID, Field: "home_hero", Label: "Site: home hero photograph"}
}

// heroIDs lists the photographs the draft and the published row use right now.
func heroIDs(ctx context.Context, q *dbq.Queries) ([]string, error) {
	var out []string
	for _, get := range []func(context.Context) (dbq.ContentSiteVersion, error){q.GetSiteDraft, q.GetPublishedSite} {
		d, ok, err := loadDoc(get(ctx))
		if err != nil {
			return nil, err
		}
		if ok && d.heroAsset() != "" {
			out = append(out, d.heroAsset())
		}
	}
	return out, nil
}

// syncHero keeps the media usage in step: photographs no draft or published row uses any more are released,
// and the ones in use are recorded (a photograph that is gone or in the trash is refused).
func syncHero(ctx context.Context, q *dbq.Queries, before, after []string) error {
	for _, id := range before {
		if !contains(after, id) {
			if err := media.Unuse(ctx, q, heroUsage(id)); err != nil {
				return err
			}
		}
	}
	for _, id := range after {
		if contains(before, id) {
			continue
		}
		if err := media.Use(ctx, q, heroUsage(id)); err != nil {
			return mediaProblem(err, id)
		}
	}
	return nil
}

func contains(list []string, id string) bool {
	for _, x := range list {
		if x == id {
			return true
		}
	}
	return false
}

func mediaProblem(err error, id string) error {
	if errors.Is(err, media.ErrNotUsable) {
		return &httpapi.Problem{
			Status: http.StatusUnprocessableEntity, Code: "MEDIA_UNUSABLE", Message: "That photograph is not in the library any more.",
			Fields: map[string]string{"home.hero.asset_id": id},
		}
	}
	return err
}

// SaveDraft saves the home text into the working draft, creating it from the published document (or the
// starter) the first time. revision is nil when the person has no draft yet.
func (s *Service) SaveDraft(ctx context.Context, actor Actor, in DraftInput) (*View, error) {
	var home, meta map[string]any
	bad := map[string]string{}
	var perr error
	if in.empty() {
		return nil, problem(http.StatusBadRequest, "VALIDATION", "There is nothing to save.")
	}
	if in.Home != nil {
		var more map[string]string
		home, meta, more, perr = checkHome(*in.Home)
		merge(bad, more)
	}
	parts, more := checkParts(in)
	merge(bad, more)
	if len(bad) > 0 {
		return nil, &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the highlighted fields.", Fields: bad}
	}
	if perr != nil {
		return nil, perr
	}
	if raw, ok := parts["pages"]; ok {
		var err error
		if parts["pages"], err = s.bakedPages(ctx, raw); err != nil {
			return nil, err
		}
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockSiteTable(ctx); err != nil {
			return err
		}
		before, err := heroIDs(ctx, q)
		if err != nil {
			return err
		}
		beforePhotos, err := pagePhotoUses(ctx, q)
		if err != nil {
			return err
		}
		tx := s.with(q)
		draft, has, err := tx.draft(ctx)
		if err != nil {
			return err
		}
		var changed []string
		switch {
		case in.Revision == nil && has:
			return staleProblem(int(draft.row.Revision))
		case in.Revision != nil && !has:
			return staleProblem(0)
		case in.Revision != nil && int32(*in.Revision) != draft.row.Revision: //nolint:gosec // revisions are small
			return staleProblem(int(draft.row.Revision))
		}
		base, err := tx.baseDocument(ctx)
		if err != nil {
			return err
		}
		var oldFlat map[string]any
		if has {
			base = draft.payload
			oldFlat, _ = tx.flat(ctx, draft)
		} else if oldFlat, err = tx.publishedFlat(ctx); err != nil {
			return err
		}
		// A part not sent keeps what is there now, the photograph notes included.
		if home == nil {
			home = document{payload: base}.home()
			if meta, err = tx.currentMeta(ctx, draft, has); err != nil {
				return err
			}
		}
		if err := guardedSwitchesAllowed(actor, base, parts); err != nil {
			return err
		}
		if err := designAllowed(actor, base, parts); err != nil {
			return err
		}
		keepAccent(base, parts)
		payload := withHome(base, home)
		for k, v := range parts {
			if patch, ok := v.(map[string]any); ok && k == "emails" {
				v = mergeEmails(base["emails"], patch) // a kind not in the save keeps what the draft has
			}
			payload[k] = v
		}
		if has {
			err = q.UpdateSiteDraft(ctx, dbq.UpdateSiteDraftParams{Payload: mustJSON(payload), EditorMeta: mustJSON(meta)})
		} else {
			_, err = q.InsertSiteDraft(ctx, dbq.InsertSiteDraftParams{Payload: mustJSON(payload), EditorMeta: mustJSON(meta), CreatedBy: nilIfEmpty(actor.ID)})
		}
		if err != nil {
			return fmt.Errorf("save site draft: %w", err)
		}
		after, err := heroIDs(ctx, q)
		if err != nil {
			return err
		}
		if err := syncHero(ctx, q, before, after); err != nil {
			return err
		}
		if err := syncPagePhotos(ctx, q, beforePhotos); err != nil {
			return err
		}
		newDraft, _, err := tx.draft(ctx)
		if err != nil {
			return err
		}
		newFlat, _ := tx.flat(ctx, newDraft)
		changed = changedFields(oldFlat, newFlat)
		return record(ctx, q, actor, audit.ActionSiteDraftSaved, "home", nil, map[string]any{"fields": changed})
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx)
}

// currentMeta is the editor notes a save keeps when it does not change the home: the draft's, else the
// published row's.
func (s *Service) currentMeta(ctx context.Context, draft document, has bool) (map[string]any, error) {
	if has {
		return draft.meta, nil
	}
	pub, ok, err := s.published(ctx)
	if err != nil || !ok {
		return map[string]any{}, err
	}
	return pub.meta, nil
}

// publishedFlat is the published site as flat fields, or none, so the first draft records what it changed.
func (s *Service) publishedFlat(ctx context.Context) (map[string]any, error) {
	pub, ok, err := s.published(ctx)
	if err != nil || !ok {
		return map[string]any{}, err
	}
	return s.flat(ctx, pub)
}

// baseDocument is the document a new draft starts from: the published one, or the starter.
func (s *Service) baseDocument(ctx context.Context) (map[string]any, error) {
	pub, ok, err := s.published(ctx)
	if err != nil {
		return nil, err
	}
	if ok {
		return pub.payload, nil
	}
	return Starter(), nil
}

// withHome is the document with its home replaced and everything else copied untouched.
func withHome(base map[string]any, home map[string]any) map[string]any {
	out := make(map[string]any, len(base)+1)
	for k, v := range base {
		out[k] = v
	}
	out["home"] = home
	return out
}

func changedFields(a, b map[string]any) []string {
	keys := []string{"eyebrow", "headline", "body", "cta_label", "cta_href", "hero_asset_id", "hero_focus", "footer_note", "footer_social", "footer_columns", "announcement_text", "announcement_href", "announcement_shown", "notice_text", "notice_allow", "notice_day", "notify_button", "notify_line", "notify_done", "nav", "brand_name", "brand_tagline", "contact_email", "contact_phone", "contact_hours", "grievance", "font_heading", "font_body", "theme_greys", "theme_accent", "seo_title", "seo_template", "seo_description", "mode_state", "mode_title", "mode_body", "design", "redirects", "pages_home", "pages_media", "pages_list"}
	keys = append(keys, checkoutKeys...)
	keys = append(keys, frameKeys...)
	keys = append(keys, emailKeys()...)
	keys = append(keys, pageKeys(a, b)...)
	out := []string{}
	for _, k := range keys {
		if fmt.Sprint(a[k]) != fmt.Sprint(b[k]) {
			out = append(out, k)
		}
	}
	return out
}

// merge adds the refusals of one part of the site to the rest.
func merge(bad, more map[string]string) {
	for k, v := range more {
		bad[k] = v
	}
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// DiscardDraft removes the working draft and releases a photograph only it used.
func (s *Service) DiscardDraft(ctx context.Context, actor Actor) error {
	return s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockSiteTable(ctx); err != nil {
			return err
		}
		before, err := heroIDs(ctx, q)
		if err != nil {
			return err
		}
		beforePhotos, err := pagePhotoUses(ctx, q)
		if err != nil {
			return err
		}
		n, err := q.DiscardSiteDraft(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return problem(http.StatusNotFound, "NOT_FOUND", "There is no draft to discard.")
		}
		after, err := heroIDs(ctx, q)
		if err != nil {
			return err
		}
		if err := syncHero(ctx, q, before, after); err != nil {
			return err
		}
		if err := syncPagePhotos(ctx, q, beforePhotos); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionSiteDraftDiscarded, "home", nil, nil)
	})
}
