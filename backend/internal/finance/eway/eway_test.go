package eway

import "testing"

func TestNeeded(t *testing.T) {
	s := Settings{BetweenPaise: 5000000, WithinPaise: 10000000}
	tests := []struct {
		name       string
		total      int64
		interstate bool
		want       bool
	}{
		{"between states, at the limit", 5000000, true, false},
		{"between states, a paisa over", 5000001, true, true},
		{"within the state, over the between limit but under its own", 7000000, false, false},
		{"within the state, over its own limit", 10000001, false, true},
		{"nothing", 0, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Needed(tt.total, tt.interstate, s); got != tt.want {
				t.Errorf("Needed(%d, %v) = %v, want %v", tt.total, tt.interstate, got, tt.want)
			}
		})
	}
	if Needed(99999999, true, Settings{}) {
		t.Error("an unset limit must never flag")
	}
}
