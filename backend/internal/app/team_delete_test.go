package app_test

import (
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

func TestDeleteAMemberForGood(t *testing.T) {
	e := newEnv(t)
	owner := e.join(auth.RoleOwner)
	admin := e.join(auth.RoleAdmin)
	target := e.join(auth.RoleEditor)
	e.stepUp(owner, owner.b)
	e.stepUp(admin, admin.b)
	path := "/v1/team/" + target.id
	pw := func(p string) map[string]string { return map[string]string{"password": p} }
	rows := func() int {
		return e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid`, target.id)
	}

	if r := owner.b.call("DELETE", path, pw(testPassword)); r.code != 409 || r.errCode() != "NOT_DISABLED" {
		t.Fatalf("an active member is deleted: %d %s", r.code, r.body)
	}
	if r := owner.b.patch(path, map[string]string{"status": "disabled"}); r.code != 200 {
		t.Fatalf("disable: %d %s", r.code, r.body)
	}
	if r := admin.b.call("DELETE", path, pw(testPassword)); r.code != 403 {
		t.Fatalf("an admin deletes: %d %s", r.code, r.body)
	}
	if r := owner.b.call("DELETE", path, pw("not-the-password-123")); r.code != 422 || r.errCode() != "WRONG_PASSWORD" {
		t.Fatalf("a wrong password: %d %s", r.code, r.body)
	}
	if r := owner.b.call("DELETE", path, map[string]string{}); r.code != 400 {
		t.Fatalf("no password: %d %s", r.code, r.body)
	}
	if r := owner.b.call("DELETE", "/v1/team/"+owner.id, pw(testPassword)); r.code != 403 {
		t.Fatalf("deleting yourself: %d %s", r.code, r.body)
	}
	if rows() != 1 {
		t.Fatal("a refused delete removed the member")
	}

	if r := owner.b.call("DELETE", path, pw(testPassword)); r.code != 204 {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	if rows() != 0 {
		t.Fatal("the member is still there")
	}
	for _, table := range []string{"sessions", "mfa_challenges", "recovery_codes", "invites", "password_resets"} {
		if n := e.queryInt(`SELECT count(*) FROM admin.`+table+` WHERE staff_id = $1::uuid`, target.id); n != 0 {
			t.Errorf("%s left behind: %d", table, n)
		}
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'team.deleted' AND entity_id = $1`, target.id) != 1 {
		t.Error("the delete is not in the audit log")
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'team.deleted' AND entity_id = $1 AND (before::text ILIKE '%' || $2 || '%' OR before::text ILIKE '%argon2%')`, target.id, strings.ToLower(target.email)); n != 0 {
		t.Error("the audit entry holds the email or the password")
	}
	if r := owner.b.call("DELETE", path, pw(testPassword)); r.code != 404 {
		t.Fatalf("deleting twice: %d %s", r.code, r.body)
	}
}
