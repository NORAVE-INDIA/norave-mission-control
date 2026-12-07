package catalog

import (
	"fmt"
	"time"
)

// Pre-order batch rules (S8c), kept free of the database so they are tested on their own.

// Batch states, in the order a batch moves through them.
const (
	BatchPlanned    = "planned"
	BatchOpen       = "open"
	BatchClosed     = "closed"
	BatchBeingMade  = "being_made"
	BatchReady      = "ready"
	BatchDispatched = "dispatched"
	BatchCalledOff  = "called_off"
)

// What a person can do to a batch.
const (
	BatchActEdit     = "edit"
	BatchActOpen     = "open"
	BatchActClose    = "close"
	BatchActGoAhead  = "go_ahead"
	BatchActExtend   = "extend"
	BatchActCallOff  = "call_off"
	BatchActArrive   = "arrive"
	BatchActDispatch = "dispatch"
)

const (
	maxBatchPieces  = 500
	maxBatchNotes   = 1000
	maxMakerName    = 120
	maxBatchCost    = 100000000000 // ₹100 crore in paise, far above any batch
	maxBatchDays    = 365          // the furthest a closing day may be
	batchClockRedAt = 3            // the dispatch clock turns red this many days before the date
	batchDateLayout = "2006-01-02"
	maxBatchNumber  = 99
)

// batchDay is the store's day: closing days and dispatch dates are whole days in IST.
var batchDay = time.FixedZone("IST", 5*3600+30*60)

// batchActions lists what each state allows. Extending is allowed once, checked apart.
var batchActions = map[string][]string{
	BatchPlanned:    {BatchActEdit, BatchActOpen, BatchActCallOff},
	BatchOpen:       {BatchActClose, BatchActGoAhead, BatchActExtend, BatchActCallOff},
	BatchClosed:     {BatchActGoAhead, BatchActExtend, BatchActCallOff, BatchActArrive},
	BatchBeingMade:  {BatchActExtend, BatchActCallOff, BatchActArrive},
	BatchReady:      {BatchActDispatch},
	BatchDispatched: {},
	BatchCalledOff:  {},
}

// BatchCan reports whether a batch in state may take the action. extended says it was already extended once.
func BatchCan(state, action string, extended bool) bool {
	if action == BatchActExtend && extended {
		return false
	}
	for _, a := range batchActions[state] {
		if a == action {
			return true
		}
	}
	return false
}

// BatchActionsFor lists what can be done now, for the screen to show only those buttons.
func BatchActionsFor(state string, extended bool) []string {
	out := []string{}
	for _, a := range batchActions[state] {
		if BatchCan(state, a, extended) {
			out = append(out, a)
		}
	}
	return out
}

// BatchLabel is how a batch is named everywhere: Batch 01.
func BatchLabel(n int) string { return fmt.Sprintf("Batch %02d", n) }

// BatchInput is a planned batch as typed: days as YYYY-MM-DD in IST.
type BatchInput struct {
	Pieces     int    `json:"pieces"`
	GoAhead    int    `json:"go_ahead"`
	OpensOn    string `json:"opens_on"`
	ClosesOn   string `json:"closes_on"`
	DispatchBy string `json:"dispatch_by"`
	Notes      string `json:"notes"`
}

// batchPlan is a checked BatchInput.
type batchPlan struct {
	Pieces, GoAhead   int
	OpensAt, ClosesAt time.Time // the start of the opening day and the end of the closing day
	DispatchBy        time.Time // the dispatch day, IST
	Notes             string
}

func parseBatchDay(s string) (time.Time, bool) {
	d, err := time.ParseInLocation(batchDateLayout, s, batchDay)
	return d, err == nil
}

// batchToday is midnight of t's day in IST.
func batchToday(t time.Time) time.Time {
	y, m, d := t.In(batchDay).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, batchDay)
}

