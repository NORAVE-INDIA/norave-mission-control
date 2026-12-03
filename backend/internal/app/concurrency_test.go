package app_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// These tests send requests at the same moment. They prove the guessing
// budgets, single use rules and lock order hold under parallel requests, not
// only one after another.

const parallelGuesses = 10

// fire runs fn n times at once and returns every answer in call order.
func fire(n int, fn func(i int) *resp) []*resp {
	out := make([]*resp, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			out[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	return out
}

func countCodes(rs []*resp) map[int]int {
	m := map[int]int{}
	for _, r := range rs {
		m[r.code]++
	}
	return m
}

func (e *env) failedAudits(staffEmail, step string) int {
	e.t.Helper()
	// Every test email masks to the same text, so only this run's own addresses are counted.
	return e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.sign_in_failed' AND after->>'email' = $1 AND after->>'step' = $2
		AND ip <<= ($3::text || '/48')::inet`, auth.MaskEmail(staffEmail), step, e.net)
}

func (e *env) isLocked(id string) bool {
	e.t.Helper()
	return e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND locked_until > now()`, id) == 1
}

// addressLocked is one address (or one session) locked out of the account, the account itself still open.
func (e *env) addressLocked(id string) bool {
	e.t.Helper()
	return e.queryInt(`SELECT count(*) FROM admin.sign_in_tries WHERE staff_id = $1::uuid AND locked_until > now()`, id) == 1 && !e.isLocked(id)
}

// Guessing spread over many addresses (opening check 2, S14b): each address has its own five tries, the whole account
// twenty, so of 25 parallel wrong passwords from 25 addresses exactly twenty are checked and the account locks.
func TestParallelWrongPasswordsFromManyAddressesAreCappedAtTwenty(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	rs := fire(25, func(int) *resp {
		return e.newBrowser().post("/v1/auth/login", loginBody(p.email, "not-the-password-123", goodTurnstile))
	})
	for _, r := range rs {
		if r.code != 401 || r.errCode() != "INVALID_CREDENTIALS" {
			t.Fatalf("every wrong password answers 401 INVALID_CREDENTIALS: %d %s", r.code, r.body)
		}
	}
	if n := e.failedAudits(p.email, "password"); n != 20 {
		t.Fatalf("exactly twenty of 25 parallel wrong passwords may be checked, %d were", n)
	}
	if !e.isLocked(p.id) {
		t.Fatal("the account must be locked")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.locked' AND actor_id = $1::uuid`, p.id) != 1 {
		t.Fatal("the lock is audited once")
	}
	if r := e.newBrowser().post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 429 || r.errCode() != "ACCOUNT_LOCKED" {
		t.Fatalf("the right password after the burst: %d %s", r.code, r.body)
	}
}

func TestParallelWrongSignInCodesAreCappedAtFive(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	b := e.newBrowser()
	if r := b.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("login: %d %s", r.code, r.body)
	}
	rs := fire(parallelGuesses, func(int) *resp {
		return b.post("/v1/auth/login/2fa", map[string]string{"code": "000000"})
	})
	for _, r := range rs {
		switch {
		case r.code == 401 && (r.errCode() == "INVALID_CODE" || r.errCode() == "CHALLENGE_EXPIRED"):
		case r.code == 429 && r.errCode() == "ACCOUNT_LOCKED":
		default:
			t.Fatalf("unexpected answer to a wrong code: %d %s", r.code, r.body)
		}
	}
	if n := e.failedAudits(p.email, "2fa"); n != 5 {
		t.Fatalf("exactly five of %d parallel wrong codes may be checked, %d were (%v)", parallelGuesses, n, countCodes(rs))
	}
	if e.queryInt(`SELECT attempts FROM admin.mfa_challenges WHERE staff_id = $1::uuid AND purpose = 'login'`, p.id) != 5 {
		t.Fatal("the challenge allows five tries")
	}
	if !e.addressLocked(p.id) {
		t.Fatal("five wrong codes must lock this address out of the account, not the account")
	}
	if r := b.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code == 200 {
		t.Fatal("the right code must not work once the budget is spent")
	}
}

