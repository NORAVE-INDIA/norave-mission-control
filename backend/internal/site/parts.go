package site

// The parts of the site a save can carry besides the home text. To add a part: its field in DraftInput, a line in
// empty, a line in checkParts, its lines in fill and partsFlat (view.go), and its key in restoredPayload (publish.go) and
// changedFields (service.go).

// empty says whether a save carries nothing at all.
func (in DraftInput) empty() bool {
	return in.Home == nil && in.Footer == nil && in.Announcement == nil && in.Notice == nil && in.Notify == nil && in.Checkout == nil && in.Nav == nil && in.Brand == nil &&
		in.Contact == nil && in.Fonts == nil && in.SEO == nil && in.Mode == nil && in.Redirects == nil && in.Pages == nil && in.Theme == nil && in.Emails == nil &&
		in.Design == nil && in.Frame == nil && in.App == nil && in.Season == nil && in.Women == nil
}

// checkParts validates every part sent with a save, except the home text, and returns each as the payload stores
// it under its payload key, with all refusals together. A part left out is not in the map, so the draft keeps it.
func checkParts(in DraftInput) (map[string]any, map[string]string) {
	parts := map[string]any{}
	bad := map[string]string{}
	add := func(key string, v any, more map[string]string) {
		parts[key] = v
		merge(bad, more)
	}
	if in.Footer != nil {
		v, more := checkFooter(*in.Footer)
		add("footer", v, more)
	}
	if in.Announcement != nil {
		v, more := checkAnnouncement(*in.Announcement)
		add("announcement", v, more) // nil when the bar has no words: the store then shows none
	}
	if in.Notice != nil {
		v, more := checkNotice(*in.Notice)
		add("notice", v, more) // nil when nothing is written: the store then uses its own words
	}
	if in.Notify != nil {
		v, more := checkNotify(*in.Notify)
		add("notify", v, more) // nil when nothing is written: the store then uses its own words
	}
	if in.Checkout != nil {
		v, more := checkCheckout(*in.Checkout)
		add("checkout", v, more) // nil when nothing is written: the store then uses its own words
	}
	if in.Nav != nil {
		v, more := checkNav(*in.Nav)
		add("nav", v, more)
	}
	if in.Brand != nil {
		v, more := checkBrand(*in.Brand)
		add("brand", v, more)
	}
	if in.Contact != nil {
		v, more := checkContact(*in.Contact)
		add("contact", v, more)
	}
	if in.Fonts != nil {
		v, more := checkFonts(*in.Fonts)
		add("fonts", v, more)
	}
	if in.Theme != nil {
		v, more := checkTheme(*in.Theme)
		add("theme", v, more)
	}
	if in.Emails != nil {
		v, more := checkEmails(*in.Emails)
		add("emails", v, more) // only the kinds sent; SaveDraft merges them into the draft's
	}
	if in.SEO != nil {
		v, more := checkSEO(*in.SEO)
		add("seo", v, more)
	}
	if in.Mode != nil {
		v, more := checkMode(*in.Mode)
		add("mode", v, more)
	}
	if in.Design != nil {
		v, more := checkDesign(*in.Design)
		add("design", v, more) // moved only by owners and admins (designAllowed)
	}
	if in.Frame != nil {
		v, more := checkFrame(*in.Frame)
		add("frame", v, more) // nil when nothing is written: the store then uses its own words
	}
	if in.App != nil {
		v, more := checkApp(*in.App)
		add("app", v, more) // nil when it is off with nothing written: the store then offers nothing
	}
	if in.Season != nil {
		v, more := checkSeason(*in.Season)
		add("season", v, more) // all but its words moved only by owners and admins (seasonAllowed)
	}
	if in.Women != nil {
		v, more := checkWomen(*in.Women)
		add("women", v, more) // its state and colours moved only by owners and admins (womenAllowed)
	}
	if in.Redirects != nil {
		v, more := checkRedirects(*in.Redirects)
		add("redirects", v, more)
	}
	if in.Pages != nil {
		v, more := checkPages(*in.Pages)
		add("pages", v, more)
	}
	return parts, bad
}
