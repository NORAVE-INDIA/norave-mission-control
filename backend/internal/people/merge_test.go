package people

import (
	"errors"
	"net/http"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Every answer of the store's merge function reads as plain words on the screen, with the right status.
func TestMergeRefused(t *testing.T) {
	for result, want := range map[string]int{
		"merged": 0, "not_found": http.StatusNotFound, "same": http.StatusBadRequest, "into_no_account": http.StatusBadRequest,
		"from_has_account": http.StatusConflict, "from_has_orders": http.StatusConflict, "forgotten": http.StatusConflict,
	} {
		err := mergeRefused(result)
		if want == 0 {
			if err != nil {
				t.Errorf("%s: %v", result, err)
			}
			continue
		}
		var p *httpapi.Problem
		if !errors.As(err, &p) || p.Status != want {
			t.Errorf("%s: %v, want status %d", result, err, want)
		}
	}
	if err := mergeRefused("something new"); err == nil {
		t.Error("an unknown answer was taken as a merge")
	}
}
