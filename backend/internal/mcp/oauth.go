package mcp

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

var errNoRows = pgx.ErrNoRows

const (
	codeLife    = 60 * time.Second
	accessLife  = time.Hour
	refreshLife = 30 * 24 * time.Hour
	// refreshGrace is how soon an app may send a refresh again after losing the answer, before it counts as copied.
	refreshGrace = 10 * time.Second
	// clientFileLife is how long an app's client file is kept before it is fetched again.
	clientFileLife = 24 * time.Hour
	clientFileMax  = 64 << 10
)

// scopes: one scope for the server, and offline_access so Claude Code asks for a refresh token.
var scopes = []string{"mcp", "offline_access"}

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
}

// resourceMeta is the protected resource metadata (RFC 9728) named in every 401.
func (s *Server) resourceMeta(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600")
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"resource": s.resource(), "authorization_servers": []string{s.Issuer}, "scopes_supported": scopes,
		"bearer_methods_supported": []string{"header"}, "resource_name": "NORAVÉ Mission Control",
	})
}

// serverMeta is the authorization server metadata (RFC 8414) with the 2026-07-28 additions: client files, S256 only
// and the issuer in every answer.
func (s *Server) serverMeta(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600")
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"issuer": s.Issuer, "authorization_endpoint": s.Issuer + "/connect", "token_endpoint": s.Issuer + "/oauth/token",
		"response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported": scopes, "client_id_metadata_document_supported": true,
		"authorization_response_iss_parameter_supported": true,
	})
}

// appRedirects are the only places a sign in sends back to, beside an app on the person's own computer, and what the
// Connect page calls them.
var appRedirects = map[string]string{
	"https://claude.ai/api/mcp/auth_callback":               "claude.ai",
	"https://claude.com/api/mcp/auth_callback":              "claude.ai",
	"https://chatgpt.com/connector_platform_oauth_redirect": "ChatGPT",
}

// appHosts are the only hosts whose client files Mission Control fetches.
var appHosts = map[string]bool{"claude.ai": true, "claude.com": true, "chatgpt.com": true}

// loopback reports an app's callback on the person's own computer: http, localhost or 127.0.0.1, a port, /callback.
func loopback(u *url.URL) bool {
	return listedLoopback(u) && u.Port() != ""
}

