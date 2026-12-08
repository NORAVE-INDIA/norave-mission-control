package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// handler adapts the service to HTTP.
type handler struct{ s *Service }

// dbTimeout bounds every request's database work.
const dbTimeout = 10 * time.Second

func deadline(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), dbTimeout)
}

// PublicRoutes registers the /auth routes that need no session: sign in, the
// second step, the invite endpoints and the session probe (401 when signed out).
// Paths are registered flat, so ProtectedRoutes can add its own under /auth.
func PublicRoutes(r chi.Router, s *Service) {
	h := &handler{s: s}
	lim := s.limits()
	invites := limitByIP(lim.second) // one shared counter for the three invite endpoints
	r.With(limitByIP(lim.login)).Post("/auth/login", h.login)
	r.With(limitByIP(lim.second)).Post("/auth/login/2fa", h.login2FA)
	// Face ID sign in (docs/PASSKEYS.md): no Turnstile, a passkey cannot be stuffed or guessed; limited per address.
	r.With(limitByIP(lim.login)).Post("/auth/passkey/sign-in/options", h.passkeySignInOptions)
	r.With(limitByIP(lim.second)).Post("/auth/passkey/sign-in", h.passkeySignIn)
	r.Get("/auth/session", h.session)
	r.With(invites).Get("/auth/invites/{token}", h.inviteInfo)
	r.With(invites).Post("/auth/invites/{token}/accept", h.inviteAccept)
	r.With(invites).Post("/auth/invites/{token}/2fa", h.inviteFinish)
	r.With(invites).Post("/auth/invites/{token}/skip-code", h.inviteSkipCode)
	resets := limitByIP(lim.second) // one shared counter for the forgot password endpoints
	r.With(limitByIP(lim.login)).Post("/auth/password/forgot", h.forgotPassword)
	r.With(resets).Get("/auth/password/reset/{token}", h.resetInfo)
	r.With(resets).Post("/auth/password/reset/{token}", h.resetPassword)
	// A local development run only: a browser check signs a QA account in by itself (never staging or production).
	if s.set.AllowQA {
		r.Get("/auth/qa-sign-in", h.qaSignIn)
	}
}

// qaSignIn signs this browser in as the QA account of ?as=owner (editor, viewer, finance...) and opens ?next=, a
// page of Mission Control. Only from this computer, and only with a fresh link signed by cmd/qa-link; anything else
// is not found, as if the route were not here.
func (h *handler) qaSignIn(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if !fromThisComputer(r) || !h.s.qaLinkOK(q.Get("as"), q.Get("exp"), q.Get("sig")) {
		http.NotFound(w, r)
		return
	}
	res, err := h.s.QASignIn(r.Context(), r.URL.Query().Get("as"), ClientFrom(r))
	if errors.Is(err, ErrQASignInOff) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	SetSessionCookie(w, res.Token)
	next := r.URL.Query().Get("next")
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, "\\") {
		next = "/"
	}
	http.Redirect(w, r, strings.TrimRight(h.s.set.PublicBaseURL, "/")+next, http.StatusSeeOther) //nolint:gosec // our own address plus a path checked above to start with one slash
}

