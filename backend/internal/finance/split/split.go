// Package split shares an amount between the partners (Phase 9): by their shares in basis points, so the parts
// always add up to the whole, to the paisa. Pure Go, no database, so it is tested on its own and used by partners,
// expenses and the MCP tools alike. Plan: norave-workspace/08-strategy/tech/PHASE-9-EXPENSES-PLAN.md.
package split

import (
	"errors"
	"math"
	"sort"
)

// Whole is 100 percent in basis points.
const Whole = 10000

// ErrTooLarge is a total too large to split exactly.
var ErrTooLarge = errors.New("the amount is too large to split")

// ErrShares is no weights, a weight below nothing, or weights that add to nothing.
var ErrShares = errors.New("the shares must be more than nothing")

// ByShares splits total (paise) by weights: partners' shares in basis points (5,000, 3,000 and 2,000), or equal
// weights (1, 1, 1) when the partners share equally, so three equal partners pay ₹983.34, ₹983.33 and ₹983.33 of
// ₹2,950 and never 29 paise apart. The parts always add up to the total; the odd paise go one each to the largest
// remainders, and between equal remainders in the order given, so the same expense always splits the same way.
func ByShares(total int64, weights []int) ([]int64, error) {
	var sum int64
	for _, w := range weights {
		if w < 0 {
			return nil, ErrShares
		}
		// Weights adding past int64 would wrap and slip past the checks below.
		if int64(w) > math.MaxInt64-sum {
			return nil, ErrTooLarge
		}
		sum += int64(w)
	}
	if len(weights) == 0 || sum == 0 || total < 0 {
		return nil, ErrShares
	}
	// total times a weight must fit, or the parts would be wrong: far beyond any expense (about ₹9,000 crore at 100%).
	if total > math.MaxInt64/sum {
		return nil, ErrTooLarge
	}
	out := make([]int64, len(weights))
	rem := make([]int64, len(weights))
	var given int64
	for i, w := range weights {
		out[i] = total * int64(w) / sum
		rem[i] = total * int64(w) % sum
		given += out[i]
	}
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return rem[order[a]] > rem[order[b]] })
	for k := 0; given < total; k++ {
		out[order[k%len(order)]]++
		given++
	}
	return out, nil
}

// Equal is n equal shares in basis points, adding to Whole: three partners are 3,334, 3,333 and 3,333 (the first in
// order takes the odd one).
func Equal(n int) []int {
	if n <= 0 {
		return nil
	}
	out := make([]int, n)
	for i := range out {
		out[i] = Whole / n
		if i < Whole%n {
			out[i]++
		}
	}
	return out
}
