package orders

import (
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/delivery"
)

func TestPickCourier(t *testing.T) {
	list := []delivery.Courier{{Name: "Shiprocket", TrackURL: "https://shiprocket.co/tracking/{number}"}, {Name: "India Post"}}
	tests := []struct {
		name, courier, tracking string
		bad                     []string
	}{
		{"fine", "Shiprocket", "SR123456", nil},
		{"spaces around the name", " India Post ", "EE123456789IN", nil},
		{"not in the list", "Nobody", "SR123456", []string{"courier"}},
		{"too short", "Shiprocket", "12345", []string{"tracking"}},
		{"odd marks", "Shiprocket", "SR12/3456", []string{"tracking"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, bad := pickCourier(list, tt.courier, cleanTracking(tt.tracking))
			if len(bad) != len(tt.bad) {
				t.Fatalf("bad = %v, want %v", bad, tt.bad)
			}
			for _, k := range tt.bad {
				if bad[k] == "" {
					t.Errorf("no message for %s", k)
				}
			}
		})
	}
	if got := cleanTracking(" SR 1234 56 "); got != "SR123456" {
		t.Errorf("cleanTracking = %q", got)
	}
	if got := delivery.TrackLink(list[0], "SR123456"); got != "https://shiprocket.co/tracking/SR123456" {
		t.Errorf("TrackLink = %q", got)
	}
	if got := delivery.TrackLink(list[1], "EE1"); got != "" {
		t.Errorf("a courier without a tracking address has no link, got %q", got)
	}
}

func TestCanCancelPacked(t *testing.T) {
	if err := canCancel("packed", true, nil); err != nil {
		t.Errorf("a packed order has not left us, so it can be cancelled: %v", err)
	}
	if err := canCancel("shipped", true, nil); err == nil {
		t.Error("an order on its way cannot be cancelled here")
	}
}
