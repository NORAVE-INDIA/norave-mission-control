package analytics

import (
	"strings"
	"testing"
	"time"
)

var testNames = Names{
	Products:    map[string]string{"ranch-belt": "Ranch Belt"},
	Collections: map[string]string{"belts": "Belts"},
	Pages:       map[string]string{"our-story": "Our story"},
}

func ev(name, path string, props map[string]any) Event {
	return Event{Name: name, Path: path, Props: props}
}

func TestFeedSentences(t *testing.T) {
	jaipur := Who{City: "Jaipur", Source: "instagram"}
	tests := []struct {
		name string
		who  Who
		e    Event
		want string
		ok   bool
	}{
		{"product", jaipur, ev("product_view", "/products/ranch-belt", map[string]any{"slug": "ranch-belt"}), "A visitor from Jaipur, from Instagram, opened Ranch Belt", true},
		{"unknown product falls back to the slug", jaipur, ev("product_view", "", map[string]any{"slug": "new-hat"}), "A visitor from Jaipur, from Instagram, opened new-hat", true},
		{"no city, whatsapp", Who{Source: "WhatsApp"}, ev("page_view", "/", nil), "A visitor, from WhatsApp, opened the home page", true},
		{"direct", Who{Source: "direct"}, ev("page_view", "/", nil), "A visitor, from a typed address, opened the home page", true},
		{"returning", Who{City: "Delhi", Source: "google", Returning: true}, ev("page_view", "/contact", nil), "A returning visitor from Delhi, from Google, opened the contact page", true},
		{"journal", Who{City: "Delhi", Source: "google", Returning: true}, ev("page_view", "/journal", nil), "A returning visitor from Delhi, from Google, opened the Journal", true},
		{"campaign name", Who{Source: "newsletter", Campaign: "Diwali"}, ev("page_view", "/", nil), "A visitor, from Diwali, opened the home page", true},
		{"other source", Who{Source: "example.com"}, ev("page_view", "/", nil), "A visitor, from example.com, opened the home page", true},
		{"collection page", jaipur, ev("page_view", "/collections/belts", nil), "A visitor from Jaipur, from Instagram, opened the Belts collection", true},
		{"content page title", jaipur, ev("page_view", "/pages/our-story", nil), "A visitor from Jaipur, from Instagram, opened Our story", true},
		{"unknown path", jaipur, ev("page_view", "/mystery/page/", nil), "A visitor from Jaipur, from Instagram, opened /mystery/page", true},
		{"collection view", jaipur, ev("collection_view", "", map[string]any{"slug": "belts"}), "A visitor from Jaipur, from Instagram, opened the Belts collection", true},
		{"search many", jaipur, ev("search", "", map[string]any{"q": " belt ", "results": 3.0}), "A visitor from Jaipur, from Instagram, searched “belt”, 3 results", true},
		{"search one", jaipur, ev("search", "", map[string]any{"q": "belt", "results": 1.0}), "A visitor from Jaipur, from Instagram, searched “belt”, 1 result", true},
		{"search none", jaipur, ev("search", "", map[string]any{"q": "hat", "results": 0.0}), "A visitor from Jaipur, from Instagram, searched “hat”, 0 results", true},
		{"filter all three", jaipur, ev("filter", "", map[string]any{"slug": "belts", "size": "M", "colour": "Black", "available": true}), "A visitor from Jaipur, from Instagram, filtered the Belts collection by size M, colour Black and in stock", true},
		{"filter stock", jaipur, ev("filter", "", map[string]any{"slug": "belts", "available": "true"}), "A visitor from Jaipur, from Instagram, filtered the Belts collection by in stock", true},
		{"shop page opened", jaipur, ev("shop_view", "/shop", nil), "A visitor from Jaipur, from Instagram, opened the shop page", true},
		{"women's shop opened", jaipur, ev("shop_view", "/women/shop", nil), "A visitor from Jaipur, from Instagram, opened the women's shop", true},
		{"women's shop page view", jaipur, ev("page_view", "/women/shop", nil), "A visitor from Jaipur, from Instagram, opened the women's shop", true},
		{"women's shop sorted", jaipur, ev("sort", "/women/shop?sort=price_asc", map[string]any{"slug": "shop", "sort": "price_asc"}), "A visitor from Jaipur, from Instagram, sorted the women's shop by price, low to high", true},
		{"women's front page", jaipur, ev("page_view", "/women", nil), "A visitor from Jaipur, from Instagram, opened the women's front page", true},
		{"men's Lookbook", jaipur, ev("page_view", "/lookbook", nil), "A visitor from Jaipur, from Instagram, opened the men's Lookbook", true},
		{"women's Lookbook", jaipur, ev("page_view", "/women/lookbook", nil), "A visitor from Jaipur, from Instagram, opened the women's Lookbook", true},
		{"women's Journal", jaipur, ev("page_view", "/women/journal", nil), "A visitor from Jaipur, from Instagram, opened the women's Journal", true},
		{"sort on the shop page", jaipur, ev("sort", "/shop", map[string]any{"slug": "shop", "sort": "price_asc"}), "A visitor from Jaipur, from Instagram, sorted the shop page by price, low to high", true},
		{"filter price and deals", jaipur, ev("filter", "", map[string]any{"slug": "belts", "min_price": float64(1000), "max_price": float64(3000), "offers": true}), "A visitor from Jaipur, from Instagram, filtered the Belts collection by ₹1,000 to ₹3,000 and deals", true},
		{"filter states and discount", jaipur, ev("filter", "", map[string]any{"slug": "belts", "size": "M", "state": "ready, preorder, odd", "discount": float64(20), "available": true}), "A visitor from Jaipur, from Instagram, filtered the Belts collection by size M, ready to ship, pre-order, at least 20% off and in stock", true},
		{"filter one bound", jaipur, ev("filter", "", map[string]any{"slug": "belts", "max_price": float64(150000)}), "A visitor from Jaipur, from Instagram, filtered the Belts collection by up to ₹1,50,000", true},
		{"filter from nothing", jaipur, ev("filter", "", map[string]any{"slug": "belts", "min_price": float64(0), "discount": float64(0), "max_price": float64(-5)}), "A visitor from Jaipur, from Instagram, filtered the Belts collection", true},
		{"filter deals on search", jaipur, ev("filter", "/search", map[string]any{"slug": "search", "offers": true}), "A visitor from Jaipur, from Instagram, filtered the search results by deals", true},
		{"filter on the shop page", jaipur, ev("filter", "/shop", map[string]any{"slug": "shop", "size": "M"}), "A visitor from Jaipur, from Instagram, filtered the shop page by size M", true},
		{"load more on the shop page", jaipur, ev("load_more", "/shop", map[string]any{"slug": "shop", "shown": 48.0}), "A visitor from Jaipur, from Instagram, loaded more pieces on the shop page, 48 now showing", true},
		{"load more on a collection", jaipur, ev("load_more", "/collections/belts", map[string]any{"slug": "belts", "shown": 24.0}), "A visitor from Jaipur, from Instagram, loaded more pieces on the Belts collection, 24 now showing", true},
		{"category from the tiles", jaipur, ev("tile_open", "/", map[string]any{"slug": "belts"}), "A visitor from Jaipur, from Instagram, opened the Belts collection from the category tiles", true},
		{"shop page view", jaipur, ev("page_view", "/shop", nil), "A visitor from Jaipur, from Instagram, opened the shop page", true},
		{"sort price", jaipur, ev("sort", "", map[string]any{"slug": "belts", "sort": "price_asc"}), "A visitor from Jaipur, from Instagram, sorted the Belts collection by price, low to high", true},
		{"size pick", jaipur, ev("size_pick", "", map[string]any{"slug": "ranch-belt", "size": "34"}), "A visitor from Jaipur, from Instagram, picked size 34 on Ranch Belt", true},
		{"saved piece", jaipur, ev("saved_piece", "", map[string]any{"slug": "ranch-belt"}), "A visitor from Jaipur, from Instagram, saved Ranch Belt", true},
		{"size guide", jaipur, ev("size_guide_open", "", map[string]any{"slug": "ranch-belt"}), "A visitor from Jaipur, from Instagram, opened the size guide on Ranch Belt", true},
		{"swipe", jaipur, ev("photo_swipe", "", map[string]any{"slug": "ranch-belt", "index": 2.0}), "A visitor from Jaipur, from Instagram, looked through the photos of Ranch Belt", true},
		{"look", jaipur, ev("look_open", "", map[string]any{"look": "x", "slug": "ranch-belt"}), "A visitor from Jaipur, from Instagram, opened a lookbook look", true},
		{"rail", jaipur, ev("rail_open", "", map[string]any{"slug": "ranch-belt"}), "A visitor from Jaipur, from Instagram, opened Ranch Belt from the rail", true},
		{"recently viewed", jaipur, ev("recent_open", "", map[string]any{"slug": "ranch-belt"}), "A visitor from Jaipur, from Instagram, opened Ranch Belt from Recently viewed", true},
		{"app steps on a phone", jaipur, ev("app_card", "", map[string]any{"step": "steps", "system": "iphone"}), "A visitor from Jaipur, from Instagram, opened the steps to add the store to their Home Screen", true},
		{"app added on a computer", jaipur, ev("app_card", "", map[string]any{"step": "added", "system": "mac"}), "A visitor from Jaipur, from Instagram, added the store to their computer", true},
		{"app opened", jaipur, ev("app_card", "", map[string]any{"step": "first_open", "system": "iphone"}), "A visitor from Jaipur, from Instagram, opened the store as an app for the first time", true},
		{"wear it with", jaipur, ev("pair_open", "", map[string]any{"slug": "ranch-belt"}), "A visitor from Jaipur, from Instagram, opened Ranch Belt from Wear it with", true},
		{"link out", jaipur, ev("link_out", "", map[string]any{"host": "amazon.in"}), "A visitor from Jaipur, from Instagram, left for amazon.in", true},
		{"list join product", jaipur, ev("list_join", "", map[string]any{"list": "product", "slug": "ranch-belt"}), "A visitor from Jaipur, from Instagram, joined the Ranch Belt list", true},
		{"list join collection", jaipur, ev("list_join", "", map[string]any{"list": "collection", "slug": "belts"}), "A visitor from Jaipur, from Instagram, joined the Belts list", true},
		{"signup on the home page", jaipur, ev("signup", "/", map[string]any{"list": "signup", "slug": "home"}), "A visitor from Jaipur, from Instagram, signed up to hear of every new batch on the home page", true},
		{"signup on a page", jaipur, ev("signup", "/pages/about", map[string]any{"list": "signup", "slug": "about"}), "A visitor from Jaipur, from Instagram, signed up to hear of every new batch on /pages/about", true},
		{"list join unknown", jaipur, ev("list_join", "", map[string]any{"list": "product", "slug": "new-hat"}), "A visitor from Jaipur, from Instagram, joined the new-hat list", true},
		{"notice all", jaipur, ev("notice", "", map[string]any{"choice": "all"}), "A visitor from Jaipur, from Instagram, allowed this device to be remembered", true},
		{"notice day", jaipur, ev("notice", "", map[string]any{"choice": "day"}), "A visitor from Jaipur, from Instagram, chose to be counted today only", true},
		{"notice unknown", jaipur, ev("notice", "", map[string]any{"choice": "?"}), "", false},
		{"page leave hidden", jaipur, ev("page_leave", "/", map[string]any{"ms": 5000.0}), "", false},
		{"bag add", jaipur, ev("bag_add", "", map[string]any{"slug": "ranch-belt", "size": "32", "quantity": 1.0}), "A visitor from Jaipur, from Instagram, added Ranch Belt in size 32 to the bag", true},
		{"bag add two", jaipur, ev("bag_add", "", map[string]any{"slug": "ranch-belt", "size": "32", "quantity": 2.0}), "A visitor from Jaipur, from Instagram, added 2 of Ranch Belt in size 32 to the bag", true},
		{"signed up by code", jaipur, ev("account_signed_up_code", "/sign-in", nil), "A visitor from Jaipur, from Instagram, signed up with an email code", true},
		{"signed in by code", jaipur, ev("account_signed_in_code", "/sign-in", nil), "A visitor from Jaipur, from Instagram, signed in with an email code", true},
		{"signed in by password", jaipur, ev("account_signed_in_password", "/sign-in", nil), "A visitor from Jaipur, from Instagram, signed in with a password", true},
		{"password set", jaipur, ev("account_password_set", "/account", nil), "A visitor from Jaipur, from Instagram, set a password", true},
		{"return asked", jaipur, ev("return_asked", "/orders/NRV-1001", map[string]any{"exchange": false, "pieces": 1}), "A visitor from Jaipur, from Instagram, asked to return a piece", true},
		{"exchange asked", jaipur, ev("return_asked", "/orders/NRV-1001", map[string]any{"exchange": true, "pieces": 1}), "A visitor from Jaipur, from Instagram, asked to exchange a size", true},
		{"review written", jaipur, ev("review_written", "/orders/NRV-1001", map[string]any{"slug": "ranch-belt", "stars": float64(4)}), "A visitor from Jaipur, from Instagram, reviewed Ranch Belt, 4 stars", true},
		{"one star review", jaipur, ev("review_written", "/orders/NRV-1001", map[string]any{"slug": "ranch-belt", "stars": float64(1)}), "A visitor from Jaipur, from Instagram, reviewed Ranch Belt, 1 star", true},
		{"sign in page", jaipur, ev("page_view", "/sign-in?next=%2Faccount", nil), "A visitor from Jaipur, from Instagram, opened the sign in page", true},
		{"account page", jaipur, ev("page_view", "/account", nil), "A visitor from Jaipur, from Instagram, opened their account", true},
		{"welcome page", jaipur, ev("page_view", "/account/welcome?next=%2F", nil), "A visitor from Jaipur, from Instagram, opened the welcome after signing up", true},
		{"account signed up", jaipur, ev("account_signed_up", "/auth/google/callback", nil), "A visitor from Jaipur, from Instagram, signed up with Google", true},
		{"account signed in", jaipur, ev("account_signed_in", "/auth/google/callback", nil), "A visitor from Jaipur, from Instagram, signed in with Google", true},
		{"account signed out", jaipur, ev("account_signed_out", "/account", nil), "A visitor from Jaipur, from Instagram, signed out", true},
		{"account deleted", jaipur, ev("account_deleted", "/account", nil), "A visitor from Jaipur, from Instagram, deleted their account", true},
		{"bag change", jaipur, ev("bag_change", "", map[string]any{"slug": "ranch-belt", "size": "32", "quantity": 3.0}), "A visitor from Jaipur, from Instagram, changed Ranch Belt in size 32 to 3 in the bag", true},
		{"bag remove no size", jaipur, ev("bag_remove", "", map[string]any{"slug": "ranch-belt", "quantity": 1.0}), "A visitor from Jaipur, from Instagram, removed Ranch Belt from the bag", true},
		{"lights off", jaipur, ev("lights", "/shop", map[string]any{"on": false}), "A visitor from Jaipur, from Instagram, switched the festive lights off", true},
		{"lights on again", jaipur, ev("lights", "/shop", map[string]any{"on": true}), "A visitor from Jaipur, from Instagram, switched the festive lights on", true},
		{"midnight seen", jaipur, ev("midnight", "/", map[string]any{"step": "seen"}), "A visitor from Jaipur, from Instagram, saw the store turn to the New Year at midnight", true},
		{"midnight ended early", jaipur, ev("midnight", "/", map[string]any{"step": "skipped"}), "A visitor from Jaipur, from Instagram, ended the midnight moment early", true},
		{"midnight unknown", jaipur, ev("midnight", "/", nil), "", false},
		{"unknown event", jaipur, ev("made_up", "", nil), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := testNames.Feed(tt.who, tt.e)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("got %q, %v; want %q, %v", got, ok, tt.want, tt.ok)
			}
			if strings.ContainsAny(got, "—–") || strings.Contains(got, "--") {
				t.Fatalf("%q has a dash", got)
			}
		})
	}
}

