package orders

import (
	"context"
	"fmt"
)

// Today is the dashboard's order tiles (S9a-4). The money fields are nil for a person who may not see money, so the
// amounts never leave the server for them.
type Today struct {
	Orders         int32  `json:"orders"`
	MoneyPaise     *int64 `json:"money_paise"`
	MonthPaise     *int64 `json:"month_paise"`
	ToPack         int32  `json:"to_pack"`
	OldestWaitDays int32  `json:"oldest_wait_days"`
	Late           int32  `json:"late"`
	OnRoadLong     int32  `json:"on_road_long"`
	RoadDays       int32  `json:"road_days"` // the line in Sales, Delivery that On the road long counts from
	Refunds        int32  `json:"refunds"`
	RefundsPaise   *int64 `json:"refunds_paise"`
}

// Today reads the order tiles for the IST day. money is whether the caller may see amounts (money.view).
func (s *Service) Today(ctx context.Context, money bool) (Today, error) {
	r, err := s.q.OrdersToday(ctx)
	if err != nil {
		return Today{}, fmt.Errorf("order tiles: %w", err)
	}
	out := Today{Orders: r.OrdersToday, ToPack: r.ToPack, OldestWaitDays: r.OldestWaitDays, Late: r.Late, OnRoadLong: r.OnRoadLong, RoadDays: r.RoadDays, Refunds: r.Refunds}
	if money {
		out.MoneyPaise, out.MonthPaise, out.RefundsPaise = &r.MoneyTodayPaise, &r.MoneyMonthPaise, &r.RefundsPaise
	}
	return out, nil
}
