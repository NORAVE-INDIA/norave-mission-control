package catalog

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Stock states shown on badges.
const (
	StockNone       = "none"
	StockLow        = "low"
	StockOK         = "ok"
	StockNoVariants = "no_variants"
)

// Available is what a shopper could buy: on hand minus what carts hold, never below zero.
func Available(onHand, held int) int { return max(onHand-held, 0) }

// VariantStockState is none at zero, low up to and including the threshold, else ok.
// The database function catalog.stock_state follows the same rule (a test compares them).
func VariantStockState(available, threshold int) string {
	switch {
	case available <= 0:
		return StockNone
	case available <= threshold:
		return StockLow
	}
	return StockOK
}

// ProductStockState rolls variant states up: none when all are none, low when any is low or some are none
// while another is in stock, else ok. No variants has its own state.
func ProductStockState(states []string) string {
	if len(states) == 0 {
		return StockNoVariants
	}
	none, other := 0, 0
	for _, s := range states {
		switch s {
		case StockNone:
			none++
		case StockLow:
			other++
		}
	}
	switch {
	case none == len(states):
		return StockNone
	case none > 0 || other > 0:
		return StockLow
	}
	return StockOK
}

// Stock adjust modes and reasons.
const (
	ModeAdd    = "add"
	ModeRemove = "remove"
	ModeSet    = "set"

	ReasonRestock    = "restock"
	ReasonAdjustment = "adjustment"
)

// AdjustResult is the arithmetic of one adjustment.
type AdjustResult struct {
	Delta int
	After int
}

// ErrNoChange, ErrBelowZero, ErrAboveMax and ErrBelowReserved are the ways an adjustment is refused.
var (
	ErrAboveMax      = errors.New("stock would go above the most one size can hold")
	ErrNoChange      = errors.New("stock already has that number")
	ErrBelowZero     = errors.New("stock would go below zero")
	ErrBelowReserved = errors.New("stock would go below what carts hold")
)

// AdjustStockBy works out an adjustment. Removing may not go below zero or below what carts hold.
func AdjustStockBy(mode string, onHand, held, quantity int) (AdjustResult, error) {
	var delta int
	switch mode {
	case ModeAdd:
		delta = quantity
	case ModeRemove:
		delta = -quantity
	default:
		delta = quantity - onHand
	}
	if delta == 0 {
		return AdjustResult{}, ErrNoChange
	}
	after := onHand + delta
	if after < 0 {
		return AdjustResult{}, ErrBelowZero
	}
	if after > maxStockQuantity {
		return AdjustResult{}, ErrAboveMax
	}
	if delta < 0 && after < held {
		return AdjustResult{}, ErrBelowReserved
	}
	return AdjustResult{Delta: delta, After: after}, nil
}

// stockProblem turns the stock function errors into the answer a person sees. Other errors pass through.
func stockProblem(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return err
	}
	switch pg.Code {
	case "NR010":
		return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "NO_CHANGE", Message: "The stock already has that number."}
	case "NR011":
		return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "STOCK_BELOW_ZERO", Message: "You cannot remove more than is in stock."}
	case "NR013":
		return stockTooHigh()
	case "NR012":
		n, _ := strconv.Atoi(pg.Detail)
		return belowReservedProblem(n)
	}
	return err
}

func stockTooHigh() *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "STOCK_TOO_HIGH", Message: "Stock can be at most 1,00,000 for one size."}
}

func belowReservedProblem(held int) *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusUnprocessableEntity, Code: "BELOW_RESERVED",
		Message: strconv.Itoa(held) + " units are in customers' carts right now. Wait for them or set a higher number.",
	}
}
