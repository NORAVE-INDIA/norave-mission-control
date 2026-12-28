package publish

// Kinds of value a field holds, which decide how the screen shows a change. A list may be kept as text with one
// item a line (the menu, the pages); the screen then shows only the lines that came and went.
const (
	KindText   = "text"
	KindNumber = "number"
	KindList   = "list"
	KindImage  = "image"
)

// Field is one line of a version: its name in the snapshot, the plain label people see, its kind and whether a
// restore brings it back. To show a new field in the history, add a line to the table of its entity.
type Field struct {
	Key       string
	Label     string
	Kind      string
	NoRestore bool   // true when a restore leaves it alone
	AltKey    string // image fields: the snapshot key holding the alt text (a text, or a map by asset id)
	NamesKey  string // list fields: the snapshot key holding a map from item id to a plain name; text fields: the key holding the plain name
}

// ProductFields is every content field of a product, in the order the history shows them.
var ProductFields = []Field{
	{Key: "name", Label: "Name", Kind: KindText},
	{Key: "slug", Label: "Web address", Kind: KindText},
	{Key: "description", Label: "Description", Kind: KindText},
	{Key: "image_asset_ids", Label: "Photographs", Kind: KindImage, AltKey: "image_alts"},
	{Key: "lookbook_enabled", Label: "Lookbook shown", Kind: KindText},
	{Key: "sell_state", Label: "How it is sold", Kind: KindText, NamesKey: "sell_state_name"},
	{Key: "made_for", Label: "Made for", Kind: KindText, NamesKey: "made_for_name"},
	// The looks themselves are restored from the "looks" key by the catalog restore, like the photographs.
	{Key: "look_asset_ids", Label: "Lookbook looks", Kind: KindImage, AltKey: "look_alts", NoRestore: true},
	{Key: "look_pieces", Label: "Pieces in the looks", Kind: KindText, NoRestore: true},
	{Key: "sku_prefix", Label: "SKU prefix", Kind: KindText, NoRestore: true},
	{Key: "sub_brand_id", Label: "Sub brand", Kind: KindText, NamesKey: "sub_brand_name"},
	{Key: "uses_size", Label: "Uses sizes", Kind: KindText, NoRestore: true},
	{Key: "uses_colour", Label: "Uses colours", Kind: KindText, NoRestore: true},
	{Key: "seo_title", Label: "Search title", Kind: KindText},
	{Key: "seo_description", Label: "Search description", Kind: KindText},
	{Key: "details", Label: "Details", Kind: KindText, NamesKey: "details_text"},
	{Key: "questions", Label: "Questions", Kind: KindText, NamesKey: "questions_text"},
	{Key: "size_chart_id", Label: "Size chart", Kind: KindText, NamesKey: "size_chart_name"},
	{Key: "fit_note", Label: "Fit note", Kind: KindText},
	{Key: "pairs", Label: "Wear it with", Kind: KindText, NamesKey: "pairs_names"},
	{Key: "hsn_code", Label: "HSN code", Kind: KindText},
	{Key: "gst_rate_percent", Label: "GST rate", Kind: KindNumber},
	{Key: "gst_over_rate_percent", Label: "GST rate above the price limit", Kind: KindNumber},
	{Key: "gst_band_limit_paise", Label: "GST price limit", Kind: KindNumber},
	{Key: "amazon_asin", Label: "Amazon ASIN", Kind: KindText},
	{Key: "country_of_origin", Label: "Country of origin", Kind: KindText},
	{Key: "maker_kind", Label: "Maker type", Kind: KindText},
	{Key: "maker_name", Label: "Maker name", Kind: KindText},
	{Key: "maker_address", Label: "Maker address", Kind: KindText},
	{Key: "net_quantity_count", Label: "Net quantity", Kind: KindNumber},
	{Key: "net_quantity_unit", Label: "Net quantity unit", Kind: KindText},
	{Key: "made_month", Label: "Month made or imported", Kind: KindText},
	{Key: "made_kind", Label: "Made or imported", Kind: KindText},
	{Key: "care_name", Label: "Consumer care name", Kind: KindText},
	{Key: "care_phone", Label: "Consumer care phone", Kind: KindText},
	{Key: "care_email", Label: "Consumer care email", Kind: KindText},
}

