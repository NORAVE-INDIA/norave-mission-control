package catalog

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The list refuses a show it does not know before reaching the service (it has no database here), so a typo in a
// tile's link never quietly lists every batch under the tile's name.
func TestListBatchesRefusesUnknownShow(t *testing.T) {
	h := &handler{s: &Service{}}
	for _, show := range []string{"late", "OPEN", "open,due"} {
		w := httptest.NewRecorder()
		h.listBatches(w, httptest.NewRequest(http.MethodGet, "/batches?show="+show, nil))
		if w.Code != http.StatusBadRequest {
			t.Errorf("show=%s: %d, want 400", show, w.Code)
		}
	}
	for _, show := range []string{"", "open", "moving", "due"} {
		if !BatchShows[show] {
			t.Errorf("show=%q should be allowed", show)
		}
	}
}
