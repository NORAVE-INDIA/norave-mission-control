package app_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// mcpClientFiles answers every client file fetch with a file that names itself, as Claude's does, so the tests never
// reach claude.ai. The test client ids live under /oauth/test-, which cleanup removes.
var mcpClientFiles = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
	doc := fmt.Sprintf(`{"client_id":%q,"client_name":"Claude Test","redirect_uris":["https://claude.ai/api/mcp/auth_callback","http://localhost/callback"]}`, r.URL.String())
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(doc)), Request: r}, nil
})}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// mcpApp is one app connecting the way Claude does: PKCE, the Connect page's routes, then the token endpoint.
type mcpApp struct {
	e        *env
	clientID string
	verifier string
	access   string
	refresh  string
	caps     map[string]any // the app's capabilities; rpcCaps adds a confirm box
}

func newMCPApp(e *env) *mcpApp {
	return &mcpApp{e: e, clientID: "https://claude.ai/oauth/test-" + e.run, verifier: strings.Repeat("v", 20) + randHex(12)}
}

func (a *mcpApp) request() url.Values {
	sum := sha256.Sum256([]byte(a.verifier))
	return url.Values{
		"response_type": {"code"}, "client_id": {a.clientID}, "redirect_uri": {"https://claude.ai/api/mcp/auth_callback"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		"state": {"st-" + a.e.run}, "resource": {a.e.baseURL + "/mcp"},
	}
}

func (a *mcpApp) body(canChange bool) map[string]any {
	out := map[string]any{"can_change": canChange}
	for k, v := range a.request() {
		out[k] = v[0]
	}
	return out
}

// form posts to the token endpoint.
func (e *env) form(path string, f url.Values) *resp {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(f.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	out := &resp{code: rec.Code, body: rec.Body.Bytes(), header: rec.Header()}
	_ = json.Unmarshal(out.body, &out.json)
	return out
}

// connect approves the app as p (with a fresh code) and swaps the code for tokens.
func (a *mcpApp) connect(p *person, canChange bool) {
	e := a.e
	e.t.Helper()
	e.stepUp(p, p.b)
	ok := p.b.post("/v1/mcp/connect", a.body(canChange))
	mustCode(e.t, "approve", ok, 200, "")
	back, _ := url.Parse(ok.str("redirect"))
	code := back.Query().Get("code")
	if back.Host != "claude.ai" || code == "" || back.Query().Get("state") != "st-"+e.run || back.Query().Get("iss") != e.baseURL {
		e.t.Fatalf("redirect: %s", ok.str("redirect"))
	}
	tok := e.form("/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {a.clientID},
		"redirect_uri": {"https://claude.ai/api/mcp/auth_callback"}, "code_verifier": {a.verifier}})
	mustCode(e.t, "token", tok, 200, "")
	a.access, a.refresh = tok.str("access_token"), tok.str("refresh_token")
	if a.access == "" || a.refresh == "" || tok.header.Get("Cache-Control") != "no-store" {
		e.t.Fatalf("token answer: %s", tok.body)
	}
}

// rpc calls /mcp the 2026-07-28 way and returns the JSON-RPC answer.
func (a *mcpApp) rpc(token, method, name string, params map[string]any) *resp {
	e := a.e
	e.t.Helper()
	if params == nil {
		params = map[string]any{}
	}
	params["_meta"] = map[string]any{"io.modelcontextprotocol/protocolVersion": "2026-07-28",
		"io.modelcontextprotocol/clientInfo": map[string]string{"name": "test", "version": "1"}, "io.modelcontextprotocol/clientCapabilities": a.capsOrNone()}
	raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2026-07-28")
	req.Header.Set("Mcp-Method", method)
	req.Header.Set("X-Norave-Client-IP", e.net+"7")
	if name != "" {
		req.Header.Set("Mcp-Name", name)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	out := &resp{code: rec.Code, body: rec.Body.Bytes(), header: rec.Header()}
	_ = json.Unmarshal(out.body, &out.json)
	return out
}

func (a *mcpApp) capsOrNone() map[string]any {
	if a.caps == nil {
		return map[string]any{}
	}
	return a.caps
}

// rpcCaps calls a tool as an app that can show the person a confirm box (form elicitation), with extra params.
func (a *mcpApp) rpcCaps(token, tool string, extra map[string]any) *resp {
	a.e.t.Helper()
	a.caps = map[string]any{"elicitation": map[string]any{"form": map[string]any{}}}
	defer func() { a.caps = nil }()
	params := map[string]any{"name": tool, "arguments": map[string]any{}}
	for k, v := range extra {
		params[k] = v
	}
	r := a.rpc(token, "tools/call", tool, params)
	return r
}

func (a *mcpApp) call(token, tool string, args map[string]any) (text string, isError bool) {
	a.e.t.Helper()
	r := a.rpc(token, "tools/call", tool, map[string]any{"name": tool, "arguments": args})
	if r.code != 200 {
		a.e.t.Fatalf("%s: %d %s", tool, r.code, r.body)
	}
	res, _ := r.json["result"].(map[string]any)
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		a.e.t.Fatalf("%s: no content: %s", tool, r.body)
	}
	first, _ := content[0].(map[string]any)
	s, _ := first["text"].(string)
	isErr, _ := res["isError"].(bool)
	return s, isErr
}

// Phase 18, F1a: an app connects with OAuth on the Connect page's routes, calls tools as the person, and stops the
// moment the person disconnects it, their refresh token is used twice, or their role changes.
func TestMCPConnectAndToolsHTTP(t *testing.T) {
	e := newEnv(t)
	owner, viewer := e.join("owner"), e.join("viewer")
	a := newMCPApp(e)

	meta := e.newBrowser().get("/.well-known/oauth-authorization-server")
	mustCode(t, "server metadata", meta, 200, "")
	if meta.str("issuer") != e.baseURL || meta.json["client_id_metadata_document_supported"] != true {
		t.Fatalf("server metadata: %s", meta.body)
	}
	res := e.newBrowser().get("/.well-known/oauth-protected-resource/mcp")
	if res.str("resource") != e.baseURL+"/mcp" {
		t.Fatalf("resource metadata: %s", res.body)
	}

	check := owner.b.get("/v1/mcp/connect?" + a.request().Encode())
	mustCode(t, "check", check, 200, "")
	if check.str("app") != "Claude Test" || check.str("sends_back_to") != "claude.ai" || check.str("environment") != "Development" {
		t.Fatalf("check: %s", check.body)
	}
	bad := a.request()
	bad.Set("redirect_uri", "https://evil.example/cb")
	mustCode(t, "a foreign redirect", owner.b.get("/v1/mcp/connect?"+bad.Encode()), 400, "BAD_CONNECT_REQUEST")
	bad = a.request()
	bad.Set("client_id", "https://evil.example/client.json")
	mustCode(t, "a foreign app", owner.b.get("/v1/mcp/connect?"+bad.Encode()), 400, "BAD_CONNECT_REQUEST")
	mustCode(t, "approve without a fresh code", e.signIn(owner).post("/v1/mcp/connect", a.body(true)), 403, "STEP_UP_REQUIRED")

	a.connect(owner, true)

	// A wrong verifier spends the code; a code works only once.
	e.stepUp(owner, owner.b)
	again := owner.b.post("/v1/mcp/connect", a.body(true))
	back, _ := url.Parse(again.str("redirect"))
	code := back.Query().Get("code")
	mustCode(t, "wrong verifier", e.form("/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {a.clientID},
		"redirect_uri": {"https://claude.ai/api/mcp/auth_callback"}, "code_verifier": {strings.Repeat("w", 43)}}), 400, "")
	used := e.form("/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {a.clientID},
		"redirect_uri": {"https://claude.ai/api/mcp/auth_callback"}, "code_verifier": {a.verifier}})
	if used.code != 400 || used.str("error") != "invalid_grant" {
		t.Fatalf("a spent code: %d %s", used.code, used.body)
	}

	// No token, a made up token: refused with where to sign in.
	no := a.rpc("", "tools/list", "", nil)
	if no.code != 401 || !strings.Contains(no.header.Get("WWW-Authenticate"), "/.well-known/oauth-protected-resource/mcp") {
		t.Fatalf("no token: %d %v", no.code, no.header)
	}
	if r := a.rpc("made-up", "tools/list", "", nil); r.code != 401 {
		t.Fatalf("made up token: %d", r.code)
	}

	list := a.rpc(a.access, "tools/list", "", nil)
	mustCode(t, "tools/list", list, 200, "")
	result, _ := list.json["result"].(map[string]any)
	if result["cacheScope"] != "private" || result["ttlMs"] != float64(600000) {
		t.Errorf("the list is private and fresh for 10 minutes: %s", list.body)
	}
	for _, want := range []string{"whoami", "how_to_in_mission_control", "get_site", "search", "check_words"} {
		if !strings.Contains(string(list.body), `"name":"`+want+`"`) {
			t.Errorf("the owner's list has %s", want)
		}
	}

	who, _ := a.call(a.access, "whoami", nil)
	if !strings.Contains(who, owner.name) || !strings.Contains(who, "Look and change") || !strings.Contains(who, "Development") {
		t.Fatalf("whoami: %s", who)
	}
	how, _ := a.call(a.access, "how_to_in_mission_control", map[string]any{"task": "refund NRV-1004"})
	if !strings.Contains(how, "Cancel and refund") || !strings.Contains(how, e.baseURL+"/orders") {
		t.Fatalf("how to: %s", how)
	}
	if status, isErr := a.call(a.access, "get_site", map[string]any{"part": "status"}); isErr || !strings.Contains(status, "has_unpublished_changes") {
		t.Fatalf("get_site status: %s", status)
	}
	if words, _ := a.call(a.access, "check_words", map[string]any{"text": "Norave belts -- made in Punjab"}); !strings.Contains(words, `"fine":false`) {
		t.Fatalf("check_words: %s", words)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE actor_id = $1 AND action = 'mcp.tool_used' AND via = 'Claude Test'`, owner.id); n < 4 {
		t.Fatalf("every call is in the audit log through the app: %d rows", n)
	}

	// A viewer connects Look only and sees what a viewer may.
	va := newMCPApp(e)
	va.connect(viewer, true)
	if w, _ := va.call(va.access, "whoami", nil); !strings.Contains(w, "Look only") {
		t.Fatalf("a viewer's app is Look only whatever was asked: %s", w)
	}

	// Connected apps: the person's own, and only owners end someone else's.
	mine := viewer.b.get("/v1/mcp/connections")
	mustCode(t, "connections", mine, 200, "")
	items, _ := mine.json["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("the viewer sees their own app only: %s", mine.body)
	}
	if mine.str("address") != e.baseURL+"/mcp" {
		t.Fatalf("the list carries the address apps connect to: %s", mine.body)
	}
	mustCode(t, "viewer sees everyone", viewer.b.get("/v1/mcp/connections?everyone=1"), 403, "FORBIDDEN")
	ownerApps := owner.b.get("/v1/mcp/connections")
	ownerID := ownerApps.json["items"].([]any)[0].(map[string]any)["id"].(string)
	mustCode(t, "viewer ends the owner's app", viewer.b.del("/v1/mcp/connections/"+ownerID), 403, "FORBIDDEN")
	viewerID := items[0].(map[string]any)["id"].(string)
	mustCode(t, "viewer ends their own", viewer.b.del("/v1/mcp/connections/"+viewerID), 200, "")
	if r := va.rpc(va.access, "tools/list", "", nil); r.code != 401 {
		t.Fatalf("a disconnected app stops at once: %d", r.code)
	}

	// A lost answer: the same refresh sent again at once, its new pair never used, gets a fresh pair instead.
	lost := e.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {a.refresh}, "client_id": {a.clientID}})
	mustCode(t, "refresh", lost, 200, "")
	retry := e.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {a.refresh}, "client_id": {a.clientID}})
	mustCode(t, "refresh sent again after a lost answer", retry, 200, "")
	if r := a.rpc(lost.str("access_token"), "tools/list", "", nil); r.code != 401 {
		t.Fatalf("the lost pair is cleared: %d", r.code)
	}
	a.refresh = retry.str("refresh_token")

	// Refresh: a new pair each time; the old refresh token coming back once the new pair was used ends the app.
	old := a.refresh
	ref := e.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {old}, "client_id": {a.clientID}})
	mustCode(t, "refresh", ref, 200, "")
	fresh := ref.str("access_token")
	if r := a.rpc(fresh, "tools/list", "", nil); r.code != 200 {
		t.Fatalf("the new access token works: %d", r.code)
	}
	mustCode(t, "refresh used twice", e.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {old}, "client_id": {a.clientID}}), 400, "")
	if r := a.rpc(fresh, "tools/list", "", nil); r.code != 401 {
		t.Fatalf("a copied refresh token ends the app: %d", r.code)
	}
	news := owner.b.get("/v1/news")
	if !strings.Contains(string(news.body), "Claude Test was connected to "+owner.name) || !strings.Contains(string(news.body), "its sign in was used twice") {
		t.Fatalf("owners hear of a connected app and of one cut off: %s", news.body)
	}
	if strings.Contains(string(viewer.b.get("/v1/news").body), "was connected to") {
		t.Fatal("a viewer does not see the team's apps")
	}

	// A copy replayed within seconds looks like a lost answer, but the pair it withdrew is kept: when that pair comes
	// back, the refresh was copied, and the app is ended, the copy's new pair with it.
	ca := newMCPApp(e)
	ca.connect(owner, true)
	real := e.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {ca.refresh}, "client_id": {ca.clientID}})
	mustCode(t, "the real app refreshes", real, 200, "")
	copied := e.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {ca.refresh}, "client_id": {ca.clientID}})
	mustCode(t, "a copy replays the refresh at once", copied, 200, "")
	if r := ca.rpc(real.str("access_token"), "tools/list", "", nil); r.code != 401 {
		t.Fatalf("a withdrawn access token still works: %d", r.code)
	}
	mustCode(t, "the withdrawn refresh comes back", e.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {real.str("refresh_token")}, "client_id": {ca.clientID}}), 400, "")
	if r := ca.rpc(copied.str("access_token"), "tools/list", "", nil); r.code != 401 {
		t.Fatalf("the copy's pair outlives a withdrawn pair coming back: %d", r.code)
	}

	// A member without a login code confirms with their password instead (owner, 7 Dec 2026).
	finance := e.join("finance")
	e.exec(`UPDATE admin.staff_users SET two_factor_on = false WHERE id = $1`, finance.id)
	fb := e.newBrowser()
	if r := fb.post("/v1/auth/login", map[string]string{"email": finance.email, "password": testPassword, "turnstile_token": goodTurnstile}); r.code != 200 {
		t.Fatalf("password only sign in: %d %s", r.code, r.body)
	}
	if r := fb.post("/v1/auth/step-up", map[string]string{"password": testPassword}); r.code != 200 {
		t.Fatalf("password step up: %d %s", r.code, r.body)
	}
	fa := newMCPApp(e)
	ok := fb.post("/v1/mcp/connect", fa.body(true))
	mustCode(t, "connect with the password", ok, 200, "")
	fback, _ := url.Parse(ok.str("redirect"))
	ftok := e.form("/oauth/token", url.Values{"grant_type": {"authorization_code"}, "code": {fback.Query().Get("code")}, "client_id": {fa.clientID},
		"redirect_uri": {"https://claude.ai/api/mcp/auth_callback"}, "code_verifier": {fa.verifier}})
	mustCode(t, "token without a login code", ftok, 200, "")
	if w, _ := fa.call(ftok.str("access_token"), "whoami", nil); !strings.Contains(w, "Look and change") {
		t.Fatalf("a member without a login code connects: %s", w)
	}

	// A role change ends every app of that member, in the database.
	b := newMCPApp(e)
	b.connect(owner, false)
	e.exec(`UPDATE admin.staff_users SET role = 'editor' WHERE id = $1`, owner.id)
	if r := b.rpc(b.access, "tools/list", "", nil); r.code != 401 {
		t.Fatalf("a role change ends the member's apps: %d", r.code)
	}
}
