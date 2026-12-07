package auth

import (
	"net/http"
	"time"
)

// Cookie names. The __Host- prefix makes browsers insist on Secure, Path=/
// and no Domain, so a sibling site cannot set or read them. Chrome accepts
// Secure cookies on http://localhost.
const (
	SessionCookie = "__Host-mc_session"
	MFACookie     = "__Host-mc_mfa"
	// PasskeyCookie, with the purpose after it, pairs a passkey answer with its question (docs/PASSKEYS.md). One per
	// purpose, so signing in in one tab and confirming in another never take each other's question.
	PasskeyCookie = "__Host-mc_passkey_" //nolint:gosec // a cookie name, not a secret
)

// Lifetimes.
const (
	// SessionMaxAge is the absolute session length.
	SessionMaxAge = 12 * time.Hour
	// SessionIdleTimeout ends a session nobody has used for this long.
	SessionIdleTimeout = 30 * time.Minute
	// mfaCookieMaxAge is the browser side life of a sign in challenge.
	mfaCookieMaxAge = 5 * time.Minute
)

func setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

// SetSessionCookie stores the raw session token in the browser.
func SetSessionCookie(w http.ResponseWriter, token string) {
	setCookie(w, SessionCookie, token, int(SessionMaxAge.Seconds()))
}

// SetMFACookie stores the raw challenge token for the second step.
func SetMFACookie(w http.ResponseWriter, token string) {
	setCookie(w, MFACookie, token, int(mfaCookieMaxAge.Seconds()))
}

// ClearSessionCookie expires the session cookie.
func ClearSessionCookie(w http.ResponseWriter) { setCookie(w, SessionCookie, "", -1) }

// ClearMFACookie expires the challenge cookie.
func ClearMFACookie(w http.ResponseWriter) { setCookie(w, MFACookie, "", -1) }

// setPasskeyCookie stores the raw token of a passkey question for its five minutes.
func setPasskeyCookie(w http.ResponseWriter, purpose, token string) {
	setCookie(w, PasskeyCookie+purpose, token, int(passkeyLife.Seconds()))
}

// clearPasskeyCookie expires the passkey question cookie once its answer came back.
func clearPasskeyCookie(w http.ResponseWriter, purpose string) {
	setCookie(w, PasskeyCookie+purpose, "", -1)
}
