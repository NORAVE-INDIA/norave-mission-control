// Package site edits and publishes the home text and photograph of the store. The document is
// content.site_versions: one working draft at most, one published row, older ones archived. S5b edits only
// payload.home, S6f adds payload.footer, payload.announcement, payload.nav, payload.brand, payload.contact, payload.fonts, payload.theme, payload.emails, payload.seo, payload.mode, payload.redirects and payload.pages; every other
// key is copied untouched.
package site

import "time"

// Focus is the point of the photograph that stays in frame, in percent.
type Focus struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// CTA is the button under the text.
type CTA struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

// Hero is the photograph as the editor sees it.
type Hero struct {
	AssetID string `json:"asset_id"`
	URL     string `json:"url"`
	Alt     string `json:"alt"`
	Focus   Focus  `json:"focus"`
}

// Home is the home text as the editor sees it.
type Home struct {
	Eyebrow  string `json:"eyebrow"`
	Headline string `json:"headline"`
	Body     string `json:"body"`
	CTA      *CTA   `json:"cta"`
	Hero     *Hero  `json:"hero"`
}

// Item is something the site still needs before it can be published.
type Item struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Section string `json:"section"`
	Level   string `json:"level"`
}

// View is the answer of GET /site: the working draft when there is one, else the published home.
type View struct {
	Home             Home            `json:"home"`
	Footer           Footer          `json:"footer"`
	Announcement     Announcement    `json:"announcement"`
	Notice           Notice          `json:"notice"`
	Notify           Notify          `json:"notify"`
	Checkout         Checkout        `json:"checkout"`
	Nav              []FooterLink    `json:"nav"`
	Brand            Brand           `json:"brand"`
	Contact          Contact         `json:"contact"`
	Fonts            Fonts           `json:"fonts"`
	Theme            Theme           `json:"theme"`
	Emails           Emails          `json:"emails"`
	EmailKinds       []EmailKindInfo `json:"email_kinds"`
	SEO              SEO             `json:"seo"`
	Mode             Mode            `json:"mode"`
	Design           string          `json:"design"`
	Frame            Frame           `json:"frame"`
	App              App             `json:"app"`
	Season           Season          `json:"season"`
	Women            Women           `json:"women"`
	WomenPieces      int             `json:"women_pieces"` // on the store for women or everyone
	Redirects        []Redirect      `json:"redirects"`
	Pages            PagesDoc        `json:"pages"`
	DraftRevision    *int            `json:"draft_revision"`
	PublishedVersion *int            `json:"published_version"`
	PublishedAt      *time.Time      `json:"published_at"`
	HasUnpublished   bool            `json:"has_unpublished_changes"`
	Readiness        []Item          `json:"readiness"`
	Defaults         Defaults        `json:"defaults"`
	CanEdit          bool            `json:"can_edit"`
	CanPublish       bool            `json:"can_publish"`
}

// DraftInput is the body of PUT /site/draft. Revision is nil when no draft exists yet. A part left out (nil)
// keeps what the draft or the published site has.
type DraftInput struct {
	Revision     *int                      `json:"revision"`
	Home         *HomeInput                `json:"home"`
	Footer       *Footer                   `json:"footer"`
	Announcement *Announcement             `json:"announcement"`
	Notice       *Notice                   `json:"notice"`
	Notify       *Notify                   `json:"notify"`
	Checkout     *Checkout                 `json:"checkout"`
	Nav          *[]FooterLink             `json:"nav"`
	Brand        *Brand                    `json:"brand"`
	Contact      *Contact                  `json:"contact"`
	Fonts        *Fonts                    `json:"fonts"`
	Theme        *Theme                    `json:"theme"`
	Emails       *map[string]EmailTemplate `json:"emails"`
	SEO          *SEO                      `json:"seo"`
	Mode         *Mode                     `json:"mode"`
	Design       *string                   `json:"design"`
	Frame        *Frame                    `json:"frame"`
	App          *App                      `json:"app"`
	Season       *Season                   `json:"season"`
	Women        *Women                    `json:"women"`
	Redirects    *[]Redirect               `json:"redirects"`
	Pages        *PagesDoc                 `json:"pages"`
}

// HomeInput is the home text a person typed.
type HomeInput struct {
	Eyebrow  string     `json:"eyebrow"`
	Headline string     `json:"headline"`
	Body     string     `json:"body"`
	CTA      *CTA       `json:"cta"`
	Hero     *HeroInput `json:"hero"`
}

// HeroInput is the photograph a person chose. Focus defaults to the middle.
type HeroInput struct {
	AssetID string `json:"asset_id"`
	Focus   *Focus `json:"focus"`
}

// PublishInput is the body of POST /site/publish.
type PublishInput struct {
	Revision   int    `json:"revision"`
	Note       string `json:"note"`
	RequestKey string `json:"-"`
}

// Skipped is something a restore could not bring back.
type Skipped struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// RestoreResult is the answer of a restore.
type RestoreResult struct {
	Site    *View     `json:"site"`
	Skipped []Skipped `json:"skipped"`
}

// VersionItem is one line of the history.
type VersionItem struct {
	Version         int        `json:"version"`
	Action          string     `json:"action"`
	CreatedAt       *time.Time `json:"created_at"`
	Status          string     `json:"status"`
	Note            string     `json:"note"`
	PublishedByName string     `json:"published_by_name"`
	PublishedAt     *time.Time `json:"published_at"`
	RestoredFrom    *int       `json:"restored_from"`
	IsLive          bool       `json:"is_live"`
}