func TestParallelWrongStepUpCodesAreCappedAtFive(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer) // p.b is signed in
	rs := fire(parallelGuesses, func(int) *resp {
		return p.b.post("/v1/auth/step-up", map[string]string{"code": "000000"})
	})
	for _, r := range rs {
		switch {
		case r.code == 401 && r.errCode() == "INVALID_CODE":
		case r.code == 429 && r.errCode() == "ACCOUNT_LOCKED":
		default:
			t.Fatalf("unexpected answer to a wrong step up code: %d %s", r.code, r.body)
		}
	}
	if n := e.failedAudits(p.email, "step up"); n != 5 {
		t.Fatalf("exactly five of %d parallel wrong codes may be checked, %d were (%v)", parallelGuesses, n, countCodes(rs))
	}
	if !e.addressLocked(p.id) {
		t.Fatal("five wrong step up codes must lock this session out, not the account")
	}
	if r := p.b.post("/v1/auth/step-up", map[string]string{"code": e.nextCode(p)}); r.code != 429 || r.errCode() != "ACCOUNT_LOCKED" {
		t.Fatalf("the right code while locked: %d %s", r.code, r.body)
	}
}

func TestParallelWrongEnrolCodesAreCappedAtFive(t *testing.T) {
	e := newEnv(t)
	id, email, _, token := e.addMember(auth.RoleViewer)
	b := e.newBrowser()
	acc := b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword})
	if acc.code != 200 {
		t.Fatalf("accept: %d %s", acc.code, acc.body)
	}
	rs := fire(parallelGuesses, func(int) *resp {
		return b.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": "000000"})
	})
	for _, r := range rs {
		switch {
		case r.code == 401 && (r.errCode() == "INVALID_CODE" || r.errCode() == "CHALLENGE_EXPIRED"):
		case r.code == 429 && r.errCode() == "ACCOUNT_LOCKED":
		default:
			t.Fatalf("unexpected answer to a wrong first code: %d %s", r.code, r.body)
		}
	}
	if n := e.failedAudits(email, "enrol"); n != 5 {
		t.Fatalf("exactly five of %d parallel wrong first codes may be checked, %d were (%v)", parallelGuesses, n, countCodes(rs))
	}
	if !e.addressLocked(id) {
		t.Fatal("five wrong first codes must lock this address out, not the person")
	}
	// Starting again and skipping the code is no way around the address's lock (five wrong codes ended the first try).
	if again := b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword}); again.code == 200 {
		if r := b.post("/v1/auth/invites/"+token+"/skip-code", map[string]string{}); r.code != 429 || r.errCode() != "ACCOUNT_LOCKED" {
			t.Fatalf("skip the code while this address is locked: %d %s", r.code, r.body)
		}
	} else if again.code != 429 {
		t.Fatalf("accept again while this address is locked: %d %s", again.code, again.body)
	}
	p := &person{secret: acc.str("secret")}
	if r := b.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": e.codeNow(p)}); r.code == 200 {
		t.Fatal("the right code must not work once the budget is spent")
	}
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND status = 'invited' AND password_hash IS NULL`, id) != 1 {
		t.Fatal("nothing may be activated")
	}
}

// Two people opening the same invite at once: exactly one gets in.
func TestTwoSimultaneousAcceptsOfOneInvite(t *testing.T) {
	t.Run("two browsers each choose a password and finish", func(t *testing.T) {
		e := newEnv(t)
		id, _, _, token := e.addMember(auth.RoleViewer)
		type joiner struct {
			b      *browser
			secret string
		}
		js := make([]*joiner, 2)
		accepts := fire(2, func(i int) *resp {
			j := &joiner{b: e.newBrowser()}
			js[i] = j
			return j.b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword})
		})
		for i, r := range accepts {
			if r.code != 200 {
				t.Fatalf("accept %d: %d %s", i, r.code, r.body)
			}
			js[i].secret = r.str("secret")
		}
		finishes := fire(2, func(i int) *resp {
			code := e.codeNow(&person{secret: js[i].secret})
			return js[i].b.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": code})
		})
		ok := 0
		for _, r := range finishes {
			if r.code == 200 {
				ok++
			} else if r.code != 401 && r.code != 404 {
				t.Fatalf("the loser must get a plain refusal: %d %s", r.code, r.body)
			}
		}
		if ok != 1 {
			t.Fatalf("exactly one of two simultaneous accepts may succeed, got %d (%v)", ok, countCodes(finishes))
		}
		assertJoinedOnce(t, e, id)
	})

	t.Run("one finish sent twice at once", func(t *testing.T) {
		e := newEnv(t)
		id, _, _, token := e.addMember(auth.RoleViewer)
		b := e.newBrowser()
		acc := b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword})
		if acc.code != 200 {
			t.Fatalf("accept: %d %s", acc.code, acc.body)
		}
		code := e.codeNow(&person{secret: acc.str("secret")})
		finishes := fire(2, func(int) *resp {
			return b.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": code})
		})
		if n := countCodes(finishes)[200]; n != 1 {
			t.Fatalf("exactly one may succeed, got %d (%v)", n, countCodes(finishes))
		}
		assertJoinedOnce(t, e, id)
	})
}

// assertJoinedOnce checks the invite was spent once: one active person, ten
// recovery codes, one session, no live invite.
func assertJoinedOnce(t *testing.T, e *env, id string) {
	t.Helper()
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND status = 'active' AND totp_enabled_at IS NOT NULL`, id) != 1 {
		t.Fatal("the person should be active with 2FA on")
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.recovery_codes WHERE staff_id = $1::uuid`, id); n != 10 {
		t.Fatalf("one set of ten recovery codes, got %d", n)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.sessions WHERE staff_id = $1::uuid`, id); n != 1 {
		t.Fatalf("one session, got %d", n)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.invites WHERE staff_id = $1::uuid AND used_at IS NOT NULL`, id); n != 1 {
		t.Fatalf("the invite is spent once, got %d", n)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.enrolled' AND entity_id = $1`, id); n != 1 {
		t.Fatalf("one enrolment audited, got %d", n)
	}
}

