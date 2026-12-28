package catalog

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The store has two sides (WOMENS-STORE-PLAN.md): Men and Women. A rail belongs to one side, a look to one or both,
// and a piece shows on the sides it is made for.
const (
	SideMen   = MadeForMen
	SideWomen = MadeForWomen
	SideBoth  = "both"
)

// FitsSide says whether a piece made for madeFor shows on a side.
func FitsSide(madeFor, side string) bool {
	return madeFor == side || madeFor == MadeForEveryone || side == SideBoth
}

// sideParam reads the side from the address (?side=women). Nothing sent is Men, so older links keep working.
func sideParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	switch side := r.URL.Query().Get("side"); side {
	case "", SideMen:
		return SideMen, true
	case SideWomen:
		return side, true
	default:
		httpapi.Fail(w, r, fieldProblem("side", "Choose Men or Women."))
		return "", false
	}
}

func railName(side string) string {
	if side == SideWomen {
		return "Women's trending rail"
	}
	return "Trending rail"
}

// starSide refuses a piece made for the other side.
func starSide(side string, p dbq.CatalogProduct) error {
	if FitsSide(p.MadeFor, side) {
		return nil
	}
	other := madeForName(p.MadeFor)
	return problem(http.StatusConflict, "WRONG_SIDE",
		fmt.Sprintf("%s is made for %s, so it cannot hang on the %s rail. Change who it is made for on its page first.", p.Name, strings.ToLower(other), strings.ToLower(madeForName(side))+"'s"))
}
