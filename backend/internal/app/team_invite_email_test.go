package app_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// A new member gets their invite link by email when email is set up. When it is not, or the send fails, the
// invite still happens and the link comes back with a note to send it by hand.
func TestInviteLinkIsEmailed(t *testing.T) {
	e := newEnv(t)
	owner := e.join(auth.RoleOwner)
	e.stepUp(owner, owner.b)

	// Email set up: the link goes to the new member.
	e.mailer.set(true, nil)
	before := e.mailer.count()
	email := e.testEmail()
	r := owner.b.post("/v1/team/invites", inviteBody(email, "Test Newcomer", "editor"))
	if r.code != 201 || r.json["emailed"] != true || r.str("email_note") != "" {
		t.Fatalf("invite with email set up: %d %s", r.code, r.body)
	}
	e.ids = append(e.ids, r.str("member", "id"))
	if e.mailer.count() != before+1 {
		t.Fatalf("want one email, got %d", e.mailer.count()-before)
	}
	m := e.mailer.sent[len(e.mailer.sent)-1]
	url := r.str("invite_url")
	if m.To != email || !strings.Contains(m.Text, url) || !strings.Contains(m.HTML, url) || !strings.Contains(m.Text, owner.name+" has invited you") {
		t.Fatalf("the email should go to the new member with their link and who added them: to %s, text %q", m.To, m.Text)
	}
	if !strings.Contains(m.Text, " IST.") || strings.Contains(m.Text, "—") {
		t.Fatalf("the expiry should be in IST and the copy plain: %q", m.Text)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'team.invite_emailed' AND entity_id = $1`, r.str("member", "id")) != 1 {
		t.Fatal("the emailed invite should be audited")
	}

	// Email not set up: the invite still happens, with a note to send the link by hand.
	e.mailer.set(false, nil)
	r = owner.b.post("/v1/team/invites", inviteBody(e.testEmail(), "Test Second", "viewer"))
	if r.code != 201 || r.json["emailed"] != false || !strings.Contains(r.str("email_note"), "Email is not set up yet") {
		t.Fatalf("invite without email: %d %s", r.code, r.body)
	}
	second := r.str("member", "id")
	e.ids = append(e.ids, second)

	// The send fails: still invited, with a note, and a renewed link is emailed once email works.
	e.mailer.set(true, errors.New("network down"))
	r = owner.b.post("/v1/team/invites", inviteBody(e.testEmail(), "Test Third", "viewer"))
	if r.code != 201 || r.json["emailed"] != false || !strings.Contains(r.str("email_note"), "could not be sent") {
		t.Fatalf("invite when the send fails: %d %s", r.code, r.body)
	}
	e.ids = append(e.ids, r.str("member", "id"))

	e.mailer.set(true, nil)
	before = e.mailer.count()
	if r := owner.b.post("/v1/team/"+second+"/invite", nil); r.code != 200 || r.json["emailed"] != true {
		t.Fatalf("renewed link with email set up: %d %s", r.code, r.body)
	}
	if e.mailer.count() != before+1 {
		t.Fatal("a renewed link should be emailed too")
	}
	e.mailer.set(false, nil)
}