// ProtectedRoutes registers the /auth routes for a signed in person. The
// caller mounts them behind RequireAuth.
func ProtectedRoutes(r chi.Router, s *Service) {
	h := &handler{s: s}
	r.Post("/auth/logout", h.logout)
	r.With(limitByIP(s.limits().second)).Post("/auth/step-up", h.stepUp)
	r.With(limitByIP(s.limits().second)).Post("/auth/step-up/passkey/options", h.passkeyStepUpOptions)
	r.With(limitByIP(s.limits().second)).Post("/auth/step-up/passkey", h.passkeyStepUp)
	// Adding a passkey adds a way in, so it needs a fresh confirmation first, like scanning a new authenticator.
	r.Get("/auth/passkeys", h.passkeys)
	r.With(limitByIP(s.limits().second), RequireStepUp(s.Now)).Post("/auth/passkeys/options", h.passkeyAddOptions)
	r.With(limitByIP(s.limits().second)).Post("/auth/passkeys", h.passkeyAdd)
	// Removing one takes a way in away from the person, so a borrowed session cannot do it unasked.
	r.With(RequireStepUp(s.Now)).Delete("/auth/passkeys/{id}", h.passkeyRemove)
	r.Get("/auth/sessions", h.sessions)
	r.Delete("/auth/sessions/{id}", h.revokeSession)
	r.Post("/auth/sessions/revoke-others", h.revokeOthers)
	r.With(RequireStepUp(s.Now)).Post("/auth/recovery-codes", h.recoveryCodes)
	// Switching the login code off or scanning a new authenticator needs a fresh confirmation first.
	r.With(limitByIP(s.limits().second), RequireStepUp(s.Now)).Post("/auth/login-code/off", h.loginCodeOff)
	r.With(limitByIP(s.limits().second), RequireStepUp(s.Now)).Post("/auth/login-code/setup", h.loginCodeSetup)
	r.With(limitByIP(s.limits().second)).Post("/auth/login-code/on", h.loginCodeOn)
	r.With(limitByIP(s.limits().second)).Post("/auth/password/change", h.changePassword)
	r.With(limitByIP(pinsLimit)).Put("/auth/pins", h.savePins)
}

type loginRequest struct {
	Email          string `json:"email" validate:"required,email,max=254"`
	Password       string `json:"password" validate:"required,max=1024"`
	TurnstileToken string `json:"turnstile_token" validate:"required,max=4096"`
}

type codeRequest struct {
	Code         string `json:"code" validate:"omitempty,max=32"`
	RecoveryCode string `json:"recovery_code" validate:"omitempty,max=32"`
	Password     string `json:"password" validate:"omitempty,max=200"`
}

type enrolCodeRequest struct {
	Code string `json:"code" validate:"required,max=32"`
}

type acceptRequest struct {
	Password string `json:"password" validate:"required,max=1024"`
}

// decode400 reads a body and answers 400 VALIDATION for bad fields.
func decode400(w http.ResponseWriter, r *http.Request, dst any) bool {
	return httpapi.DecodeStatus(w, r, dst, http.StatusBadRequest)
}

// secondFactor reads a code or recovery code body and insists on one of them.
func secondFactor(w http.ResponseWriter, r *http.Request) (SecondFactor, bool) {
	var req codeRequest
	if !decode400(w, r, &req) {
		return SecondFactor{}, false
	}
	in := SecondFactor(req)
	if in.Empty() {
		httpapi.Fail(w, r, validationProblem("code", "Enter your code."))
		return SecondFactor{}, false
	}
	return in, true
}

