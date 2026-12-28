package site

// Pages (S6f page builder): the home page and any number of content pages, each a list of sections, edited in
// Mission Control and published inside the site document under payload.pages. A page is /pages/<slug> on the
// store. The contact page stays its own fixed route.

// Limits of the pages. To change one, change its line.
const (
	maxPages        = 30
	maxSections     = 20
	maxPageTitle    = 80
	maxPageSEOTitle = 70
	maxPageSEODesc  = 160
	minSlug         = 2
	maxSlug         = 60
	maxProductSlug  = 80
	maxEyebrow      = 40
	maxHeadline     = 120
	maxHeroBody     = 600
	maxSectionHead  = 120
	maxTextBody     = 2000
	maxDocBody      = 30000
	maxCaption      = 200
	maxAlt          = 200
	maxLookbookHead = 80
	maxNameOnPage   = 80
	maxPersonRole   = 60
	maxPersonWords  = 600
	// maxShowCount is the most pieces a products section may show on a page; the rest are on the shop page.
	maxShowCount = 24
	// maxSignupWords is the line under a signup section's heading, on how the details are used.
	maxSignupWords = 400
	// maxOffersBox is the words beside a signup's offers box (the store keeps the same limit).
	maxOffersBox = 120
	// maxExcerpt is the few words under a story on the Journal, in letters.
	maxExcerpt = 200
)

// reservedSlugs are store addresses a page may not take. shipping-policy is allowed.
var reservedSlugs = map[string]bool{
	"contact": true, "products": true, "collections": true, "track": true, "cart": true, "checkout": true,
	"account": true, "search": true, "api": true, "media": true, "preview": true, "admin": true, "home": true, "pages": true, "journal": true, "women": true, "men": true, "shop": true,
}

// Section types. A type that is not here is refused.
const (
	typeHero     = "hero"
	typeBand     = "band"
	typeFeatured = "featured"
	typeProducts = "products"
	typeTrending = "trending"
	typePhoto    = "photo"
	typeText     = "text"
	typeLookbook = "lookbook"
	typeDocument = "document"
	typePerson   = "person"
	// typeTiles is a tile per category on the store, with its cover; the categories are set up under Collections.
	typeTiles = "tiles"
	// typeSignup is the Notify me form for every new batch, not tied to one product or collection.
	typeSignup = "signup"
	// typeDoor is the way from the front page to the women's side. The store leaves it out until her side is open.
	typeDoor = "door"
	// typeJournal shows the newest stories on the women's front page.
	typeJournal = "journal"
)

// hasPhoto says whether a section carries a photograph from the library: a photo section, a person's portrait and the
// door to the women's side.
// Saving, publishing, the library's in use warning and a restore all go through it.
func hasPhoto(s Section) bool {
	return s.Type == typePhoto || s.Type == typePerson || s.Type == typeDoor
}

// Section is one block of a page. Which fields it uses depends on its type, and the checker of the type drops the
// rest. Image is the public address of the photograph: Mission Control fills it in when it saves and publishes, so
// whatever a person sends is ignored. Fields left empty are left out of the stored document.
type Section struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Hidden      bool   `json:"hidden"`
	Eyebrow     string `json:"eyebrow,omitempty"`
	Headline    string `json:"headline,omitempty"`
	Heading     string `json:"heading,omitempty"`
	Body        string `json:"body,omitempty"`
	CTA         *CTA   `json:"cta,omitempty"`
	Hat         bool   `json:"hat,omitempty"`
	ProductSlug string `json:"product_slug,omitempty"`
	AssetID     string `json:"asset_id,omitempty"`
	Image       string `json:"image,omitempty"`
	Alt         string `json:"alt,omitempty"`
	Focus       *Focus `json:"focus,omitempty"`
	Caption     string `json:"caption,omitempty"`
	Align       string `json:"align,omitempty"`
	// Layout is how a products section shows its products: grid (the default) or list.
	Layout string `json:"layout,omitempty"`
	// Count is how many pieces a products section shows (1 to 24); 0 leaves it to the store, which shows 8.
	Count int `json:"count,omitempty"`
	// ViewAll is the words of the link to the shop page under a products section; empty leaves it to the store.
	ViewAll string `json:"view_all,omitempty"`
	// ButtonLabel is the words of the button of a featured, signup or door section; empty leaves it to the store.
	ButtonLabel string `json:"button_label,omitempty"`
	// Offers asks for offers too on a signup section: the store shows a box the shopper ticks (step 15g). OffersLabel
	// is the box's words; empty leaves the store's.
	Offers      bool   `json:"offers,omitempty"`
	OffersLabel string `json:"offers_label,omitempty"`
	// Updated is the day a document section was last changed (YYYY-MM-DD), shown as "Last updated".
	Updated string `json:"updated,omitempty"`
}

// PageSEO is how a page shows in search results.
type PageSEO struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Page is a content page on the store at /pages/<slug>.
type Page struct {
	ID       string    `json:"id"`
	Slug     string    `json:"slug"`
	Title    string    `json:"title"`
	Hidden   bool      `json:"hidden"`
	SEO      PageSEO   `json:"seo"`
	Sections []Section `json:"sections"`
	// Story makes the page a Journal story too; nil for a page that never was one.
	Story *Story `json:"story,omitempty"`
}

// HomePage is the sections of the home page. No sections means the store shows the older home text.
type HomePage struct {
	Sections []Section `json:"sections"`
}

// PagesDoc is the whole pages document, saved and read as one piece under the same revision lock as the rest of
// the site.
type PagesDoc struct {
	Home HomePage `json:"home"`
	// Women is the front page of the women's side (/women).
	Women HomePage `json:"women"`
	List  []Page   `json:"list"`
}

// emptyPages is a document with nothing in it (lists are never null).
func emptyPages() PagesDoc {
	return PagesDoc{Home: HomePage{Sections: []Section{}}, Women: HomePage{Sections: []Section{}}, List: []Page{}}
}
