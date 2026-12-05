package auth

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Pinned pages (5 Dec 2026): each person pins menu items to the top of their own menu, saved with their account so every
// device matches. Plan: norave-workspace/08-strategy/tech/PINNED-PAGES-PLAN.md.

const (
	// MaxPins is the most items one person pins.
	MaxPins = 8
	// pinsLimit is saves per address in the limit window: pinning is quick clicking, never a guess at a secret.
	pinsLimit = 300
)

// pinAddress is a Mission Control menu address: /expenses, /invoices/seller, /site#menu.
var pinAddress = regexp.MustCompile(`^/[a-z0-9/#-]{0,79}$`)

// pinsRequest is the new list and the list the page read, so a save over a change from another tab is refused.
type pinsRequest struct {
	Pins []string `json:"pins" validate:"required,max=64"`
	Was  []string `json:"was" validate:"required,max=64"`
}

type pinsResponse struct {
	Pins []string `json:"pins"`
}

func pinsOrEmpty(p []string) []string {
	if p == nil {
		return []string{}
	}
	return p
}

// checkPins refuses more than MaxPins, a repeat, or anything that is not a menu address here.
func checkPins(pins []string) error {
	bad := func(msg string) error {
		return &httpapi.Problem{Status: http.StatusBadRequest, Code: "BAD_PINS", Message: msg}
	}
	if len(pins) > MaxPins {
		return bad("Eight pinned already. Unpin one first.")
	}
	seen := map[string]bool{}
	for _, p := range pins {
		// "//x" would be another site's address, not a page here.
		if !pinAddress.MatchString(p) || strings.HasPrefix(p, "//") {
			return bad("That is not a page of Mission Control.")
		}
		if seen[p] {
			return bad("That page is pinned already.")
		}
		seen[p] = true
	}
	return nil
}

var errPinsChanged = &httpapi.Problem{Status: http.StatusConflict, Code: "PINS_CHANGED", Message: "Your pins changed in another tab. Here they are now."}

// SavePins replaces the person's pinned menu items with pins, in order, if they are still was; audited like the other
// personal settings. It answers what was saved.
func (s *Service) SavePins(ctx context.Context, p *Principal, pins, was []string) ([]string, error) {
	if err := checkPins(pins); err != nil {
		return nil, err
	}
	pins = pinsOrEmpty(pins)
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		n, err := q.SaveNavPins(ctx, dbq.SaveNavPinsParams{ID: p.StaffID, Pins: pins, Was: pinsOrEmpty(was)})
		if err != nil {
			return fmt.Errorf("save pins: %w", err)
		}
		if n == 0 {
			return errPinsChanged
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionPinsChanged, Entity: "staff",
			EntityID: p.StaffID, Before: map[string]any{"pins": pinsOrEmpty(was)}, After: map[string]any{"pins": pins}})
	})
	if err != nil {
		return nil, err
	}
	return pins, nil
}

func (h *handler) savePins(w http.ResponseWriter, r *http.Request) {
	var req pinsRequest
	if !decode400(w, r, &req) {
		return
	}
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	saved, err := h.s.SavePins(ctx, p, req.Pins, req.Was)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, pinsResponse{Pins: saved})
}
