package site

import "github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"

// The Notify me words (S7e): the button on a product that is not open yet, the line that says how the details
// are used, and the thank you line after joining; and the same three for a sold out size (G3). Edited in Mission Control and published with the rest of the
// site. Every part is optional: the store has plain defaults for what is left empty.

// Limits of the Notify me words.
const (
	maxNotifyButton = 30
	maxNotifyLine   = 300
	maxNotifyDone   = 120
)

// Notify is the Notify me words as the editor shows them and saves them. The lines are Markdown (paragraphs, bold,
// italic, links); the buttons and thank you lines are plain text.
type Notify struct {
	Button     string `json:"button"`
	Line       string `json:"line"`
	Done       string `json:"done"`
	SizeButton string `json:"size_button"`
	SizeLine   string `json:"size_line"`
	SizeDone   string `json:"size_done"`
}

// checkNotify validates the words a person typed and returns them as the payload stores them: nil when nothing is
// written, else only the parts that have words.
func checkNotify(in Notify) (any, map[string]string) {
	bad := map[string]string{}
	out := map[string]any{}
	plain := func(key, val string, limit int, tooLong string) {
		text, ok := catalog.CleanText(val, false)
		switch {
		case !ok:
			bad["notify."+key] = "Remove the special characters."
		case len([]rune(text)) > limit:
			bad["notify."+key] = tooLong
		case text != "":
			out[key] = text
		}
	}
	markdown := func(key, val string) {
		line, ok := catalog.CleanText(val, true)
		if !ok {
			bad["notify."+key] = "Remove the special characters."
		} else if msg := markdownField(line, mdText, "notify", maxNotifyLine); msg != "" {
			bad["notify."+key] = msg
		} else if line != "" {
			out[key] = line
		}
	}
	plain("button", in.Button, maxNotifyButton, "Keep the button words to 30 characters or fewer.")
	plain("done", in.Done, maxNotifyDone, "Keep the thank you line to 120 characters or fewer.")
	markdown("line", in.Line)
	plain("size_button", in.SizeButton, maxNotifyButton, "Keep the button words to 30 characters or fewer.")
	plain("size_done", in.SizeDone, maxNotifyDone, "Keep the thank you line to 120 characters or fewer.")
	markdown("size_line", in.SizeLine)
	if len(bad) > 0 || len(out) == 0 {
		return nil, bad
	}
	return out, bad
}

// notifyOf reads the Notify me words of a payload as the editor shows them.
func notifyOf(payload map[string]any) Notify {
	n, _ := payload["notify"].(map[string]any)
	if n == nil {
		return Notify{}
	}
	return Notify{Button: str(n["button"]), Line: str(n["line"]), Done: str(n["done"]),
		SizeButton: str(n["size_button"]), SizeLine: str(n["size_line"]), SizeDone: str(n["size_done"])}
}

// notifyFlat adds the words as readable fields for the history and the diff.
func notifyFlat(n Notify, out map[string]any) {
	out["notify_button"], out["notify_line"], out["notify_done"] = n.Button, n.Line, n.Done
	out["notify_size_button"], out["notify_size_line"], out["notify_size_done"] = n.SizeButton, n.SizeLine, n.SizeDone
}
