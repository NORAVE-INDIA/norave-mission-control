package catalog

import "testing"

// A working copy merged over the live fields must leave the live ones as they were: publish compares the two, so a
// shared list or number made the change look like no change and dropped it.
func TestMergeEditLeavesLiveAlone(t *testing.T) {
	five, one, limit := 5, 1, int64(250000)
	live := func() productEdit {
		return productEdit{
			GSTRate: &five, NetCount: &one, BandLimit: &limit,
			Details:   []Detail{{Label: "Material", Value: "Leather"}},
			Questions: []Question{{Question: "Can I exchange the size?", Answer: "Yes."}},
			Pairs:     []string{"a"},
		}
	}
	for key, change := range map[string]any{
		"gst_rate_percent":     18,
		"net_quantity_count":   2,
		"gst_band_limit_paise": 300000,
		"details":              []Detail{{Label: "Material", Value: "Suede"}},
		"questions":            []Question{{Question: "Can I exchange the size?", Answer: "Yes, or we refund you."}},
		"pairs":                []string{"b"},
	} {
		t.Run(key, func(t *testing.T) {
			five, one, limit = 5, 1, 250000
			before := live()
			wc := workCopy{}
			wc.set(key, change)
			left := editPayload(before, mergeEdit(before, wc))
			if len(left) != 1 || string(left[key]) != string(wc[key]) {
				t.Errorf("the change to %s is lost: %v", key, left)
			}
		})
	}
}
