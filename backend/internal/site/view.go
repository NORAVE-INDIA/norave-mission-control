package site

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
	redirectsFlat(redirectsOf(payload), out)
	pagesFlat(pagesOf(payload), out)
}
