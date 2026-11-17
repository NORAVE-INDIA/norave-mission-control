package catalog

import (
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func TestVariantStockState(t *testing.T) {
	tests := []struct {
		available, threshold int
		want                 string
	}{
		{0, 5, StockNone}, {1, 5, StockLow}, {5, 5, StockLow}, {6, 5, StockOK}, {0, 0, StockNone}, {1, 0, StockOK}, {-3, 5, StockNone},
	}
	for _, tt := range tests {
		if got := VariantStockState(tt.available, tt.threshold); got != tt.want {
			t.Errorf("VariantStockState(%d, %d) = %s, want %s", tt.available, tt.threshold, got, tt.want)
		}
	}
}

func TestAvailableWithHeldStock(t *testing.T) {
	// On hand 3 with 2 held in carts leaves 1: low at threshold 5. On hand 3 with 5 held never goes below zero.
	if got := Available(3, 2); got != 1 {
		t.Errorf("Available(3, 2) = %d", got)
	}
	if VariantStockState(Available(3, 2), 5) != StockLow {
		t.Error("1 available at threshold 5 is low")
	}
	if got := Available(3, 5); got != 0 {
		t.Errorf("Available(3, 5) = %d, want 0", got)
	}
	if VariantStockState(Available(2, 2), 5) != StockNone {
		t.Error("everything held means none")
	}
}

func TestProductStockState(t *testing.T) {
	tests := []struct {
		name   string
		states []string
		want   string
	}{
		{"no variants", nil, StockNoVariants},
		{"all none", []string{StockNone, StockNone}, StockNone},
		{"all ok", []string{StockOK, StockOK}, StockOK},
		{"any low", []string{StockOK, StockLow}, StockLow},
		{"none while another is ok", []string{StockNone, StockOK}, StockLow},
		{"none while another is low", []string{StockNone, StockLow}, StockLow},
		{"single low", []string{StockLow}, StockLow},
		{"single none", []string{StockNone}, StockNone},
	}
	for _, tt := range tests {
		if got := ProductStockState(tt.states); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}
}

func TestAdjustStockBy(t *testing.T) {
	tests := []struct {
		name                 string
		mode                 string
		onHand, held, qty    int
		wantDelta, wantAfter int
		wantErr              error
	}{
		{"add", ModeAdd, 5, 0, 20, 20, 25, nil},
		{"remove", ModeRemove, 25, 0, 5, -5, 20, nil},
		{"remove everything", ModeRemove, 5, 0, 5, -5, 0, nil},
		{"remove more than there is", ModeRemove, 5, 0, 6, 0, 0, ErrBelowZero},
		{"set up", ModeSet, 5, 0, 25, 20, 25, nil},
		{"set down", ModeSet, 25, 0, 3, -22, 3, nil},
		{"set to zero", ModeSet, 4, 0, 0, -4, 0, nil},
		{"set to the same number", ModeSet, 5, 0, 5, 0, 0, ErrNoChange},
		{"remove into held stock", ModeRemove, 5, 3, 3, 0, 0, ErrBelowReserved},
		{"remove down to held stock", ModeRemove, 5, 3, 2, -2, 3, nil},
		{"set below held stock", ModeSet, 5, 2, 1, 0, 0, ErrBelowReserved},
		{"add never hits the held rule", ModeAdd, 1, 4, 1, 1, 2, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AdjustStockBy(tt.mode, tt.onHand, tt.held, tt.qty)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if err == nil && (got.Delta != tt.wantDelta || got.After != tt.wantAfter) {
				t.Errorf("got %+v, want delta %d after %d", got, tt.wantDelta, tt.wantAfter)
			}
		})
	}
}