// checkBatch checks a planned batch against today. Reservations close at the end of the closing day, and the
// dispatch date comes after it.
func checkBatch(in BatchInput, now time.Time) (batchPlan, map[string]string) {
	bad := map[string]string{}
	if in.Pieces < 1 || in.Pieces > maxBatchPieces {
		bad["pieces"] = fmt.Sprintf("Use a number from 1 to %d.", maxBatchPieces)
	}
	if in.GoAhead < 1 || in.GoAhead > maxBatchPieces || (in.Pieces >= 1 && in.GoAhead > in.Pieces) {
		bad["go_ahead"] = "Use a number from 1 up to the pieces in the batch."
	}
	today := batchToday(now)
	limit := today.AddDate(0, 0, maxBatchDays)
	opens, okOpen := parseBatchDay(in.OpensOn)
	closes, okClose := parseBatchDay(in.ClosesOn)
	dispatch, okDispatch := parseBatchDay(in.DispatchBy)
	switch {
	case !okOpen:
		bad["opens_on"] = "Choose the day reservations open."
	case opens.After(limit):
		bad["opens_on"] = "Choose a day within a year."
	}
	switch {
	case !okClose:
		bad["closes_on"] = "Choose the last day of reservations."
	case closes.Before(today):
		bad["closes_on"] = "The last day of reservations cannot be in the past."
	case okOpen && closes.Before(opens):
		bad["closes_on"] = "Reservations close on or after the day they open."
	case closes.After(limit):
		bad["closes_on"] = "Choose a day within a year."
	}
	switch {
	case !okDispatch:
		bad["dispatch_by"] = "Choose the day the pieces are dispatched by."
	case okClose && !dispatch.After(closes):
		bad["dispatch_by"] = "The dispatch date comes after reservations close."
	case dispatch.After(today.AddDate(0, 0, 2*maxBatchDays)):
		bad["dispatch_by"] = "Choose a day within two years."
	}
	notes, ok := CleanText(in.Notes, true)
	if !ok || tooLong(notes, maxBatchNotes) {
		bad["notes"] = fmt.Sprintf("Keep the notes to %d characters, without special characters.", maxBatchNotes)
	}
	if len(bad) > 0 {
		return batchPlan{}, bad
	}
	return batchPlan{
		Pieces: in.Pieces, GoAhead: in.GoAhead, OpensAt: opens, ClosesAt: closes.AddDate(0, 0, 1), DispatchBy: dispatch, Notes: notes,
	}, nil
}

// BatchPlanProblems is the plan check for a preview made elsewhere (the MCP tools): the fields a plan is refused for, or nil.
func BatchPlanProblems(in BatchInput, now time.Time) map[string]string {
	_, bad := checkBatch(in, now)
	return bad
}

// ExtendProblem is the new dispatch day check for a preview made elsewhere: why the day is refused, or "".
func ExtendProblem(promised, newDay string, now time.Time) string {
	p, ok := parseBatchDay(promised)
	if !ok {
		return "The batch has no dispatch date to move."
	}
	_, bad := checkExtend(p, newDay, now)
	return bad["dispatch_by"]
}

// checkExtend checks a new dispatch date: later than the one promised, within two years.
func checkExtend(current time.Time, newDay string, now time.Time) (time.Time, map[string]string) {
	d, ok := parseBatchDay(newDay)
	cy, cm, cd := current.Date()
	promised := time.Date(cy, cm, cd, 0, 0, 0, 0, batchDay)
	switch {
	case !ok:
		return time.Time{}, map[string]string{"dispatch_by": "Choose the new dispatch date."}
	case !d.After(promised):
		return time.Time{}, map[string]string{"dispatch_by": "The new date comes after the one promised."}
	case d.After(batchToday(now).AddDate(0, 0, 2*maxBatchDays)):
		return time.Time{}, map[string]string{"dispatch_by": "Choose a day within two years."}
	}
	return d, nil
}

// DispatchClock is the days left to the dispatch date (negative once it passed) and whether it shows red: 3
// days away or less while the batch is still to be dispatched.
func DispatchClock(dispatchBy time.Time, state string, now time.Time) (days int, red bool) {
	y, m, d := dispatchBy.Date()
	due := time.Date(y, m, d, 0, 0, 0, 0, batchDay)
	days = int(due.Sub(batchToday(now)).Round(time.Hour).Hours() / 24)
	done := state == BatchDispatched || state == BatchCalledOff
	return days, !done && days <= batchClockRedAt
}

// ArrivalSize is one size's count when a batch arrives.
type ArrivalSize struct {
	VariantID string `json:"variant_id"`
	Good      int    `json:"good"`
}

// sizeHeld is a size of the batch's product with the numbers it holds.
type sizeHeld struct {
	VariantID, Label string
	Held             int
}

// arrivalStock works out how many good pieces of each size go into stock: the good pieces less the numbers that
// size holds. A size with fewer good pieces than held numbers is refused for now (the refund or next batch
// choice comes with orders). Sizes left out count as no good pieces.
func arrivalStock(sizes []sizeHeld, in []ArrivalSize) (map[string]int, map[string]string) {
	good := map[string]int{}
	bad := map[string]string{}
	known := map[string]bool{}
	for _, s := range sizes {
		known[s.VariantID] = true
	}
	for _, a := range in {
		switch {
		case !known[a.VariantID]:
			bad["sizes"] = "One of the sizes is not part of this product."
		case a.Good < 0 || a.Good > maxStockQuantity:
			bad["size:"+a.VariantID] = fmt.Sprintf("Use a number from 0 to %d.", maxStockQuantity)
		default:
			good[a.VariantID] += a.Good
		}
	}
	out := map[string]int{}
	for _, s := range sizes {
		g := good[s.VariantID]
		if g < s.Held {
			bad["size:"+s.VariantID] = fmt.Sprintf("%d pieces of %s are reserved, so at least %d good ones are needed.", s.Held, s.Label, s.Held)
			continue
		}
		if g > s.Held {
			out[s.VariantID] = g - s.Held
		}
	}
	if len(bad) > 0 {
		return nil, bad
	}
	return out, nil
}
