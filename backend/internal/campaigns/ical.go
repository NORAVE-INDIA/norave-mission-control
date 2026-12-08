package campaigns

import (
	"strings"
	"time"
	"unicode/utf8"
)

// icsEvent is one entry of the calendar file: whole days (At zero) or a moment (At set).
type icsEvent struct {
	UID       string
	Stamp     time.Time // when it last changed
	Day, Last time.Time // whole days, the last one included
	At        time.Time
	Minutes   int
	Summary   string
	Text      string
	URL       string
	Cancelled bool
}

// icsCalendar writes a calendar file (RFC 5545) that Google Calendar and other apps read from a link.
func icsCalendar(name string, events []icsEvent) string {
	var b strings.Builder
	line := func(s string) { b.WriteString(fold(s)) }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//NORAVE//Mission Control//EN")
	line("CALSCALE:GREGORIAN")
	line("METHOD:PUBLISH")
	line("X-WR-CALNAME:" + icsText(name))
	line("X-WR-TIMEZONE:Asia/Kolkata")
	line("REFRESH-INTERVAL;VALUE=DURATION:PT1H")
	line("X-PUBLISHED-TTL:PT1H")
	for _, e := range events {
		line("BEGIN:VEVENT")
		line("UID:" + e.UID)
		line("DTSTAMP:" + e.Stamp.UTC().Format("20060102T150405Z"))
		if e.At.IsZero() {
			line("DTSTART;VALUE=DATE:" + e.Day.Format("20060102"))
			line("DTEND;VALUE=DATE:" + e.Last.AddDate(0, 0, 1).Format("20060102"))
			line("TRANSP:TRANSPARENT")
		} else {
			line("DTSTART:" + e.At.UTC().Format("20060102T150405Z"))
			line("DTEND:" + e.At.Add(time.Duration(e.Minutes)*time.Minute).UTC().Format("20060102T150405Z"))
		}
		line("SUMMARY:" + icsText(e.Summary))
		if e.Text != "" {
			line("DESCRIPTION:" + icsText(e.Text))
		}
		if e.URL != "" {
			line("URL:" + e.URL)
		}
		if e.Cancelled {
			line("STATUS:CANCELLED")
		}
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	return b.String()
}

// icsText escapes a text value: backslash, semicolon, comma and line breaks.
func icsText(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`).Replace(s)
}

// fold ends a content line with CRLF, breaking it every 75 bytes (the rule's limit) without splitting a letter;
// each follow-on line starts with a space, which counts towards its 75.
func fold(s string) string {
	var b strings.Builder
	limit := 75
	for len(s) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		b.WriteString(s[:cut])
		b.WriteString("\r\n ")
		s = s[cut:]
		limit = 74
	}
	b.WriteString(s)
	b.WriteString("\r\n")
	return b.String()
}
