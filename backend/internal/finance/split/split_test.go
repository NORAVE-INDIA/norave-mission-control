package split

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"
)

// The parts always add up to the whole, to the paisa, and odd paise go the same way every time.
func TestByShares(t *testing.T) {
	for name, c := range map[string]struct {
		total  int64
		shares []int
		want   []int64
	}{
		"₹100 three equal ways":   {10000, []int{1, 1, 1}, []int64{3334, 3333, 3333}},
		"one paisa three ways":    {1, []int{1, 1, 1}, []int64{1, 0, 0}},
		"₹2,950 three equal ways": {295000, []int{1, 1, 1}, []int64{98334, 98333, 98333}},
		"₹2,950 by 33.34% shares": {295000, Equal(3), []int64{98353, 98324, 98323}},
		"nothing":                 {0, []int{1, 1, 1}, []int64{0, 0, 0}},
		"one partner":             {12345, []int{10000}, []int64{12345}},
		"set shares 50, 30, 20":   {100001, []int{5000, 3000, 2000}, []int64{50001, 30000, 20000}},
		"six equal, odd paise":    {1000003, []int{1, 1, 1, 1, 1, 1}, []int64{166668, 166667, 166667, 166667, 166667, 166667}},
		"largest remainder wins":  {7, []int{1000, 4500, 4500}, []int64{1, 3, 3}},
	} {
		got, err := ByShares(c.total, c.shares)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %v %v, want %v", name, got, err, c.want)
		}
	}
	for name, shares := range map[string][]int{"all nothing": {0, 0}, "below nothing": {11000, -1000}, "none": {}} {
		if _, err := ByShares(100, shares); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := ByShares(-1, Equal(2)); err == nil {
		t.Error("a total below nothing was accepted")
	}
	if _, err := ByShares(1<<62, Equal(2)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a total too large to split exactly: %v", err)
	}
}

// On many random totals and shares, the parts add up, none is below nothing, and each is within a paisa of its exact part.
func TestBySharesAlwaysAddsUp(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 5))
	for range 20000 {
		n := 1 + r.IntN(8)
		shares := make([]int, n)
		left := Whole
		for i := range n - 1 {
			shares[i] = r.IntN(left + 1)
			left -= shares[i]
		}
		shares[n-1] = left
		total := r.Int64N(100000000)
		got, err := ByShares(total, shares)
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for i, g := range got {
			sum += g
			exact := float64(total) * float64(shares[i]) / Whole
			if g < 0 || float64(g) < exact-1 || float64(g) > exact+1 {
				t.Fatalf("share %d of %v on %d is %d", i, shares, total, g)
			}
		}
		if sum != total {
			t.Fatalf("%v on %d adds to %d", shares, total, sum)
		}
	}
}

func TestEqual(t *testing.T) {
	for n := 1; n <= 12; n++ {
		s := Equal(n)
		sum := 0
		for _, v := range s {
			sum += v
		}
		if len(s) != n || sum != Whole || s[0]-s[n-1] > 1 {
			t.Errorf("Equal(%d) = %v", n, s)
		}
	}
	if Equal(0) != nil {
		t.Error("Equal(0) should be nothing")
	}
}

// Weights whose sum would wrap past int64 are refused, never split into wrong parts or a loop that does not end.
func TestBySharesRefusesWrappingWeights(t *testing.T) {
	huge := int(^uint(0) >> 1)
	if _, err := ByShares(10000, []int{huge, huge, 10002}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("wrapping weights: %v, want ErrTooLarge", err)
	}
}