// mfaToken is the challenge token from the second step cookie, empty when the cookie is missing.
func mfaToken(r *http.Request) string {
	c, err := r.Cookie(MFACookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// failChallenge answers err and drops the challenge cookie when the challenge is over.
func failChallenge(w http.ResponseWriter, r *http.Request, err error) {
	var p *httpapi.Problem
	if errors.As(err, &p) && (p.Code == "CHALLENGE_EXPIRED" || p.Code == "ACCOUNT_LOCKED") {
		ClearMFACookie(w)
	}
	httpapi.Fail(w, r, err)
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decode400(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	start, err := h.s.Login(ctx, LoginInput(req), ClientFrom(r))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	token := start.Token
	if h.s.DevSkip2FA() || !start.CodeOn {
		// Login code turned off (or local development): finish the sign in now, without the code screen.
		res, err := h.s.CompleteLogin(ctx, token, SecondFactor{}, ClientFrom(r))
		if err != nil {
			failChallenge(w, r, err)
			return
		}
		SetSessionCookie(w, res.Token)
		httpapi.JSON(w, http.StatusOK, map[string]any{"next": "done", "session": res.Body})
		return
	}
	SetMFACookie(w, token)
	httpapi.JSON(w, http.StatusOK, map[string]string{"next": "2fa"})
}

func (h *handler) login2FA(w http.ResponseWriter, r *http.Request) {
	in, ok := secondFactor(w, r)
	if !ok {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.CompleteLogin(ctx, mfaToken(r), in, ClientFrom(r))
	if err != nil {
		failChallenge(w, r, err)
		return
	}
	SetSessionCookie(w, res.Token)
	ClearMFACookie(w)
	httpapi.JSON(w, http.StatusOK, res.Body)
}

func (h *handler) session(w http.ResponseWriter, r *http.Request) {
	p, ok := FromContext(r.Context())
	if !ok {
		Unauthenticated(w, r)
		return
	}
	httpapi.JSON(w, http.StatusOK, h.s.Body(p))
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	if err := h.s.Logout(ctx, p); err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	ClearSessionCookie(w)
	ClearMFACookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) inviteInfo(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	info, err := h.s.InviteInfo(ctx, chi.URLParam(r, "token"))
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, info)
}

func (h *handler) inviteAccept(w http.ResponseWriter, r *http.Request) {
	var req acceptRequest
	if !decode400(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	start, err := h.s.AcceptInvite(ctx, chi.URLParam(r, "token"), req.Password)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	if h.s.DevSkip2FA() {
		// Local development only: set the authenticator up behind the scenes and sign
		// in, so joining is the password alone. The account looks like any other.
		code, err := CurrentTOTP(start.Secret, h.s.Now())
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		res, err := h.s.FinishEnrolment(ctx, chi.URLParam(r, "token"), start.MFAToken, code, ClientFrom(r))
		if err != nil {
			failChallenge(w, r, err)
			return
		}
		SetSessionCookie(w, res.Session.Token)
		httpapi.JSON(w, http.StatusOK, map[string]any{"next": "done", "session": res.Session.Body})
		return
	}
	SetMFACookie(w, start.MFAToken)
	httpapi.JSON(w, http.StatusOK, start)
}

func (h *handler) inviteFinish(w http.ResponseWriter, r *http.Request) {
	var req enrolCodeRequest
	if !decode400(w, r, &req) {
		return
	}
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.FinishEnrolment(ctx, chi.URLParam(r, "token"), mfaToken(r), req.Code, ClientFrom(r))
	if err != nil {
		failChallenge(w, r, err)
		return
	}
	SetSessionCookie(w, res.Session.Token)
	ClearMFACookie(w)
	httpapi.JSON(w, http.StatusOK, map[string]any{"recovery_codes": res.RecoveryCodes, "session": res.Session.Body})
}

// inviteSkipCode joins without an authenticator after the person confirmed it on the
// invite page. It needs the invite link and the challenge cookie set when the password
// was chosen, so only the browser that just set the password can skip the code.
func (h *handler) inviteSkipCode(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := deadline(r)
	defer cancel()
	sess, err := h.s.SkipEnrolmentCode(ctx, chi.URLParam(r, "token"), mfaToken(r), ClientFrom(r))
	if err != nil {
		failChallenge(w, r, err)
		return
	}
	SetSessionCookie(w, sess.Token)
	ClearMFACookie(w)
	httpapi.JSON(w, http.StatusOK, map[string]any{"next": "done", "session": sess.Body})
}

func (h *handler) stepUp(w http.ResponseWriter, r *http.Request) {
	in, ok := secondFactor(w, r)
	if !ok {
		return
	}
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	until, err := h.s.StepUp(ctx, p, in)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]time.Time{"step_up_until": second(until)})
}

func (h *handler) sessions(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	items, err := h.s.ListSessions(ctx, p)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handler) revokeSession(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	id := chi.URLParam(r, "id")
	ctx, cancel := deadline(r)
	defer cancel()
	found, err := h.s.RevokeSession(ctx, p, id)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	if !found {
		httpapi.Error(w, r, http.StatusNotFound, "NOT_FOUND", "That session was not found.", nil)
		return
	}
	if id == p.SessionID {
		ClearSessionCookie(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) revokeOthers(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	n, err := h.s.RevokeOthers(ctx, p)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]int64{"revoked": n})
}

func (h *handler) recoveryCodes(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	codes, err := h.s.RenewRecoveryCodes(ctx, p)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}
