package reviews

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestCheckDecision(t *testing.T) {
	seen := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name  string
		in    Decision
		field string // the field named in the problem, "" when accepted
		reply string
	}{
		{"approve", Decision{Action: "approve", Seen: seen}, "", ""},
		{"approve without photos", Decision{Action: "approve_words", Seen: seen}, "", ""},
		{"approve without the version read", Decision{Action: "approve"}, "seen", ""},
		{"hide with a listed reason", Decision{Action: "hide", Reason: "off_topic", Seen: seen}, "", ""},
		{"hide with no reason", Decision{Action: "hide", Seen: seen}, "reason", ""},
		{"hide with an unlisted reason", Decision{Action: "hide", Reason: "rude", Seen: seen}, "reason", ""},
		{"reply tidied", Decision{Action: "reply", Reply: "  Thank you, Aarav. ", Seen: seen}, "", "Thank you, Aarav."},
		{"reply without the version read", Decision{Action: "reply", Reply: "Thank you."}, "seen", ""},
		{"reply of 600 letters", Decision{Action: "reply", Reply: strings.Repeat("é", 600), Seen: seen}, "", strings.Repeat("é", 600)},
		{"reply too long", Decision{Action: "reply", Reply: strings.Repeat("a", 601), Seen: seen}, "reply", ""},
		{"an unknown action", Decision{Action: "delete", Seen: seen}, "action", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reply, err := checkDecision(c.in)
			var p *httpapi.Problem
			switch {
			case c.field == "" && err != nil:
				t.Fatalf("refused: %v", err)
			case c.field != "" && (!errors.As(err, &p) || p.Fields[c.field] == ""):
				t.Fatalf("want a problem on %s, got %v", c.field, err)
			case reply != c.reply:
				t.Fatalf("reply %q, want %q", reply, c.reply)
			}
		})
	}
}

func TestOutcome(t *testing.T) {
	waiting, five, no := "waiting", int16(5), false
	r := dbq.ReviewForDecisionRow{State: &waiting, Stars: &five, PhotosShown: &no}
	cases := []struct {
		in     Decision
		state  string
		action string
		key    string
		want   any
	}{
		{Decision{Action: "approve"}, "shown", audit.ActionReviewApproved, "photos_shown", true},
		{Decision{Action: "approve_words"}, "shown", audit.ActionReviewApproved, "photos_shown", false},
		{Decision{Action: "hide", Reason: "abuse"}, "hidden", audit.ActionReviewHidden, "hide_reason", "abuse"},
		{Decision{Action: "reply"}, "waiting", audit.ActionReviewReplied, "reply", "Thanks"},
	}
	for _, c := range cases {
		state, action, before, after := outcome(r, c.in, "Thanks", "Belt, NRV-1001")
		if state != c.state || action != c.action || after[c.key] != c.want || before["state"] != "waiting" || before["photos_shown"] != false {
			t.Errorf("%s: %s %s before %v after %v", c.in.Action, state, action, before, after)
		}
	}
}