// CollectionFields is every content field of a collection.
var CollectionFields = []Field{
	{Key: "name", Label: "Name", Kind: KindText},
	{Key: "slug", Label: "Web address", Kind: KindText},
	{Key: "description", Label: "Description", Kind: KindText},
	{Key: "cover_asset_id", Label: "Cover photograph", Kind: KindImage, AltKey: "cover_alt"},
	{Key: "product_ids", Label: "Products", Kind: KindList, NamesKey: "product_names"},
	{Key: "seo_title", Label: "Search title", Kind: KindText},
	{Key: "seo_description", Label: "Search description", Kind: KindText},
}

// SiteFields is the home text and photograph of the site, flattened. The text of each page is one more key per
// page (pages_text.<page id>), which the site service adds to the table when it compares two sides.
var SiteFields = []Field{
	{Key: "eyebrow", Label: "Eyebrow", Kind: KindText},
	{Key: "headline", Label: "Headline", Kind: KindText},
	{Key: "body", Label: "Body", Kind: KindText},
	{Key: "cta_label", Label: "Button text", Kind: KindText},
	{Key: "cta_href", Label: "Button link", Kind: KindText},
	{Key: "hero_asset_id", Label: "Photograph", Kind: KindImage, AltKey: "hero_alt"},
	{Key: "hero_focus", Label: "Photograph focus point", Kind: KindText},
	{Key: "footer_note", Label: "Footer note", Kind: KindText},
	{Key: "footer_social", Label: "Footer social links", Kind: KindList},
	{Key: "footer_columns", Label: "Footer links", Kind: KindList},
	{Key: "announcement_text", Label: "Announcement", Kind: KindText},
	{Key: "announcement_href", Label: "Announcement link", Kind: KindText},
	{Key: "announcement_shown", Label: "Announcement bar", Kind: KindText},
	{Key: "nav", Label: "Menu", Kind: KindList},
	{Key: "brand_name", Label: "Store name", Kind: KindText},
	{Key: "brand_tagline", Label: "Line under the name", Kind: KindText},
	{Key: "contact_email", Label: "Customer care email", Kind: KindText},
	{Key: "contact_phone", Label: "Customer care phone", Kind: KindText},
	{Key: "contact_hours", Label: "Customer care hours", Kind: KindText},
	{Key: "contact_questions", Label: "Questions on the contact page", Kind: KindText},
	{Key: "font_heading", Label: "Heading font", Kind: KindText},
	{Key: "font_body", Label: "Body font", Kind: KindText},
	{Key: "theme_greys", Label: "Greys", Kind: KindText},
	{Key: "theme_accent", Label: "Highlight in the new store", Kind: KindText},
	{Key: "design", Label: "Store design", Kind: KindText},
	{Key: "frame_dock_home", Label: "New store, Home button", Kind: KindText},
	{Key: "frame_dock_offers", Label: "New store, Deals button", Kind: KindText},
	{Key: "frame_dock_bag", Label: "New store, Bag button", Kind: KindText},
	{Key: "frame_search_label", Label: "New store, Search button", Kind: KindText},
	{Key: "frame_search_placeholder", Label: "New store, search bar words", Kind: KindText},
	{Key: "frame_promise_1", Label: "New store, first promise", Kind: KindText},
	{Key: "frame_promise_2", Label: "New store, second promise", Kind: KindText},
	{Key: "frame_promise_3", Label: "New store, third promise", Kind: KindText},
	{Key: "frame_promise_4", Label: "New store, fourth promise", Kind: KindText},
	{Key: "frame_code_arrived", Label: "New store, words after a code a link brought", Kind: KindText},
	{Key: "frame_stock_low", Label: "Piece note, few left", Kind: KindText},
	{Key: "frame_stock_left", Label: "Piece note, how many left", Kind: KindText},
	{Key: "frame_offer_ends", Label: "Piece note, when an offer ends", Kind: KindText},
	{Key: "frame_delivery_1", Label: "New store, delivery and returns line 1", Kind: KindText},
	{Key: "frame_delivery_2", Label: "New store, delivery and returns line 2", Kind: KindText},
	{Key: "frame_delivery_3", Label: "New store, delivery and returns line 3", Kind: KindText},
	{Key: "frame_delivery_4", Label: "New store, delivery and returns line 4", Kind: KindText},
	{Key: "frame_delivery_read", Label: "New store, delivery and returns link words", Kind: KindText},
	{Key: "frame_preorder_promise", Label: "Pre-order promise line", Kind: KindText},
	{Key: "frame_journal_intro", Label: "Journal, line under its title", Kind: KindText},
	{Key: "frame_search_names", Label: "Search, other names shoppers use", Kind: KindText},
	{Key: "app_shown", Label: "Home Screen app card", Kind: KindText},
	{Key: "app_title", Label: "Home Screen app, title", Kind: KindText},
	{Key: "app_line_phone", Label: "Home Screen app, line on a phone", Kind: KindText},
	{Key: "app_line_computer", Label: "Home Screen app, line on a computer", Kind: KindText},
	{Key: "app_show", Label: "Home Screen app, Show me how button", Kind: KindText},
	{Key: "app_add", Label: "Home Screen app, Add button", Kind: KindText},
	{Key: "app_later", Label: "Home Screen app, Not now button", Kind: KindText},
	{Key: "app_added", Label: "Home Screen app, I have added it button", Kind: KindText},
	{Key: "app_close", Label: "Home Screen app, Close button", Kind: KindText},
	{Key: "app_link_phone", Label: "Home Screen app, footer link on a phone", Kind: KindText},
	{Key: "app_link_computer", Label: "Home Screen app, footer link on a computer", Kind: KindText},
	{Key: "app_steps_phone", Label: "Home Screen app, title of the steps on a phone", Kind: KindText},
	{Key: "app_recall_menu", Label: "Home Screen app, steps in one line, from the menu", Kind: KindText},
	{Key: "app_recall_share", Label: "Home Screen app, steps in one line, from Share", Kind: KindText},
	{Key: "app_menu_27", Label: "Home Screen app, menu step, iOS 27", Kind: KindText},
	{Key: "app_menu_26", Label: "Home Screen app, menu step, iOS 26", Kind: KindText},
	{Key: "app_menu_tip", Label: "Home Screen app, tip under the menu step", Kind: KindText},
	{Key: "app_share", Label: "Home Screen app, Share step", Kind: KindText},
	{Key: "app_more", Label: "Home Screen app, View More step", Kind: KindText},
	{Key: "app_add_row", Label: "Home Screen app, Add to Home Screen step", Kind: KindText},
	{Key: "app_web_app", Label: "Home Screen app, Open as Web App step", Kind: KindText},
	{Key: "app_confirm", Label: "Home Screen app, last step", Kind: KindText},
	{Key: "app_help_missing", Label: "Home Screen app, help when it is not in the list", Kind: KindText},
	{Key: "app_help_safari", Label: "Home Screen app, help when it cannot be found", Kind: KindText},
	{Key: "app_steps_computer", Label: "Home Screen app, title of the steps on a computer", Kind: KindText},
	{Key: "app_other_browser", Label: "Home Screen app, step in another iPhone browser", Kind: KindText},
	{Key: "app_in_app", Label: "Home Screen app, step inside another app", Kind: KindText},
	{Key: "app_open_safari", Label: "Home Screen app, step to open Safari", Kind: KindText},
	{Key: "app_android", Label: "Home Screen app, steps on Android", Kind: KindText},
	{Key: "app_samsung", Label: "Home Screen app, steps on a Samsung browser", Kind: KindText},
	{Key: "app_mac", Label: "Home Screen app, steps in Safari on a Mac", Kind: KindText},
	{Key: "app_computer", Label: "Home Screen app, steps in a computer browser", Kind: KindText},
	{Key: "app_trademark", Label: "Home Screen app, trademark line", Kind: KindText},
	{Key: "app_signin_line", Label: "Home Screen app, sign in line inside the app", Kind: KindText},
	{Key: "app_signin_button", Label: "Home Screen app, sign in button inside the app", Kind: KindText},
	{Key: "women_state", Label: "Women's side", Kind: KindText},
	{Key: "women_wall", Label: "Women's side, colours", Kind: KindText},
	{Key: "women_nav", Label: "Women's side, menu", Kind: KindList},
	{Key: "women_title", Label: "Women's side, search title", Kind: KindText},
	{Key: "women_description", Label: "Women's side, search description", Kind: KindText},
	{Key: "season_look", Label: "Season, look", Kind: KindText},
	{Key: "season_christmas_dates", Label: "Season, Christmas dates", Kind: KindText},
	{Key: "season_new_year_dates", Label: "Season, New Year dates", Kind: KindText},
	{Key: "season_strength", Label: "Season, strength", Kind: KindText},
	{Key: "season_where", Label: "Season, where the lights show", Kind: KindText},
	{Key: "season_ledge", Label: "Season, piece in the window", Kind: KindText},
	{Key: "season_midnight", Label: "Season, midnight moment", Kind: KindText},
	{Key: "season_evening", Label: "Season, evening theme", Kind: KindText},
	{Key: "season_women", Label: "Season, on the women's side", Kind: KindText},
	{Key: "season_christmas_headline", Label: "Christmas headline", Kind: KindText},
	{Key: "season_christmas_line", Label: "Christmas line", Kind: KindText},
	{Key: "season_christmas_button", Label: "Christmas button", Kind: KindText},
	{Key: "season_christmas_closing", Label: "Christmas closing line", Kind: KindText},
	{Key: "season_christmas_ribbon", Label: "Christmas ribbon words", Kind: KindText},
	{Key: "season_new_year_headline", Label: "New Year headline", Kind: KindText},
	{Key: "season_new_year_line", Label: "New Year line", Kind: KindText},
	{Key: "season_new_year_button", Label: "New Year button", Kind: KindText},
	{Key: "season_new_year_closing", Label: "New Year closing line", Kind: KindText},
	{Key: "season_new_year_ribbon", Label: "New Year ribbon words", Kind: KindText},
	{Key: "season_women_christmas_headline", Label: "Christmas headline, women's side", Kind: KindText},
	{Key: "season_women_christmas_line", Label: "Christmas line, women's side", Kind: KindText},
	{Key: "season_women_christmas_button", Label: "Christmas button, women's side", Kind: KindText},
	{Key: "season_women_christmas_closing", Label: "Christmas closing line, women's side", Kind: KindText},
	{Key: "season_women_christmas_ribbon", Label: "Christmas ribbon words, women's side", Kind: KindText},
	{Key: "season_women_new_year_headline", Label: "New Year headline, women's side", Kind: KindText},
	{Key: "season_women_new_year_line", Label: "New Year line, women's side", Kind: KindText},
	{Key: "season_women_new_year_button", Label: "New Year button, women's side", Kind: KindText},
	{Key: "season_women_new_year_closing", Label: "New Year closing line, women's side", Kind: KindText},
	{Key: "season_women_new_year_ribbon", Label: "New Year ribbon words, women's side", Kind: KindText},
	{Key: "checkout_lede", Label: "Checkout, line under the title", Kind: KindText},
	{Key: "checkout_note1_title", Label: "Checkout, reassurance 1 title", Kind: KindText},
	{Key: "checkout_note1_line", Label: "Checkout, reassurance 1 line", Kind: KindText},
	{Key: "checkout_note2_title", Label: "Checkout, reassurance 2 title", Kind: KindText},
	{Key: "checkout_note2_line", Label: "Checkout, reassurance 2 line", Kind: KindText},
	{Key: "checkout_note3_title", Label: "Checkout, reassurance 3 title", Kind: KindText},
	{Key: "checkout_note3_line", Label: "Checkout, reassurance 3 line", Kind: KindText},
	{Key: "checkout_pay_line", Label: "Checkout, line under Pay", Kind: KindText},
	{Key: "checkout_gift_line", Label: "Checkout, line under This is a gift", Kind: KindText},
	{Key: "checkout_closing", Label: "Checkout, closing line", Kind: KindText},
	{Key: "seo_title", Label: "Title in search results", Kind: KindText},
	{Key: "seo_template", Label: "Page title pattern", Kind: KindText},
	{Key: "seo_description", Label: "Description in search results", Kind: KindText},
	{Key: "mode_state", Label: "Store mode", Kind: KindText},
	{Key: "mode_title", Label: "Closed page headline", Kind: KindText},
	{Key: "mode_body", Label: "Closed page message", Kind: KindText},
	{Key: "redirects", Label: "Redirects", Kind: KindList},
	{Key: "pages_home", Label: "Home page sections", Kind: KindList},
	{Key: "pages_women", Label: "Women's front page sections", Kind: KindList},
	{Key: "pages_media", Label: "Page photographs", Kind: KindList},
	{Key: "pages_list", Label: "Pages", Kind: KindList},
}

// FieldKeys lists the keys of a table, for building and checking snapshots.
func FieldKeys(fields []Field) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Key)
	}
	return out
}
