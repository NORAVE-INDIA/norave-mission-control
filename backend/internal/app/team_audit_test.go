package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

func inviteBody(email, name, role string) map[string]string {
	return map[string]string{"email": email, "full_name": name, "role": role}
}

func TestViewerCannotManageTheTeam(t *testing.T) {
	e := newEnv(t)
	viewer := e.join(auth.RoleViewer)

	if r := viewer.b.post("/v1/team/invites", inviteBody(e.testEmail(), "Nobody", "viewer")); r.code != 403 || r.errCode() != "FORBIDDEN" || r.str("error", "message") != "Your role does not allow this." {
		t.Fatalf("viewer inviting: %d %s", r.code, r.body)
	}
	for _, path := range []string{"/v1/team", "/v1/audit"} {
		if r := viewer.b.get(path); r.code != 403 || r.errCode() != "FORBIDDEN" {
			t.Fatalf("viewer reading %s: %d %s", path, r.code, r.body)
		}
	}
	if r := viewer.b.post("/v1/team/0190c1a2-0000-7000-8000-000000000001/invite", nil); r.code != 403 || r.errCode() != "FORBIDDEN" {
		t.Fatalf("viewer renewing an invite: %d %s", r.code, r.body)
	}
	// What a viewer may do.
	if r := viewer.b.get("/v1/system/status"); r.code != 200 || r.str("service") != "mission-control-api" {
		t.Fatalf("viewer system status: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE email LIKE $1 AND id <> $2::uuid`, e.prefix+"%@example.invalid", viewer.id) != 0 {
		t.Fatal("a refused invite must not create anyone")
	}
}

func TestInviteMembersRenewAndList(t *testing.T) {
	e := newEnv(t)
	admin := e.join(auth.RoleAdmin)
	owner := e.join(auth.RoleOwner)

	// Inviting and renewing an invite need a fresh code first, like role changes.
	probe := e.testEmail()
	if r := admin.b.post("/v1/team/invites", inviteBody(probe, "Test Probe", "viewer")); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("inviting without step up: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE email = $1`, probe) != 0 {
		t.Fatal("an invite refused for missing step up must not create anyone")
	}
	waiting, _, _, waitingToken := e.addMember(auth.RoleViewer)
	if r := admin.b.post("/v1/team/"+waiting+"/invite", nil); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("renewing without step up: %d %s", r.code, r.body)
	}
	if r := e.newBrowser().get("/v1/auth/invites/" + waitingToken); r.code != 200 {
		t.Fatalf("a renewal refused for missing step up must leave the old link working: %d", r.code)
	}
	e.stepUp(admin, admin.b)
	e.stepUp(owner, owner.b)

	email := e.testEmail()
	r := admin.b.post("/v1/team/invites", inviteBody(email, "Test Newcomer", "editor"))
	if r.code != 201 {
		t.Fatalf("invite: %d %s", r.code, r.body)
	}
	url := r.str("invite_url")
	if !strings.HasPrefix(url, e.baseURL+"/invite/") || r.str("expires_at") == "" || r.str("member", "status") != "invited" || r.str("member", "role") != "editor" {
		t.Fatalf("invite body: %s", r.body)
	}
	newID := r.str("member", "id")
	e.ids = append(e.ids, newID)
	token := strings.TrimPrefix(url, e.baseURL+"/invite/")

	// Rules.
	if r := admin.b.post("/v1/team/invites", inviteBody(email, "Again", "viewer")); r.code != 409 || r.errCode() != "ALREADY_INVITED" {
		t.Errorf("same email again: %d %s", r.code, r.body)
	}
	if r := admin.b.post("/v1/team/invites", inviteBody(strings.ToUpper(email), "Again", "viewer")); r.code != 409 {
		t.Errorf("same email in capitals: %d", r.code)
	}
	if r := admin.b.post("/v1/team/invites", inviteBody(e.testEmail(), "Wannabe Owner", "owner")); r.code != 403 || r.errCode() != "FORBIDDEN" {
		t.Errorf("an admin inviting an owner: %d %s", r.code, r.body)
	}
	if r := admin.b.post("/v1/team/invites", inviteBody("not-an-email", "X", "viewer")); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Errorf("bad email: %d %s", r.code, r.body)
	}
	if r := admin.b.post("/v1/team/invites", inviteBody(e.testEmail(), "X", "janitor")); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Errorf("bad role: %d %s", r.code, r.body)
	}
	if r := admin.b.post("/v1/team/invites", map[string]string{"email": e.testEmail(), "role": "viewer"}); r.code != 400 {
		t.Errorf("missing name: %d", r.code)
	}
	ownerEmail := e.testEmail()
	if r := owner.b.post("/v1/team/invites", inviteBody(ownerEmail, "Test Second Owner", "owner")); r.code != 201 {
		t.Errorf("an owner inviting an owner: %d %s", r.code, r.body)
	} else {
		e.ids = append(e.ids, r.str("member", "id"))
	}

	// The link works for the newcomer.
	nb := e.newBrowser()
	if r := nb.get("/v1/auth/invites/" + token); r.code != 200 || r.str("email") != email {
		t.Fatalf("newcomer opens the link: %d %s", r.code, r.body)
	}

	// A new link replaces the old one.
	rn := admin.b.post("/v1/team/"+newID+"/invite", nil)
	if rn.code != 200 || rn.str("invite_url") == url || rn.str("expires_at") == "" {
		t.Fatalf("renew: %d %s", rn.code, rn.body)
	}
	if r := nb.get("/v1/auth/invites/" + token); r.code != 404 || r.errCode() != "INVITE_REPLACED" {
		t.Errorf("the old link must stop working: %d", r.code)
	}
	newToken := strings.TrimPrefix(rn.str("invite_url"), e.baseURL+"/invite/")
	if r := nb.get("/v1/auth/invites/" + newToken); r.code != 200 {
		t.Errorf("the new link: %d", r.code)
	}
	if r := admin.b.post("/v1/team/"+admin.id+"/invite", nil); r.code != 409 || r.errCode() != "NOT_INVITED" {
		t.Errorf("renewing someone who has joined: %d %s", r.code, r.body)
	}
	if r := admin.b.post("/v1/team/0190c1a2-0000-7000-8000-0000000000ff/invite", nil); r.code != 404 {
		t.Errorf("unknown member: %d", r.code)
	}
	if r := admin.b.post("/v1/team/nope/invite", nil); r.code != 404 {
		t.Errorf("bad id: %d", r.code)
	}

	// The list is sorted by name and carries the right fields.
	l := admin.b.get("/v1/team")
	items, _ := l.json["items"].([]any)
	if l.code != 200 || len(items) < 4 {
		t.Fatalf("list: %d %s", l.code, l.body)
	}
	seen := map[string]map[string]any{}
	for _, it := range items {
		m := it.(map[string]any)
		seen[m["id"].(string)] = m
	}
	if m := seen[admin.id]; m == nil || m["two_factor"] != true || m["status"] != "active" || m["last_login_at"] == nil || m["role"] != "admin" {
		t.Errorf("the admin's own row: %v", m)
	}
	if m := seen[newID]; m == nil || m["two_factor"] != false || m["status"] != "invited" || m["last_login_at"] != nil {
		t.Errorf("the newcomer's row: %v", m)
	}
	for _, want := range []string{"Simran Dhindsa", "Akash Boparai", "Harman Dhindsa"} {
		found := false
		for _, m := range seen {
			if m["full_name"] == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%s (a real owner) should be on the list", want)
		}
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action IN ('team.invited', 'team.invite_renewed') AND actor_id = $1::uuid`, admin.id) != 2 {
		t.Error("an invite and a renewal by the admin should both be audited")
	}
}

func TestChangeRoleDisableAndEnable(t *testing.T) {
	e := newEnv(t)
	admin := e.join(auth.RoleAdmin)
	target := e.join(auth.RoleViewer)
	path := "/v1/team/" + target.id

	// Step up is demanded before anything changes.
	if r := admin.b.patch(path, map[string]string{"role": "editor"}); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("no step up: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND role = 'viewer'`, target.id) != 1 {
		t.Fatal("nothing may change without step up")
	}
	// A viewer is refused on permission before step up is even asked.
	if r := target.b.patch(path, map[string]string{"role": "owner"}); r.code != 403 || r.errCode() != "FORBIDDEN" {
		t.Fatalf("viewer patching: %d %s", r.code, r.body)
	}
	e.stepUp(admin, admin.b)

	// Validation.
	if r := admin.b.patch(path, map[string]string{}); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Errorf("empty patch: %d %s", r.code, r.body)
	}
	if r := admin.b.patch(path, map[string]string{"role": "root"}); r.code != 400 {
		t.Errorf("bad role: %d", r.code)
	}
	if r := admin.b.patch(path, map[string]string{"status": "deleted"}); r.code != 400 {
		t.Errorf("bad status: %d", r.code)
	}
	if r := admin.b.patch(path, map[string]any{"role": "editor", "password": "x"}); r.code != 400 {
		t.Errorf("unknown field: %d", r.code)
	}
	if r := admin.b.patch("/v1/team/0190c1a2-0000-7000-8000-0000000000ff", map[string]string{"role": "editor"}); r.code != 404 {
		t.Errorf("unknown member: %d", r.code)
	}

	// Rules: nobody on themself, an admin cannot make an owner.
	if r := admin.b.patch("/v1/team/"+admin.id, map[string]string{"role": "viewer"}); r.code != 422 || r.errCode() != "NOT_ON_YOURSELF" {
		t.Errorf("own role: %d %s", r.code, r.body)
	}
	if r := admin.b.patch("/v1/team/"+admin.id, map[string]string{"status": "disabled"}); r.code != 422 || r.errCode() != "NOT_ON_YOURSELF" {
		t.Errorf("disable self: %d %s", r.code, r.body)
	}
	if r := admin.b.patch(path, map[string]string{"role": "owner"}); r.code != 403 || r.errCode() != "FORBIDDEN" {
		t.Errorf("an admin making an owner: %d %s", r.code, r.body)
	}

	// Change the role: the person's sessions end and it is audited with before and after.
	r := admin.b.patch(path, map[string]string{"role": "editor"})
	if r.code != 200 || r.str("role") != "editor" || r.str("full_name") != target.name {
		t.Fatalf("role change: %d %s", r.code, r.body)
	}
	if rr := target.b.get("/v1/auth/session"); rr.code != 401 {
		t.Fatalf("a role change must end their sessions: %d", rr.code)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'team.role_changed' AND entity_id = $1 AND before->>'role' = 'viewer' AND after->>'role' = 'editor' AND actor_id = $2::uuid`, target.id, admin.id) != 1 {
		t.Fatal("the role change should be audited with before and after")
	}

	// Disable: they cannot sign in, and the list shows it.
	b := e.signIn(target)
	if r := admin.b.patch(path, map[string]string{"status": "disabled"}); r.code != 200 || r.str("status") != "disabled" {
		t.Fatalf("disable: %d %s", r.code, r.body)
	}
	if rr := b.get("/v1/auth/session"); rr.code != 401 {
		t.Fatalf("disabling ends sessions: %d", rr.code)
	}
	nb := e.newBrowser()
	if rr := nb.post("/v1/auth/login", loginBody(target.email, testPassword, goodTurnstile)); rr.code != 401 || rr.errCode() != "INVALID_CREDENTIALS" {
		t.Fatalf("a disabled person signs in: %d %s", rr.code, rr.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'team.disabled' AND entity_id = $1`, target.id) != 1 {
		t.Fatal("disabling should be audited")
	}

	// Enable: they can sign in again.
	if r := admin.b.patch(path, map[string]string{"status": "active"}); r.code != 200 || r.str("status") != "active" || r.str("role") != "editor" {
		t.Fatalf("enable: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'team.enabled' AND entity_id = $1`, target.id) != 1 {
		t.Fatal("enabling should be audited")
	}
	again := e.signIn(target)
	if r := again.get("/v1/auth/session"); r.code != 200 || r.str("user", "role") != "editor" {
		t.Fatalf("after enabling: %d %s", r.code, r.body)
	}
}

