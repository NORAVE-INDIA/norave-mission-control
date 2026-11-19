package delivery

import "testing"

func TestClean(t *testing.T) {
	ok := []Courier{{Name: " Delhivery ", TrackURL: "https://www.delhivery.com/track/package/{number}"}, {Name: "India Post"}}
	tests := []struct {
		name string
		in   Input
		bad  []string
	}{
		{"fine", Input{ReadyMinDays: 2, ReadyMaxDays: 4, Couriers: ok}, nil},
		{"same day both", Input{ReadyMinDays: 3, ReadyMaxDays: 3, Couriers: ok}, nil},
		{"max below min", Input{ReadyMinDays: 4, ReadyMaxDays: 2, Couriers: ok}, []string{"ready_max_days"}},
		{"zero and too many days", Input{ReadyMinDays: 0, ReadyMaxDays: 31, Couriers: ok}, []string{"ready_min_days", "ready_max_days"}},
		{"no couriers", Input{ReadyMinDays: 2, ReadyMaxDays: 4}, []string{"couriers"}},
		{"empty name", Input{ReadyMinDays: 2, ReadyMaxDays: 4, Couriers: []Courier{{Name: " "}}}, []string{"couriers.0.name"}},
		{"same name twice", Input{ReadyMinDays: 2, ReadyMaxDays: 4, Couriers: []Courier{{Name: "DTDC"}, {Name: "dtdc"}}}, []string{"couriers.1.name"}},
		{"http address", Input{ReadyMinDays: 2, ReadyMaxDays: 4, Couriers: []Courier{{Name: "A", TrackURL: "http://a.in/{number}"}}}, []string{"couriers.0.track_url"}},
		{"no number place", Input{ReadyMinDays: 2, ReadyMaxDays: 4, Couriers: []Courier{{Name: "A", TrackURL: "https://a.in/track"}}}, []string{"couriers.0.track_url"}},
		{"script address", Input{ReadyMinDays: 2, ReadyMaxDays: 4, Couriers: []Courier{{Name: "A", TrackURL: "javascript:alert(1)//{number}"}}}, []string{"couriers.0.track_url"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, bad := tt.in.Clean()
			if len(bad) != len(tt.bad) {
				t.Fatalf("bad = %v, want keys %v", bad, tt.bad)
			}
			for _, k := range tt.bad {
				if bad[k] == "" {
					t.Errorf("no message for %s in %v", k, bad)
				}
			}
			if tt.bad == nil && out.Couriers[0].Name != "Delhivery" {
				t.Errorf("name not trimmed: %q", out.Couriers[0].Name)
			}
		})
	}
}
