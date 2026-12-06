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

	check("razorpay without keys", razorpayRow(false, &at, nil, "", nil), StateNotSetUp, "not_set_up")
	check("razorpay failing since its last good read", razorpayRow(true, &at, &later, "Razorpay did not answer", nil), StateProblem, "not_answering")
	check("razorpay failing, never read", razorpayRow(true, nil, &at, "Wrong keys", nil), StateProblem, "not_answering")
	check("razorpay read after an old problem", razorpayRow(true, &later, &at, "old", nil), StateOK, "read")
	check("razorpay keys, never read", razorpayRow(true, nil, nil, "", nil), StateUnknown, "not_read")

	failed := &dbq.JobRunsLastRow{Job: "razorpay_settlements", StartedAt: later, Outcome: "failed"}
	check("razorpay job broke after the last good read", razorpayRow(true, &at, nil, "", failed), StateProblem, "job_failed")
	check("razorpay job broke, never read", razorpayRow(true, nil, nil, "", failed), StateProblem, "job_failed")
	check("razorpay read after the broken run", razorpayRow(true, &later, nil, "", &dbq.JobRunsLastRow{StartedAt: at, Outcome: "failed"}), StateOK, "read")

	tests := []dbq.VaultIntegrationTest{{IntegrationKey: "gmail", TestedAt: at, Ok: true}, {IntegrationKey: "groq", TestedAt: at, Ok: false}}
	check("gmail tested", testedRow("gmail", "Email", true, tests, later), StateOK, "tested_ok")
	check("groq test failed", testedRow("groq", "AI", true, tests, later), StateProblem, "tested_failed")
	check("shiprocket saved, never tested", testedRow("shiprocket", "Couriers", true, tests, later), StateUnknown, "untested")
	check("gmail passed weeks ago", testedRow("gmail", "Email", true, tests, at.Add(8*24*time.Hour)), StateUnknown, "tested_long_ago")
	check("gmail removed after a good test", testedRow("gmail", "Email", false, tests, later), StateNotSetUp, "not_set_up")
}
