package site

// The default words of Site content (Phase D, step Dc), sent with GET /site so the editor's Restore default can put
// them back after asking. Each passes its card's own check and the house rules (TestDefaultsPass). Checkout, Notify me
// and the visit counting notice are the words the store already shows when a box is empty (the store's
// lib/checkout-words.ts and its notify and notice fallbacks): change them in both places together. Contact and
// Redirects are facts, so they have none; emails keep their own defaults (emails.go).

// HomeWords is the home page's words with a default; the photograph and the button's link are chosen, not defaulted.
type HomeWords struct {
	Eyebrow  string `json:"eyebrow"`
	Headline string `json:"headline"`
	Body     string `json:"body"`
}

// FooterWords is the footer's line with a default; its links are facts.
type FooterWords struct {
	Note string `json:"note"`
}

// SEOWords is the search result defaults' words; the two switches are choices, not words.
type SEOWords struct {
	Title         string `json:"title"`
	TitleTemplate string `json:"title_template"`
	Description   string `json:"description"`
}

// ModeWords is the closed page's headline and message for one store mode.
type ModeWords struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// Defaults is every Site content default, by card.
type Defaults struct {
	// Mode is the closed page's words by mode (opening soon, back shortly), Phase D, Dd.
	Mode         map[string]ModeWords `json:"mode"`
	Brand        Brand                `json:"brand"`
	Announcement string               `json:"announcement"`
	Notice       Notice               `json:"notice"`
	Notify       Notify               `json:"notify"`
	Checkout     Checkout             `json:"checkout"`
	Frame        Frame                `json:"frame"`
	App          App                  `json:"app"`
	Season       SeasonWordSet        `json:"season"` // the words of the Christmas and New Year looks
	Home         HomeWords            `json:"home"`
	Footer       FooterWords          `json:"footer"`
	SEO          SEOWords             `json:"seo"`
}

// SiteDefaults are the words Restore default puts back.
var SiteDefaults = Defaults{
	Mode: map[string]ModeWords{
		modeComingSoon:  {Title: "Something is being made.", Body: "Cowboy hats, leather belts, boots and wallets, made in small numbered batches. The store opens soon."},
		modeMaintenance: {Title: "Back shortly.", Body: "We are making a few quiet changes to the store. Please return in a little while."},
	},
	Brand:        Brand{Name: "NORAVÉ", Tagline: "ESTD 2026"},
	Announcement: "Made in small batches. Each piece is numbered.",
	Notice: Notice{
		Text:  "We count visits to make this store better. Allow us to remember this device, or count today only.",
		Allow: "Allow",
		Day:   "Only today",
	},
	Notify: Notify{
		Button: "Tell me when it opens",
		Line:   "We use this only to tell you when it opens. Nothing else, and we remove it whenever you ask. You must be 18 or older. [How we keep your details](/pages/privacy).",
		Done:   "You are on the list. We will tell you when it opens.",
	},
	Checkout: Checkout{
		Lede:       "Three short steps, then your pieces are reserved in your name.",
		Note1Title: "Paid in full, safely",
		Note1Line:  "Your card details never touch our site.",
		Note2Title: "Complimentary delivery",
		Note2Line:  "Packed by hand and sent to your door. [How delivery works](/pages/shipping)",
		Note3Title: "Full refund",
		Note3Line:  "Cancel any time until your order leaves us. [How refunds work](/pages/refunds)",
		PayLine:    "UPI, cards and netbanking, secured by Razorpay.",
		GiftLine:   "We leave every price out of the parcel and print your note on a NORAVÉ card.",
		Closing:    "Made in small batches. Each piece is numbered.",
	},
	// The new store's frame words (Phase 19c): the store's src/lib/frame-words.ts.
	Frame: Frame{DockHome: "Home", DockOffers: "Deals", DockBag: "Bag", SearchLabel: "Search", SearchPlaceholder: "Search the store",
		Promise1: "Free delivery on every order", Promise2: "One free size exchange", Promise3: "Full refund until it leaves us",
		CodeArrived: "is with you, and comes off at checkout",
		StockLow:    "Only a few left", StockLeft: "Only {count} left", OfferEnds: "Offer ends {date}",
		// The product page's Delivery and returns tab (19f2), from the shipping and refunds pages.
		Delivery1: "Packed by hand, sent with care", Delivery2: "Pre-orders leave on the date shown",
		Delivery3: "Tracked to your door, step by step", Delivery4: "Refunds return the way you paid", DeliveryRead: "Read in full",
		// The pre-order promise (U6): pre-orders are paid in full, and calling a batch off refunds every order first.
		PreorderPromise: "Paid in full today. If the batch is not made, every rupee comes back to you.",
		JournalIntro:    "How to choose, wear and care for western pieces, and the stories behind them.",
		// The store's own list (backend internal/understand/spell.go), used while this is blank.
		SearchNames: "boot: shoes, footwear, joota, joote, jutti; hat: topi, cap, fedora; belt: patta, peti, waistband; wallet: purse, batua, billfold, cardholder; phone: mobile, smartphone, handset"},
	App:    defaultApp(),
	Season: seasonWords,
	Home: HomeWords{
		Eyebrow:  "ESTD 2026",
		Headline: "Western wear, quietly made.",
		Body:     "Cowboy hats, leather belts, boots and wallets, made in small numbered batches and finished by hand.",
	},
	Footer: FooterWords{Note: "Western wear, made slowly and finished by hand."},
	SEO: SEOWords{
		Title:         "NORAVÉ",
		TitleTemplate: "%s | NORAVÉ",
		Description:   "Cowboy hats, leather belts, boots and wallets, made in small numbered batches and finished by hand.",
	},
}
