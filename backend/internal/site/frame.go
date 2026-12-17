package site

import (
	"strconv"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// The new store's frame words (Phase 19c), read only by the new store: the spoken names of the dock's Home, Offers
// and bag buttons, the search button's spoken name (dock and header) and the search bar's placeholder. All plain text
// and optional: the store has its defaults (store frontend src/lib/frame-words.ts, the same as SiteDefaults.Frame).
// Phase 19d adds the promise row's three lines under the new store's opening; 7a (9 Dec 2026) the words after the code
// when a shopper arrives through a link that carries one.

// maxFrameWord is the longest frame word: the store cuts anything longer, so a phone's search bar never overflows.
const maxFrameWord = 40

// Frame is the frame words as the editor shows them and saves them.
type Frame struct {
	DockHome          string `json:"dock_home"`
	DockOffers        string `json:"dock_offers"`
	DockBag           string `json:"dock_bag"`
	SearchLabel       string `json:"search_label"`
	SearchPlaceholder string `json:"search_placeholder"`
	Promise1          string `json:"promise_1"`
	Promise2          string `json:"promise_2"`
	Promise3          string `json:"promise_3"`
	CodeArrived       string `json:"code_arrived"`
	// The note on a piece (store issue #2, 18 Dec 2026), read by both stores: the stock line while few are left and the
	// line while a dated sale runs. The store fills in {count} and {date}.
	StockLow  string `json:"stock_low"`
	StockLeft string `json:"stock_left"`
	OfferEnds string `json:"offer_ends"`
}

func (f Frame) values() []string {
	return []string{f.DockHome, f.DockOffers, f.DockBag, f.SearchLabel, f.SearchPlaceholder, f.Promise1, f.Promise2, f.Promise3, f.CodeArrived,
		f.StockLow, f.StockLeft, f.OfferEnds}
}

// frameNames are the payload keys, in the order of values.
var frameNames = []string{"dock_home", "dock_offers", "dock_bag", "search_label", "search_placeholder", "promise_1", "promise_2", "promise_3", "code_arrived",
	"stock_low", "stock_left", "offer_ends"}

// frameKeys are the readable fields of the frame words in the history and the diff.
var frameKeys = []string{"frame_dock_home", "frame_dock_offers", "frame_dock_bag", "frame_search_label", "frame_search_placeholder",
	"frame_promise_1", "frame_promise_2", "frame_promise_3", "frame_code_arrived",
	"frame_stock_low", "frame_stock_left", "frame_offer_ends"}

// frameBlanks are the blanks the store fills in, which a person's words must keep, and what each one becomes.
var (
	frameBlanks    = map[string]string{"stock_left": "{count}", "offer_ends": "{date}"}
	frameBlankSays = map[string]string{"stock_left": "how many are left", "offer_ends": "the day and time the offer ends"}
)

// checkFrame validates the words a person typed and returns them as the payload stores them: nil when nothing is
// written, else only the parts that have words.
func checkFrame(in Frame) (any, map[string]string) {
	bad := map[string]string{}
	out := map[string]any{}
	for i, val := range in.values() {
		key := frameNames[i]
		text, ok := catalog.CleanText(val, false)
		switch {
		case !ok:
			bad["frame."+key] = "Remove the special characters."
		case len([]rune(text)) > maxFrameWord:
			bad["frame."+key] = "Keep this to " + strconv.Itoa(maxFrameWord) + " characters or fewer."
		case text != "" && frameBlanks[key] != "" && !strings.Contains(text, frameBlanks[key]):
			bad["frame."+key] = "Keep " + frameBlanks[key] + " in the words, where the store puts " + frameBlankSays[key] + "."
		case text != "":
			out[key] = text
		}
	}
	if len(bad) > 0 || len(out) == 0 {
		return nil, bad
	}
	return out, bad
}

// frameOf reads the frame words of a payload as the editor shows them.
func frameOf(payload map[string]any) Frame {
	f, _ := payload["frame"].(map[string]any)
	return Frame{DockHome: str(f["dock_home"]), DockOffers: str(f["dock_offers"]), DockBag: str(f["dock_bag"]),
		SearchLabel: str(f["search_label"]), SearchPlaceholder: str(f["search_placeholder"]),
		Promise1: str(f["promise_1"]), Promise2: str(f["promise_2"]), Promise3: str(f["promise_3"]), CodeArrived: str(f["code_arrived"]),
		StockLow: str(f["stock_low"]), StockLeft: str(f["stock_left"]), OfferEnds: str(f["offer_ends"])}
}

// frameFlat adds the words as readable fields for the history and the diff, in the order of frameKeys.
func frameFlat(f Frame, out map[string]any) {
	for i, v := range f.values() {
		out[frameKeys[i]] = v
	}
}