func TestStockProblemMapsTheThreeCodes(t *testing.T) {
	tests := []struct {
		code, detail, want string
		msg                string
	}{
		{"NR010", "", "NO_CHANGE", "The stock already has that number."},
		{"NR011", "", "STOCK_BELOW_ZERO", "You cannot remove more than is in stock."},
		{"NR012", "2", "BELOW_RESERVED", "2 units are in customers' carts right now. Wait for them or set a higher number."},
	}
	for _, tt := range tests {
		err := stockProblem(&pgconn.PgError{Code: tt.code, Detail: tt.detail})
		var p *httpapi.Problem
		if !errors.As(err, &p) || p.Code != tt.want || p.Status != http.StatusUnprocessableEntity || p.Message != tt.msg {
			t.Errorf("%s: got %#v", tt.code, err)
		}
	}
	other := errors.New("boom")
	if got := stockProblem(other); !errors.Is(got, other) {
		t.Errorf("an unknown error must pass through, got %v", got)
	}
	if got := stockProblem(&pgconn.PgError{Code: "23505"}); got == nil {
		t.Error("an unrelated database error must pass through")
	}
}

func TestAdjustInputChecks(t *testing.T) {
	tests := []struct {
		name string
		in   AdjustInput
		bad  string
	}{
		{"add restock without a note", AdjustInput{Mode: ModeAdd, Quantity: 10, Reason: ReasonRestock}, ""},
		{"remove needs a note", AdjustInput{Mode: ModeRemove, Quantity: 1, Reason: ReasonAdjustment}, "note"},
		{"set needs a note", AdjustInput{Mode: ModeSet, Quantity: 0, Reason: ReasonAdjustment}, "note"},
		{"adjustment add needs a note", AdjustInput{Mode: ModeAdd, Quantity: 1, Reason: ReasonAdjustment}, "note"},
		{"remove with a note", AdjustInput{Mode: ModeRemove, Quantity: 1, Reason: ReasonAdjustment, Note: "Damaged"}, ""},
		{"restock cannot remove", AdjustInput{Mode: ModeRemove, Quantity: 1, Reason: ReasonRestock, Note: "Damaged"}, "reason"},
		{"restock cannot set", AdjustInput{Mode: ModeSet, Quantity: 1, Reason: ReasonRestock, Note: "Counted"}, "reason"},
		{"zero is fine for set only", AdjustInput{Mode: ModeSet, Quantity: 0, Reason: ReasonAdjustment, Note: "Counted"}, ""},
		{"zero is not fine for add", AdjustInput{Mode: ModeAdd, Quantity: 0, Reason: ReasonRestock}, "quantity"},
		{"too many", AdjustInput{Mode: ModeAdd, Quantity: 100001, Reason: ReasonRestock}, "quantity"},
		{"most", AdjustInput{Mode: ModeAdd, Quantity: 100000, Reason: ReasonRestock}, ""},
		{"sale is never accepted", AdjustInput{Mode: ModeAdd, Quantity: 1, Reason: "sale"}, "reason"},
		{"unknown mode", AdjustInput{Mode: "multiply", Quantity: 1, Reason: ReasonRestock}, "mode"},
		{"bad key", AdjustInput{Mode: ModeAdd, Quantity: 1, Reason: ReasonRestock, RequestKey: "nope"}, "idempotency_key"},
	}
	for _, tt := range tests {
		bad, _ := tt.in.check()
		if tt.bad == "" && len(bad) > 0 {
			t.Errorf("%s: unexpected %v", tt.name, bad)
		}
		if tt.bad != "" && bad[tt.bad] == "" {
			t.Errorf("%s: want a problem on %s, got %v", tt.name, tt.bad, bad)
		}
	}
}

func TestAdjustStockByTooHigh(t *testing.T) {
	tests := []struct {
		name        string
		mode        string
		onHand, qty int
		want        error
	}{
		{"add up to the cap", ModeAdd, 99990, 10, nil},
		{"add past the cap", ModeAdd, 99991, 10, ErrAboveMax},
		{"set to the cap", ModeSet, 5, 100000, nil},
		{"set past the cap", ModeSet, 5, 100001, ErrAboveMax},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := AdjustStockBy(tt.mode, tt.onHand, 0, tt.qty); !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
		})
	}
}
