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
		{"road days too few", Input{ReadyMinDays: 2, ReadyMaxDays: 4, RoadDays: ptr(2), Couriers: ok}, []string{"road_days"}},
		{"road days zero", Input{ReadyMinDays: 2, ReadyMaxDays: 4, RoadDays: ptr(0), Couriers: ok}, []string{"road_days"}},
		{"road days too many", Input{ReadyMinDays: 2, ReadyMaxDays: 4, RoadDays: ptr(31), Couriers: ok}, []string{"road_days"}},
		{"courier days out of order", Input{ReadyMinDays: 2, ReadyMaxDays: 4, CourierMinDays: ptr(7), CourierMaxDays: ptr(3), Couriers: ok}, []string{"courier_max_days"}},
		{"courier days fine", Input{ReadyMinDays: 2, ReadyMaxDays: 4, CourierMinDays: ptr(3), CourierMaxDays: ptr(7), Couriers: ok}, nil},
		{"courier days zero and too many", Input{ReadyMinDays: 2, ReadyMaxDays: 4, CourierMinDays: ptr(0), CourierMaxDays: ptr(31), Couriers: ok}, []string{"courier_min_days", "courier_max_days"}},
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

// Long on the road (13b-3a): a form that does not send the line leaves it unset (Save keeps the saved one); one that
// does keeps its number.
func TestCleanRoadDays(t *testing.T) {
	ok := []Courier{{Name: "DTDC"}}
	if out, bad := (Input{ReadyMinDays: 2, ReadyMaxDays: 4, Couriers: ok}).Clean(); len(bad) != 0 || out.RoadDays != nil {
		t.Errorf("not sent: %v %v, want unset", out.RoadDays, bad)
	}
	if out, bad := (Input{ReadyMinDays: 2, ReadyMaxDays: 4, RoadDays: ptr(10), Couriers: ok}).Clean(); len(bad) != 0 || *out.RoadDays != 10 {
		t.Errorf("10 days: %v %v", out.RoadDays, bad)
	}
}

func ptr(n int) *int { return &n }
