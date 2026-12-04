package expenses

import (
	"testing"
)

func bal(id string, net int64) Balance { return Balance{PartnerID: id, Name: id, NetPaise: net} }

// Phase 9d: the payments even everyone out exactly, the one who owes most pays the one owed most, and nobody square
// pays or is paid.
func TestFewestPayments(t *testing.T) {
	for name, c := range map[string]struct {
		in   []Balance
		want []Payment
	}{
		"all square": {[]Balance{bal("a", 0), bal("b", 0)}, []Payment{}},
		"one pays one": {[]Balance{bal("a", 147500), bal("b", -147500)},
			[]Payment{{FromID: "b", FromName: "b", ToID: "a", ToName: "a", AmountPaise: 147500}}},
		// Simran paid ₹2,950 for three: the other two each owe her ₹983.33 (she keeps her own ₹983.34).
		"two pay one": {[]Balance{bal("s", 196666), bal("h", -98333), bal("k", -98333)},
			[]Payment{{FromID: "h", FromName: "h", ToID: "s", ToName: "s", AmountPaise: 98333}, {FromID: "k", FromName: "k", ToID: "s", ToName: "s", AmountPaise: 98333}}},
		"one pays two": {[]Balance{bal("a", 3000), bal("b", 1000), bal("c", -4000)},
			[]Payment{{FromID: "c", FromName: "c", ToID: "a", ToName: "a", AmountPaise: 3000}, {FromID: "c", FromName: "c", ToID: "b", ToName: "b", AmountPaise: 1000}}},
	} {
		got := fewestPayments(c.in)
		if len(got) != len(c.want) {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: payment %d is %+v, want %+v", name, i, got[i], c.want[i])
			}
		}
	}
	// Five partners with uneven balances: every payment evens out, fewer payments than partners.
	in := []Balance{bal("a", 12345), bal("b", -5000), bal("c", -7345), bal("d", 3000), bal("e", -3000)}
	left := map[string]int64{}
	for _, b := range in {
		left[b.PartnerID] = b.NetPaise
	}
	got := fewestPayments(in)
	for _, p := range got {
		left[p.FromID] += p.AmountPaise
		left[p.ToID] -= p.AmountPaise
		if p.AmountPaise <= 0 {
			t.Errorf("a payment of nothing: %+v", p)
		}
	}
	for id, v := range left {
		if v != 0 {
			t.Errorf("%s left at %d after the payments %+v", id, v, got)
		}
	}
	if len(got) >= len(in) {
		t.Errorf("%d payments for %d partners", len(got), len(in))
	}
}

func TestCleanSettle(t *testing.T) {
	good := SettleInput{FromID: "11111111-1111-4111-8111-111111111111", ToID: "22222222-2222-4222-8222-222222222222", AmountPaise: 98333,
		PaidOn: "2026-12-05", PaymentMode: "upi", Note: "  for December  "}
	out, bad := cleanSettle(good, testNow)
	if len(bad) > 0 || out.Note != "for December" {
		t.Errorf("a good payment: %v %q", bad, out.Note)
	}
	for name, c := range map[string]struct {
		edit  func(*SettleInput)
		field string
	}{
		"to themselves": {func(in *SettleInput) { in.ToID = in.FromID }, "to_id"},
		"nothing paid":  {func(in *SettleInput) { in.AmountPaise = 0 }, "amount_paise"},
		"too much":      {func(in *SettleInput) { in.AmountPaise = MaxTotalPaise + 1 }, "amount_paise"},
		"a day to come": {func(in *SettleInput) { in.PaidOn = "2026-12-09" }, "paid_on"},
		"no way to pay": {func(in *SettleInput) { in.PaymentMode = "cheque" }, "payment_mode"},
		"nobody paid":   {func(in *SettleInput) { in.FromID = "" }, "from_id"},
		"a long note":   {func(in *SettleInput) { in.Note = string(make([]rune, 301)) + "x" }, "note"},
	} {
		in := good
		c.edit(&in)
		if _, bad := cleanSettle(in, testNow); bad[c.field] == "" {
			t.Errorf("%s: no problem on %s (%v)", name, c.field, bad)
		}
	}
}