// A TOTP code is good once for the whole account, however many requests carry it.
func TestSameTOTPCodeUsedTwiceInParallelWorksOnce(t *testing.T) {
	t.Run("twice on one sign in", func(t *testing.T) {
		e := newEnv(t)
		p := e.join(auth.RoleViewer)
		b := e.newBrowser()
		if r := b.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
			t.Fatalf("login: %d %s", r.code, r.body)
		}
		code := e.nextCode(p)
		rs := fire(2, func(int) *resp { return b.post("/v1/auth/login/2fa", map[string]string{"code": code}) })
		if n := countCodes(rs)[200]; n != 1 {
			t.Fatalf("exactly one may succeed, got %d (%v)", n, countCodes(rs))
		}
		if e.queryInt(`SELECT count(*) FROM admin.sessions WHERE staff_id = $1::uuid AND ip IS NOT NULL`, p.id) != 2 {
			t.Fatal("the joining session and exactly one new session")
		}
	})

	t.Run("a sign in and a step up at once", func(t *testing.T) {
		e := newEnv(t)
		p := e.join(auth.RoleViewer) // p.b has a session
		other := e.newBrowser()
		if r := other.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
			t.Fatalf("login: %d %s", r.code, r.body)
		}
		code := e.nextCode(p)
		rs := fire(2, func(i int) *resp {
			if i == 0 {
				return other.post("/v1/auth/login/2fa", map[string]string{"code": code})
			}
			return p.b.post("/v1/auth/step-up", map[string]string{"code": code})
		})
		if n := countCodes(rs)[200]; n != 1 {
			t.Fatalf("one code may open only one door, got %d successes (%v)", n, countCodes(rs))
		}
	})
}

// Two owners changing each other at the same moment must queue on the same
// locks in the same order. With the old order (target first, then the owners)
// each held the other's row and Postgres ended one with a deadlock error.
func TestParallelOwnerChangesNeverDeadlock(t *testing.T) {
	e := newEnv(t)
	a := e.join(auth.RoleOwner)
	b := e.join(auth.RoleOwner)

	for round := 0; round < 12; round++ {
		// Back to the starting point: both owners, signed in, fresh step up.
		e.exec(`UPDATE admin.staff_users SET role = 'owner' WHERE id = ANY($1::uuid[])`, []string{a.id, b.id})
		e.exec(`UPDATE admin.sessions SET revoked_at = NULL, revoked_reason = NULL, step_up_at = now() WHERE staff_id = ANY($1::uuid[])`, []string{a.id, b.id})
		e.clk.Advance(0)

		rs := fire(2, func(i int) *resp {
			if i == 0 {
				return a.b.patch("/v1/team/"+b.id, map[string]string{"role": "admin"})
			}
			return b.b.patch("/v1/team/"+a.id, map[string]string{"role": "admin"})
		})
		for i, r := range rs {
			if r.code >= 500 || strings.Contains(string(r.body), "deadlock") {
				t.Fatalf("round %d request %d failed: %d %s", round, i, r.code, r.body)
			}
			if r.code != 200 && r.code != 401 && r.code != 403 {
				t.Fatalf("round %d request %d: unexpected %d %s", round, i, r.code, r.body)
			}
		}
		if rs[0].code != 200 && rs[1].code != 200 {
			t.Fatalf("round %d: one change must go through: %d and %d", round, rs[0].code, rs[1].code)
		}
	}
}
