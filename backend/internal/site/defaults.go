package site

import "github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"

// The default words of Site content (Phase D, step Dc), sent with GET /site so the editor's Restore default can put
// them back after asking. Each passes its card's own check and the house rules (TestDefaultsPass). Checkout, Notify me
// and the visit counting notice are the words the store already shows when a box is empty (the store's
// lib/checkout-words.ts and its notify and notice fallbacks): change them in both places together. Of Contact only the
// questions have one (the store's lib/contact-questions.ts); the rest of it and Redirects are facts. Emails keep their
// own defaults (emails.go).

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

// ContactWords is the contact page's questions; the email, phone and hours are facts.
type ContactWords struct {
	Questions []catalog.Question `json:"questions"`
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
	Contact      ContactWords         `json:"contact"`
	App          App                  `json:"app"`
	Season       SeasonWordSet        `json:"season"` // the words of the Christmas and New Year looks
	SeasonWomen  SeasonWordSet        `json:"season_women"`
	Women        WomenWords           `json:"women"` // her menu and her words in search results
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

		SizeButton: "Tell me when it is back",
		SizeLine:   "We use this only to tell you when it is back. Nothing else, and we remove it whenever you ask. You must be 18 or older. [How we keep your details](/pages/privacy).",
		SizeDone:   "You are on the list. We will tell you when it is back.",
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
		Promise1: "Free delivery on every order", Promise2: "One free size exchange", Promise3: "Full refund until it leaves us", Promise4: "A gift? Add your note at checkout",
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
	// Each answer says what the store does today: the promises under a piece, the shipping and refunds pages, and Help on an order.
	Contact: ContactWords{Questions: []catalog.Question{
		{Question: "When will my order reach me?", Answer: "Enter your pincode on a piece and it shows when it will reach you. Once your parcel leaves us, every step shows on your order."},
		{Question: "How does a pre-order work?", Answer: "You pay in full and your piece is made in a numbered batch. The day it leaves us is on the piece before you pay. If the batch is not made, every rupee comes back to you."},
		{Question: "What if the size is not right?", Answer: "Your first size exchange is free. Ask within 7 days of delivery, from your order, and we collect the piece from your door."},
		{Question: "Can I cancel my order?", Answer: "Yes, until it leaves us, and you get the full amount back the way you paid. Open your order and choose Cancel this order."},
		{Question: "Do you charge for delivery?", Answer: "No. Delivery is free on every order."},
		{Question: "Can I send it as a gift?", Answer: "Yes. At the last step, choose This is a gift and write your note. We print it on a card and leave every price out of the parcel."},
	}},
	App:         defaultApp(),
	Season:      seasonWords,
	SeasonWomen: seasonWordsWomen,
	Women:       womenWords,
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
