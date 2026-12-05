package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Pinned pages (5 Dec 2026): each person pins menu items to the top of their own menu. Only how their own menu looks,
// so no audit row (like the theme). Plan: norave-workspace/08-strategy/tech/PINNED-PAGES-PLAN.md.

const (
	// MaxPins is the most items one person pins.
	MaxPins = 8
	// pinsLimit is saves per address in the limit window: pinning is quick clicking, never a guess at a secret.
	pinsLimit = 300
)

// pinAddress is a Mission Control menu address: /expenses, /invoices/seller, /site#menu.
var pinAddress = regexp.MustCompile(`^/[a-z0-9/#-]{0,79}$`)

type pinsRequest struct {
	Pins []string `json:"pins" validate:"required,max=8"`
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

// checkPins refuses more than MaxPins, a repeat, or anything that is not a menu address.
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

// SavePins replaces the person's pinned menu items with pins, in order, and answers what was saved.
func (s *Service) SavePins(ctx context.Context, p *Principal, pins []string) ([]string, error) {
	if err := checkPins(pins); err != nil {
		return nil, err
	}
	saved, err := s.q.SaveNavPins(ctx, dbq.SaveNavPinsParams{ID: p.StaffID, Pins: pinsOrEmpty(pins)})
	if err != nil {
		return nil, fmt.Errorf("save pins: %w", err)
	}
	slog.DebugContext(ctx, "Pinned pages saved", "pins", len(saved))
	return pinsOrEmpty(saved), nil
}

func (h *handler) savePins(w http.ResponseWriter, r *http.Request) {
	var req pinsRequest
	if !decode400(w, r, &req) {
		return
	}
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	saved, err := h.s.SavePins(ctx, p, req.Pins)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, pinsResponse{Pins: saved})
}