func TestTimelineSentences(t *testing.T) {
	tests := []struct {
		name string
		e    Event
		want string
		ok   bool
	}{
		{"product", ev("product_view", "", map[string]any{"slug": "ranch-belt"}), "Opened Ranch Belt", true},
		{"search", ev("search", "", map[string]any{"q": "belt", "results": 3.0}), "Searched “belt”, 3 results", true},
		{"leave minutes", ev("page_leave", "/products/ranch-belt", map[string]any{"ms": 80000.0, "depth": 75.0}), "Spent 1 min 20 s on Ranch Belt, scrolled 75%", true},
		{"leave seconds", ev("page_leave", "/", map[string]any{"ms": 45000.0, "depth": 100.0}), "Spent 45 s on the home page, scrolled 100%", true},
		{"leave whole minutes", ev("page_leave", "/", map[string]any{"ms": 120000.0}), "Spent 2 min on the home page", true},
		{"leave no details", ev("page_leave", "/", nil), "Left the home page", true},
		{"leave depth over 100", ev("page_leave", "/", map[string]any{"ms": 3000.0, "depth": 140.0}), "Spent 3 s on the home page, scrolled 100%", true},
		{"list join", ev("list_join", "", map[string]any{"list": "product", "slug": "ranch-belt"}), "Joined the Ranch Belt list", true},
		{"bag add", ev("bag_add", "", map[string]any{"slug": "ranch-belt", "size": "32", "quantity": 1.0}), "Added Ranch Belt in size 32 to the bag", true},
		{"checkout step", ev("checkout_open", "/checkout", nil), "", false},
		{"pay start", ev("pay_start", "/checkout", map[string]any{"order": "NRV-1101"}), "Started paying for NRV-1101", true},
		{"pay start no order", ev("pay_start", "/checkout", nil), "Started paying", true},
		{"pay start with a code", ev("pay_start", "/checkout", map[string]any{"order": "NRV-1101", "code": "WELCOME10"}), "Started paying for NRV-1101 with the code WELCOME10", true},
		{"checkout page view", ev("page_view", "/checkout", nil), "Opened the checkout page", true},
		{"checkout page leave", ev("page_leave", "/checkout", map[string]any{"ms": 20000.0}), "Spent 20 s on the checkout page", true},
		{"account signed up", ev("account_signed_up", "/auth/google/callback", nil), "Signed up with Google", true},
		{"account deleted", ev("account_deleted", "/account", nil), "Deleted their account", true},
		{"unknown", ev("made_up", "", nil), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := testNames.Timeline(tt.e)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("got %q, %v; want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestSearchClipsLongWords(t *testing.T) {
	got, _ := testNames.Timeline(ev("search", "", map[string]any{"q": strings.Repeat("a", 100), "results": 0.0}))
	if !strings.Contains(got, strings.Repeat("a", 60)+"...") || strings.Contains(got, strings.Repeat("a", 61)) {
		t.Fatalf("not clipped: %q", got)
	}
}

func TestDedupe(t *testing.T) {
	t0 := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	in := []line{
		{t0, "a", "Opened Ranch Belt"},
		{t0.Add(time.Second), "a", "Opened Ranch Belt"},
		{t0.Add(2 * time.Second), "b", "Opened Ranch Belt"},
		{t0.Add(30 * time.Second), "a", "Opened Ranch Belt"},
	}
	got := dedupe(in)
	if len(got) != 3 {
		t.Fatalf("got %d lines, want 3: %+v", len(got), got)
	}
}

func TestListJoinWithoutAName(t *testing.T) {
	got, ok := testNames.Timeline(ev("list_join", "", map[string]any{"list": "product", "slug": ""}))
	if !ok || got != "Joined a list" {
		t.Errorf("got %q", got)
	}
}