// listedLoopback is a callback on the person's own computer as a client file lists it, port or not: Claude Code
// lists http://localhost/callback and picks a free port each time (RFC 8252).
func listedLoopback(u *url.URL) bool {
	h := u.Hostname()
	return u.Scheme == "http" && (h == "localhost" || h == "127.0.0.1") && u.Path == "/callback" &&
		u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

// sendsBackTo names where a redirect goes, or false when Mission Control never sends a sign in there.
func sendsBackTo(uri string) (string, bool) {
	if where, ok := appRedirects[uri]; ok {
		return where, true
	}
	if u, err := url.Parse(uri); err == nil && loopback(u) {
		return "this computer", true
	}
	return "", false
}

// sameRedirect: the redirect is one the app lists, the port of a callback on the person's own computer aside
// (RFC 8252: the app picks a free port each time).
func sameRedirect(listed []string, uri string) bool {
	got, err := url.Parse(uri)
	if err != nil {
		return false
	}
	for _, l := range listed {
		if l == uri {
			return true
		}
		want, err := url.Parse(l)
		if err == nil && loopback(got) && want.Scheme == "http" && want.Hostname() == got.Hostname() && want.Path == got.Path {
			return true
		}
	}
	return false
}

// clientFileHTTP fetches client files: 5 seconds, no redirects followed.
func clientFileHTTP() *http.Client {
	return &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// app is an app as Mission Control knows it.
type app struct {
	ClientID  string
	Name      string
	Redirects []string
}

var errAppUnknown = plainError("This app could not be checked. Start the connection again from the app.")

// clientFileURL checks a client_id is an https address on one of the apps' hosts.
func clientFileURL(clientID string) (*url.URL, bool) {
	u, err := url.Parse(clientID)
	if err != nil || len(clientID) > 512 || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Port() != "" ||
		!appHosts[strings.ToLower(u.Hostname())] || u.Path == "" || u.Path == "/" {
		return nil, false
	}
	return u, true
}

// appFor reads the app behind a client_id: from the cache for a day, else from its client file.
func (s *Server) appFor(ctx context.Context, clientID string) (app, error) {
	u, ok := clientFileURL(clientID)
	if !ok {
		return app{}, errAppUnknown
	}
	if row, err := s.Q.GetMCPClient(ctx, clientID); err == nil && s.Now().Sub(row.FetchedAt) < clientFileLife {
		return app{ClientID: row.ClientID, Name: row.Name, Redirects: row.RedirectUris}, nil
	} else if err != nil && !errors.Is(err, errNoRows) {
		return app{}, err
	}
	a, err := s.fetchClientFile(ctx, u)
	if err != nil {
		slog.WarnContext(ctx, "an app's client file could not be read", "client", clientID, "error", err)
		return app{}, errAppUnknown
	}
	if err := s.Q.UpsertMCPClient(ctx, dbq.UpsertMCPClientParams{ClientID: a.ClientID, Name: a.Name, RedirectUris: a.Redirects, Kind: "document", Now: s.Now()}); err != nil {
		return app{}, err
	}
	return a, nil
}

func (s *Server) fetchClientFile(ctx context.Context, u *url.URL) (app, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return app{}, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := s.Fetch.Do(req)
	if err != nil {
		return app{}, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return app{}, fmt.Errorf("client file answered %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, clientFileMax+1))
	if err != nil {
		return app{}, err
	}
	if len(b) > clientFileMax {
		return app{}, errors.New("client file is over 64 KB")
	}
	return parseClientFile(u.String(), b)
}

// parseClientFile reads a client file: its client_id must be its own address, and only redirects Mission Control
// ever sends to are kept.
func parseClientFile(addr string, b []byte) (app, error) {
	var doc struct {
		ClientID     string   `json:"client_id"`
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return app{}, fmt.Errorf("client file is not JSON: %w", err)
	}
	if doc.ClientID != addr {
		return app{}, errors.New("client file names another address")
	}
	var keep []string
	for _, r := range doc.RedirectURIs {
		u, err := url.Parse(r)
		if _, ok := sendsBackTo(r); (ok || (err == nil && listedLoopback(u))) && len(keep) < 10 {
			keep = append(keep, r)
		}
	}
	if len(keep) == 0 {
		return app{}, errors.New("client file lists no redirect Mission Control sends to")
	}
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, doc.ClientName))
	if name == "" {
		u, _ := url.Parse(addr)
		name = u.Hostname()
	}
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	return app{ClientID: addr, Name: name, Redirects: keep}, nil
}

var challengeShape = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
var verifierShape = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

// authRequest is an app's request to connect, as the Connect page passes it on.
type authRequest struct {
	ResponseType  string `json:"response_type"`
	ClientID      string `json:"client_id"`
	RedirectURI   string `json:"redirect_uri"`
	CodeChallenge string `json:"code_challenge"`
	Method        string `json:"code_challenge_method"`
	State         string `json:"state"`
	Resource      string `json:"resource"`
	Scope         string `json:"scope"`
}

func authRequestFrom(q url.Values) authRequest {
	return authRequest{
		ResponseType: q.Get("response_type"), ClientID: q.Get("client_id"), RedirectURI: q.Get("redirect_uri"),
		CodeChallenge: q.Get("code_challenge"), Method: q.Get("code_challenge_method"), State: q.Get("state"),
		Resource: q.Get("resource"), Scope: q.Get("scope"),
	}
}

var errBadRequest = plainError("This connection request is not complete or not real. Start it again from the app.")

// checkRequest validates a request to connect before anything is shown: a false request is never sent back anywhere.
func (s *Server) checkRequest(ctx context.Context, a authRequest) (app, string, error) {
	if a.ResponseType != "code" || a.Method != "S256" || !challengeShape.MatchString(a.CodeChallenge) || len(a.State) > 512 {
		return app{}, "", errBadRequest
	}
	if a.Resource != "" && strings.TrimRight(a.Resource, "/") != s.resource() {
		return app{}, "", errBadRequest
	}
	where, ok := sendsBackTo(a.RedirectURI)
	if !ok {
		return app{}, "", errBadRequest
	}
	ap, err := s.appFor(ctx, a.ClientID)
	if err != nil {
		return app{}, "", err
	}
	if !sameRedirect(ap.Redirects, a.RedirectURI) {
		return app{}, "", errBadRequest
	}
	return ap, where, nil
}

// backTo is the app's redirect with the answer, the state and the issuer (RFC 9207) added.
func (s *Server) backTo(a authRequest, add url.Values) string {
	u, _ := url.Parse(a.RedirectURI)
	q := u.Query()
	for k, v := range add {
		q[k] = v
	}
	if a.State != "" {
		q.Set("state", a.State)
	}
	q.Set("iss", s.Issuer)
	u.RawQuery = q.Encode()
	return u.String()
}

// tokenError answers the token endpoint's way (RFC 6749).
func tokenError(w http.ResponseWriter, code, why string) {
	noStore(w)
	httpapi.JSON(w, http.StatusBadRequest, map[string]string{"error": code, "error_description": why})
}

// token exchanges a sign in code, or a refresh token, for a new pair of tokens.
func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		tokenError(w, "invalid_request", "The request could not be read.")
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		s.tokenFromCode(w, r)
	case "refresh_token":
		s.tokenFromRefresh(w, r)
	default:
		tokenError(w, "unsupported_grant_type", "Only sign in codes and refresh tokens are taken.")
	}
}

