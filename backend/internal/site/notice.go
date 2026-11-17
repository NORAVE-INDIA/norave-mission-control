package site

import "github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"

// The counting notice (S7c): the short words a first time visitor sees at the foot of the store, with the labels
// of its two buttons, edited in Mission Control and published with the rest of the site. Every part is optional:
// the store has plain defaults for what is left empty, so readiness never waits for it.

// Limits of the notice.
const (
	maxNoticeText  = 300
	maxNoticeLabel = 30
)

// Notice is the notice as the editor shows it and saves it. Text is Markdown (paragraphs, bold, italic, links).
// Allow is the label of the button that lets the store remember the device, Day the one that counts today only.
type Notice struct {
	Text  string `json:"text"`
	Allow string `json:"allow"`
	Day   string `json:"day"`
}

// checkNotice validates the notice a person typed and returns it as the payload stores it: nil when nothing is
// written, else only the parts that have words.
func checkNotice(in Notice) (any, map[string]string) {
	bad := map[string]string{}
	out := map[string]any{}
	text, ok := catalog.CleanText(in.Text, true)
	if !ok {
		bad["notice.text"] = "Remove the special characters."
	} else if msg := markdownField(text, mdText, "notice", maxNoticeText); msg != "" {
		bad["notice.text"] = msg
	} else if text != "" {
		out["text"] = text
	}
	for _, f := range []struct{ key, name, val string }{{"allow", "button", in.Allow}, {"day", "button", in.Day}} {
		label, ok := catalog.CleanText(f.val, false)
		switch {
		case !ok:
			bad["notice."+f.key] = "Remove the special characters."
		case len([]rune(label)) > maxNoticeLabel:
			bad["notice."+f.key] = "Keep the button words to 30 characters or fewer."
		case label != "":
			out[f.key] = label
		}
	}
	if len(bad) > 0 || len(out) == 0 {
		return nil, bad
	}
	return out, bad
}

// noticeOf reads the notice of a payload as the editor shows it.
func noticeOf(payload map[string]any) Notice {
	n, _ := payload["notice"].(map[string]any)
	if n == nil {
		return Notice{}
	}
	return Notice{Text: str(n["text"]), Allow: str(n["allow"]), Day: str(n["day"])}
}

// noticeFlat adds the notice as readable fields for the history and the diff.
func noticeFlat(n Notice, out map[string]any) {
	out["notice_text"], out["notice_allow"], out["notice_day"] = n.Text, n.Allow, n.Day
}
