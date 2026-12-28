package site

import "fmt"

// fill reads every part of a payload, except the home text, into the site as the editor shows it.
func (v *View) fill(payload map[string]any) {
	v.Footer = footerOf(payload)
	v.Announcement = announcementOf(payload)
	v.Notice = noticeOf(payload)
	v.Notify = notifyOf(payload)
	v.Checkout = checkoutOf(payload)
	v.Nav = navOf(payload)
	v.Brand, v.Contact = brandOf(payload), contactOf(payload)
	v.Fonts = fontsOf(payload)
	v.Theme = themeOf(payload)
	v.Emails, v.EmailKinds = emailsOf(payload), emailKindInfos()
	v.SEO = seoOf(payload)
	v.Mode = modeOf(payload)
	v.Design = designOf(payload)
	v.Frame = frameOf(payload)
	v.App = appOf(payload)
	v.Season = seasonOf(payload)
	v.Women = womenOf(payload)
	v.Redirects = redirectsOf(payload)
	v.Pages = pagesOf(payload)
}

// partsFlat adds every part of a payload, except the home text, as readable fields for the history and the diff.
func partsFlat(payload, out map[string]any) {
	footerFlat(footerOf(payload), out)
	announcementFlat(announcementOf(payload), out)
	noticeFlat(noticeOf(payload), out)
	notifyFlat(notifyOf(payload), out)
	checkoutFlat(checkoutOf(payload), out)
	navFlat(navOf(payload), out)
	brandFlat(brandOf(payload), contactOf(payload), out)
	fontsFlat(fontsOf(payload), out)
	themeFlat(themeOf(payload), out)
	emailsFlat(emailsOf(payload), out)
	seoFlat(seoOf(payload), out)
	modeFlat(modeOf(payload), out)
	designFlat(designOf(payload), out)
	frameFlat(frameOf(payload), out)
	appFlat(appOf(payload), out)
	seasonFlat(seasonOf(payload), out)
	womenFlat(womenOf(payload), out)
	redirectsFlat(redirectsOf(payload), out)
	pagesFlat(pagesOf(payload), out)
}

// changedFields lists the readable fields that differ between two versions of the site.
func changedFields(a, b map[string]any) []string {
	keys := []string{"eyebrow", "headline", "body", "cta_label", "cta_href", "hero_asset_id", "hero_focus", "footer_note", "footer_social", "footer_columns", "announcement_text", "announcement_href", "announcement_shown", "notice_text", "notice_allow", "notice_day", "notify_button", "notify_line", "notify_done", "notify_size_button", "notify_size_line", "notify_size_done", "nav", "brand_name", "brand_tagline", "contact_email", "contact_phone", "contact_hours", "contact_questions", "font_heading", "font_body", "theme_greys", "theme_accent", "seo_title", "seo_template", "seo_description", "mode_state", "mode_title", "mode_body", "design", "redirects", "pages_home", "pages_women", "pages_media", "pages_list"}
	keys = append(keys, checkoutKeys...)
	keys = append(keys, frameKeys...)
	keys = append(keys, appKeys()...)
	keys = append(keys, seasonKeys...)
	keys = append(keys, womenKeys...)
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
