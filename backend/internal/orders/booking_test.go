package orders

import (
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/shiprocket"
)

func TestCourierOf(t *testing.T) {
	list := shiprocket.Couriers{Recommended: 20, List: []shiprocket.Courier{{ID: 10, Name: "Ekart"}, {ID: 20, Name: "Delhivery"}}}
	noPick := shiprocket.Couriers{List: list.List}
	gonePick := shiprocket.Couriers{Recommended: 99, List: list.List}
	cases := []struct {
		name string
		list shiprocket.Couriers
		id   int
		want int // 0 for none
	}{
		{"the courier asked for", list, 10, 10},
		{"Shiprocket's pick", list, 0, 20},
		{"no pick named, the first", noPick, 0, 10},
		{"the pick is not in the list, the first", gonePick, 0, 10},
		{"a courier gone from the list", list, 30, 0},
		{"the pick asked for by id but gone, never another", gonePick, 99, 0},
		{"no courier at all", shiprocket.Couriers{Recommended: 20}, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := courierOf(c.list, c.id)
			switch {
			case c.want == 0 && got != nil:
				t.Fatalf("got courier %d, want none", got.ID)
			case c.want != 0 && (got == nil || got.ID != c.want):
				t.Fatalf("got %v, want courier %d", got, c.want)
			}
		})
	}
}