func pkceMatches(verifier, challenge string) bool {
	if !verifierShape.MatchString(verifier) {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	got := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(got), []byte(challenge)) == 1
}

func (s *Server) tokenFromCode(w http.ResponseWriter, r *http.Request) {
	f := r.PostForm
	code := f.Get("code")
	if code == "" || len(code) > 128 {
		tokenError(w, "invalid_grant", "The sign in code is not valid.")
		return
	}
	ctx, now := r.Context(), s.Now()
	row, err := s.Q.UseMCPCode(ctx, dbq.UseMCPCodeParams{CodeHash: auth.HashToken(code), Now: now})
	if errors.Is(err, errNoRows) {
		tokenError(w, "invalid_grant", "The sign in code is not valid, was used already, or ran out.")
		return
	}
	if err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	if row.ClientID != f.Get("client_id") || row.RedirectUri != f.Get("redirect_uri") || !pkceMatches(f.Get("code_verifier"), row.CodeChallenge) ||
		(f.Get("resource") != "" && strings.TrimRight(f.Get("resource"), "/") != row.Resource) {
		tokenError(w, "invalid_grant", "The sign in code does not match this app.")
		return
	}
	// shortcut: the connection and its two tokens are three writes without one transaction; a failure between them
	// leaves an unused connection on Connected apps that the person can disconnect. Use a transaction if that is ever seen.
	connID, err := s.Q.CreateMCPConnection(ctx, dbq.CreateMCPConnectionParams{StaffID: row.StaffID, ClientID: row.ClientID, AppName: row.AppName, CanChange: row.CanChange, Now: now})
	if err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	s.issue(w, r, connID)
}

func (s *Server) tokenFromRefresh(w http.ResponseWriter, r *http.Request) {
	f := r.PostForm
	raw := f.Get("refresh_token")
	if raw == "" || len(raw) > 128 {
		tokenError(w, "invalid_grant", "The refresh token is not valid.")
		return
	}
	ctx, now := r.Context(), s.Now()
	hash := auth.HashToken(raw)
	row, err := s.Q.UseMCPRefresh(ctx, dbq.UseMCPRefreshParams{TokenHash: hash, Now: now})
	if errors.Is(err, errNoRows) {
		// The same refresh sent again within seconds is an app retrying an answer it lost: it gets a new pair, and the
		// lost one is withdrawn.
		if again, err := s.Q.ReplayMCPRefresh(ctx, dbq.ReplayMCPRefreshParams{TokenHash: hash, Since: now.Add(-refreshGrace)}); err == nil && again.ClientID == f.Get("client_id") {
			slog.InfoContext(ctx, "An app asked for its sign in again after a lost answer", "connection", again.ConnectionID)
			s.issue(w, r, again.ConnectionID)
			return
		}
		// A refresh token used before coming back later means it was copied: the app is ended at once.
		if connID, err := s.Q.GetMCPUsedRefresh(ctx, hash); err == nil {
			if n, err := s.Q.EndMCPConnection(ctx, dbq.EndMCPConnectionParams{ID: connID, Reason: "refresh_reused", Now: now}); err == nil && n > 0 {
				slog.WarnContext(ctx, "An app was disconnected because its sign in was used twice", "connection", connID)
			}
		}
		tokenError(w, "invalid_grant", "Sign in to Mission Control from your app again.")
		return
	}
	if err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	if row.ClientID != f.Get("client_id") {
		_, _ = s.Q.EndMCPConnection(ctx, dbq.EndMCPConnectionParams{ID: row.ConnectionID, Reason: "refresh_reused", Now: now})
		tokenError(w, "invalid_grant", "Sign in to Mission Control from your app again.")
		return
	}
	s.issue(w, r, row.ConnectionID)
}

// issue gives a connection a new access token (one hour) and refresh token (30 days).
func (s *Server) issue(w http.ResponseWriter, r *http.Request, connID string) {
	ctx, now := r.Context(), s.Now()
	access, err1 := auth.NewToken()
	refresh, err2 := auth.NewToken()
	if err := errors.Join(err1, err2); err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	for _, t := range []struct {
		raw, kind string
		life      time.Duration
	}{{access, "access", accessLife}, {refresh, "refresh", refreshLife}} {
		if err := s.Q.CreateMCPToken(ctx, dbq.CreateMCPTokenParams{TokenHash: auth.HashToken(t.raw), ConnectionID: connID, Kind: t.kind, ExpiresAt: now.Add(t.life), Now: now}); err != nil {
			httpapi.Internal(w, r, err)
			return
		}
	}
	noStore(w)
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"access_token": access, "token_type": "Bearer", "expires_in": int(accessLife.Seconds()),
		"refresh_token": refresh, "scope": strings.Join(scopes, " "),
	})
}
