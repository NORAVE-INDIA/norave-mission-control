package system

import (
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Each service's state comes from facts already kept, and never says it is fine when it is not set up or not known.
func TestServiceRows(t *testing.T) {
	at := time.Date(2026, time.December, 6, 8, 44, 0, 0, time.UTC)
	later := at.Add(time.Hour)
	check := func(name string, r ServiceRow, state, what string) {
		t.Helper()
		if r.State != state || r.What != what {
			t.Errorf("%s: %s/%s, want %s/%s", name, r.State, r.What, state, what)
		}
	}
	check("store retrying", storeRow(&at, 2), StateProblem, "retrying")
	check("store took the last change", storeRow(&at, 0), StateOK, "sent")
	check("store never sent", storeRow(nil, 0), StateUnknown, "none_sent")

	check("storage not set up", storageRow(false, &at), StateNotSetUp, "not_set_up")
	check("storage answered", storageRow(true, &at), StateOK, "uploaded")
	check("storage, nothing uploaded", storageRow(true, nil), StateUnknown, "no_uploads")

	check("razorpay without keys", razorpayRow(false, &at, nil, ""), StateNotSetUp, "not_set_up")
	check("razorpay failing since its last good read", razorpayRow(true, &at, &later, "Razorpay did not answer"), StateProblem, "not_answering")
	check("razorpay failing, never read", razorpayRow(true, nil, &at, "Wrong keys"), StateProblem, "not_answering")
	check("razorpay read after an old problem", razorpayRow(true, &later, &at, "old"), StateOK, "read")
	check("razorpay keys, never read", razorpayRow(true, nil, nil, ""), StateUnknown, "not_read")

	tests := []dbq.VaultIntegrationTest{{IntegrationKey: "gmail", TestedAt: at, Ok: true}, {IntegrationKey: "groq", TestedAt: at, Ok: false}}
	check("gmail tested", testedRow("gmail", "Email", true, tests), StateOK, "tested_ok")
	check("groq test failed", testedRow("groq", "AI", true, tests), StateProblem, "tested_failed")
	check("shiprocket saved, never tested", testedRow("shiprocket", "Couriers", true, tests), StateUnknown, "untested")
	check("gmail removed after a good test", testedRow("gmail", "Email", false, tests), StateNotSetUp, "not_set_up")
}