func TestOwnerRulesThroughTheAPI(t *testing.T) {
	e := newEnv(t)
	admin := e.join(auth.RoleAdmin)
	owner := e.join(auth.RoleOwner)
	other := e.join(auth.RoleOwner)
	e.stepUp(admin, admin.b)
	e.stepUp(owner, owner.b)

	// An admin cannot touch an owner.
	if r := admin.b.patch("/v1/team/"+other.id, map[string]string{"role": "admin"}); r.code != 403 || r.errCode() != "FORBIDDEN" {
		t.Fatalf("admin demoting an owner: %d %s", r.code, r.body)
	}
	if r := admin.b.patch("/v1/team/"+other.id, map[string]string{"status": "disabled"}); r.code != 403 {
		t.Fatalf("admin disabling an owner: %d %s", r.code, r.body)
	}
	if r := admin.b.post("/v1/team/"+other.id+"/invite", nil); r.code != 409 {
		t.Fatalf("renewing a joined owner: %d", r.code)
	}
	// An owner may change another owner while at least two owners stay.
	// (The three real owners are on the team, so removing one test owner leaves plenty.)
	if r := owner.b.patch("/v1/team/"+other.id, map[string]string{"role": "admin"}); r.code != 200 || r.str("role") != "admin" {
		t.Fatalf("owner demoting an owner: %d %s", r.code, r.body)
	}
	if r := owner.b.patch("/v1/team/"+other.id, map[string]string{"role": "owner"}); r.code != 200 || r.str("role") != "owner" {
		t.Fatalf("owner promoting back: %d %s", r.code, r.body)
	}
	// Nobody changes themself.
	if r := owner.b.patch("/v1/team/"+owner.id, map[string]string{"role": "admin"}); r.code != 422 || r.errCode() != "NOT_ON_YOURSELF" {
		t.Fatalf("owner on themself: %d %s", r.code, r.body)
	}
	// The real owners still count: two or more active or invited owners exist.
	if n := e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE role = 'owner' AND status IN ('active','invited')`); n < 2 {
		t.Fatalf("there must always be two owners, found %d", n)
	}
}

func TestAuditLogPageAndWhatItNeverHolds(t *testing.T) {
	e := newEnv(t)
	admin := e.join(auth.RoleAdmin)
	target := e.join(auth.RoleViewer)

	// Make a failed sign in by someone unknown, then a role change.
	unknown := e.testEmail()
	e.newBrowser().post("/v1/auth/login", loginBody(unknown, "this-password-is-secret-123", goodTurnstile))
	e.stepUp(admin, admin.b)
	if r := admin.b.patch("/v1/team/"+target.id, map[string]string{"role": "finance"}); r.code != 200 {
		t.Fatalf("role change: %d %s", r.code, r.body)
	}

	l := admin.b.get("/v1/audit?size=100")
	if l.code != 200 || l.json["page"] != float64(1) || l.json["size"] != float64(100) {
		t.Fatalf("audit: %d %s", l.code, l.body)
	}
	items, _ := l.json["items"].([]any)
	if len(items) == 0 || l.json["total"].(float64) < float64(len(items)) {
		t.Fatalf("audit items/total: %d / %v", len(items), l.json["total"])
	}
	first := items[0].(map[string]any)
	for _, k := range []string{"id", "created_at", "actor_label", "action", "entity", "entity_id", "before", "after", "ip"} {
		if _, ok := first[k]; !ok {
			t.Errorf("audit item missing %q: %v", k, first)
		}
	}
	// Newest first.
	var prev string
	for _, it := range items {
		ts := it.(map[string]any)["created_at"].(string)
		if prev != "" && ts > prev {
			t.Fatalf("audit must be newest first: %s after %s", ts, prev)
		}
		prev = ts
	}

	// Filters.
	byAction := admin.b.get("/v1/audit?action=team.role_changed&actor=" + admin.id)
	rows, _ := byAction.json["items"].([]any)
	if byAction.code != 200 || len(rows) != 1 {
		t.Fatalf("filter by action and actor: %d %s", byAction.code, byAction.body)
	}
	row := rows[0].(map[string]any)
	if row["actor_label"] != admin.name || row["entity_id"] != target.id {
		t.Fatalf("role change row: %v", row)
	}
	if b, a := row["before"].(map[string]any), row["after"].(map[string]any); b["role"] != "viewer" || a["role"] != "finance" {
		t.Fatalf("before/after: %v / %v", b, a)
	}
	if row["ip"] == "" {
		t.Error("the caller's address should be recorded")
	}
	byName := admin.b.get("/v1/audit?actor=" + strings.ReplaceAll(admin.name, " ", "%20"))
	if n := len(byName.json["items"].([]any)); byName.code != 200 || n == 0 {
		t.Fatalf("filter by name: %d %s", byName.code, byName.body)
	}
	failed := admin.b.get("/v1/audit?action=auth.sign_in_failed&size=100")
	var found bool
	for _, it := range failed.json["items"].([]any) {
		m := it.(map[string]any)
		if a, _ := m["after"].(map[string]any); a != nil && a["email"] == auth.MaskEmail(unknown) {
			found = true
			if m["actor_label"] != "unknown visitor" {
				t.Errorf("a failed sign in is by an unknown visitor: %v", m["actor_label"])
			}
		}
	}
	if !found {
		t.Error("the failed sign in with a masked email should be in the log")
	}
	if r := admin.b.get("/v1/audit?entity=staff_user&from=2000-01-01&to=2999-12-31&page=1&size=10"); r.code != 200 || len(r.json["items"].([]any)) > 10 {
		t.Errorf("entity and date filters: %d", r.code)
	}
	if r := admin.b.get("/v1/audit?from=2999-01-01"); r.code != 200 || len(r.json["items"].([]any)) != 0 || r.json["total"] != float64(0) {
		t.Errorf("an empty range gives an empty page: %s", r.body)
	}
	for _, bad := range []string{"size=37", "page=0", "page=abc", "from=yesterday", "from=2026-11-12&to=2026-11-01"} {
		if r := admin.b.get("/v1/audit?" + bad); r.code != 400 || r.errCode() != "VALIDATION" {
			t.Errorf("%s should be a validation error: %d %s", bad, r.code, r.body)
		}
	}

	// Never a password, hash, code or token in any row of these people.
	for _, needle := range []string{testPassword, "this-password-is-secret-123", "argon2id", p2(admin), p2(target)} {
		if needle == "" {
			continue
		}
		if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE coalesce(before::text,'') || coalesce(after::text,'') LIKE '%' || $1 || '%'`, needle) != 0 {
			t.Errorf("the audit log holds %q", needle)
		}
	}
	// The log is append only for the app role.
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM admin.audit_log WHERE id = -1`); err == nil {
		t.Error("the app role must not be able to delete audit rows")
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE admin.audit_log SET action = 'x' WHERE id = -1`); err == nil {
		t.Error("the app role must not be able to change audit rows")
	}
}

// p2 returns a person's 2FA secret so the test can check it never reaches the log.
func p2(p *person) string { return p.secret }

func TestResetTwoFactorFromTheCommandLine(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	b := e.signIn(p)
	oldRecovery := p.recovery[0]
	lostPhone := e.addPasskey(p, b, "Safari on iPhone")

	link, err := e.team.Reset2FA(context.Background(), e.cmdActor(), p.id)
	if err != nil {
		t.Fatal(err)
	}
	if r := b.get("/v1/auth/session"); r.code != 401 {
		t.Fatalf("a reset must end sessions: %d", r.code)
	}
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND status = 'invited' AND password_hash IS NULL AND totp_secret_enc IS NULL AND totp_enabled_at IS NULL`, p.id) != 1 {
		t.Fatal("a reset clears the password and 2FA and sets the person back to invited")
	}
	if e.queryInt(`SELECT count(*) FROM admin.recovery_codes WHERE staff_id = $1::uuid`, p.id) != 0 {
		t.Fatal("a reset removes the recovery codes")
	}
	if e.queryInt(`SELECT count(*) FROM admin.passkeys WHERE staff_id = $1::uuid`, p.id) != 0 {
		t.Fatal("a reset removes the passkeys")
	}
	nb := e.newBrowser()
	if r := nb.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 401 {
		t.Fatalf("the old password must stop working: %d", r.code)
	}
	_ = oldRecovery
	// The new link takes them through joining again.
	token := strings.TrimPrefix(link.URL, e.baseURL+"/invite/")
	acc := nb.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": "A-brand-new-password-77"})
	if acc.code != 200 || acc.str("secret") == p.secret {
		t.Fatalf("re-enrol: %d %s", acc.code, acc.body)
	}
	p.secret = acc.str("secret")
	if r := nb.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": e.codeNow(p)}); r.code != 200 {
		t.Fatalf("finish re-enrol: %d %s", r.code, r.body)
	}
	// Back in the team, the lost phone's Face ID still cannot sign in.
	if r, _ := e.passkeySignIn(lostPhone, faceID); r.code != 401 || r.errCode() != "PASSKEY_UNKNOWN" {
		t.Fatalf("a passkey from before the reset must not sign in: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.2fa_reset' AND entity_id = $1 AND actor_label LIKE 'command line (%'`, p.id) != 1 {
		t.Fatal("the reset should be audited as the command line")
	}
	// A disabled person cannot be reset.
	q := e.join(auth.RoleViewer)
	e.exec(`UPDATE admin.staff_users SET status = 'disabled' WHERE id = $1::uuid`, q.id)
	if _, err := e.team.Reset2FA(context.Background(), e.cmdActor(), q.id); err == nil {
		t.Fatal("resetting a disabled person must be refused")
	}
}
