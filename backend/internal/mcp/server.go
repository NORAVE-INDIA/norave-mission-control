package mcp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
)

// listTTL is how long an app may keep a tool list before asking again (plan section 4, layer 3).
const listTTL = 10 * time.Minute

// Options is what the server needs. Inner is set after the routes exist (SetInner), because the routes also hold the
// server's own Connect and Connected apps routes.
type Options struct {
	Q       *dbq.Queries
	Issuer  string // Mission Control's public address, for example https://e1upbb5jjr.norave.in
	Env     string // development, staging or production
	Version string
	Now     func() time.Time
	// TitleRoom is how many letters a page's search title may have before the store adds its ending.
	TitleRoom func(ctx context.Context) int
	// Fetch fetches the apps' client files; nil builds one with the plan's limits.
	Fetch *http.Client
	// Notify sends a note to a live room (norave-live); nil sends nothing.
	Notify func(ctx context.Context, room, topic, ref string)
	// Upload sends an inline photo to its signed upload address; nil builds one with a 30 second limit.
	Upload *http.Client
}

// Server is Mission Control's MCP server and its OAuth sign in.
type Server struct {
	Options
	inner http.Handler
	cards []Card
}

// New builds the server with every tool card.
func New(o Options) *Server {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Fetch == nil {
		o.Fetch = clientFileHTTP()
	}
	if o.Upload == nil {
		o.Upload = &http.Client{Timeout: 30 * time.Second}
	}
	o.Issuer = strings.TrimRight(o.Issuer, "/")
	return &Server{Options: o, cards: allCards()}
}

// IsLongRoute reports a tool call, which may run a route that processes a photo (finish_upload, look_fit), so the
// router gives POST /mcp the media routes' longer deadline.
func IsLongRoute(r *http.Request) bool { return r.Method == http.MethodPost && r.URL.Path == "/mcp" }

// SetInner gives the server Mission Control's own /v1 routes, which the tools call as the signed in person.
func (s *Server) SetInner(h http.Handler) { s.inner = h }

// resource is the address tokens are bound to.
func (s *Server) resource() string { return s.Issuer + "/mcp" }

// PublicRoutes are the routes outside /v1: the two metadata files, the token endpoint and /mcp itself. None uses the
// session cookie: the token endpoint checks its code or refresh token, /mcp its bearer token.
func (s *Server) PublicRoutes(r chi.Router) {
	r.Get("/.well-known/oauth-protected-resource", s.resourceMeta)
	r.Get("/.well-known/oauth-protected-resource/mcp", s.resourceMeta)
	r.Get("/.well-known/oauth-authorization-server", s.serverMeta)
	r.Post("/oauth/token", s.token)
	h := sdk.NewStreamableHTTPHandler(s.serverFor, &sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	r.Handle("/mcp", s.sameOrigin(s.bearer(h)))
	r.Get("/mcp/listen-check", s.sameOrigin(s.bearer(http.HandlerFunc(s.listenCheck))).ServeHTTP)
}

// SessionRoutes are the screens' own routes under /v1: the Connect page, the Approve page and Connected apps.
func (s *Server) SessionRoutes(r chi.Router, stepUp func(http.Handler) http.Handler) {
	r.Get("/mcp/connect", s.connectCheck)
	r.With(stepUp).Post("/mcp/connect", s.connectApprove)
	r.Post("/mcp/connect/deny", s.connectDeny)
	r.Get("/mcp/connections", s.listConnections)
	r.Delete("/mcp/connections/{id}", s.disconnect)
	r.With(stepUp).Put("/mcp/connections/{id}/ask-first", s.setAskFirst)
	r.Post("/mcp/approvals/check", s.approvalCheck)
	r.With(stepUp).Post("/mcp/approvals/approve", s.approvalApprove)
	r.Post("/mcp/approvals/cancel", s.approvalCancel)
}

// sameOrigin refuses a browser page on another site calling /mcp (DNS rebinding and cross site calls). Apps send no
// Origin at all.
func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != s.Issuer {
			httpapi.Error(w, r, http.StatusForbidden, "BAD_ORIGIN", "This address only answers apps, not other websites.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type connKey struct{}

// connection is the app a call comes through.
type connection struct {
	ID          string
	ClientID    string
	App         string
	CanChange   bool
	AskFirst    bool // false once an owner let this app make everyday changes without asking
	Fingerprint string
	Expires     time.Time // when the access token stops
}

func connFrom(ctx context.Context) (connection, bool) {
	c, ok := ctx.Value(connKey{}).(connection)
	return c, ok
}

// bearer turns the access token into the person and their connection, read fresh on every call, so a lowered role
// or a disconnected app stops at the next call. A token in the address is refused: addresses land in logs.
func (s *Server) bearer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		raw = strings.TrimSpace(raw)
		if r.URL.Query().Has("token") || r.URL.Query().Has("access_token") || !ok || raw == "" || len(raw) > 128 {
			s.unauthorized(w, r)
			return
		}
		now := s.Now()
		row, err := s.Q.GetMCPAccess(r.Context(), dbq.GetMCPAccessParams{TokenHash: auth.HashToken(raw), Now: now})
		if errors.Is(err, errNoRows) || (err == nil && row.Status != "active") {
			s.unauthorized(w, r)
			return
		}
		if err != nil {
			httpapi.Internal(w, r, err)
			return
		}
		if row.TokenUsedAt == nil {
			if err := s.Q.MarkMCPAccessUsed(r.Context(), dbq.MarkMCPAccessUsedParams{TokenHash: auth.HashToken(raw), Now: now}); err != nil {
				slog.WarnContext(r.Context(), "could not note an app's first use of its sign in", "error", err)
			}
		}
		if err := s.Q.TouchMCPConnection(r.Context(), dbq.TouchMCPConnectionParams{ID: row.ConnectionID, Now: now, Cutoff: now.Add(-time.Minute)}); err != nil {
			slog.WarnContext(r.Context(), "could not note when an app was last used", "error", err)
		}
		p := &auth.Principal{StaffID: row.StaffID, FullName: row.FullName, Email: row.Email, Role: row.Role, TwoFactorOn: row.TwoFactorOn, Partner: row.Partner}
		ctx := auth.WithPrincipal(r.Context(), p)
		ctx = context.WithValue(ctx, connKey{}, connection{ID: row.ConnectionID, ClientID: row.ClientID, App: row.AppName, CanChange: row.CanChange, AskFirst: row.AskFirst || row.Role != auth.RoleOwner, Fingerprint: row.ToolsFingerprint, Expires: row.ExpiresAt})
		ctx = audit.WithVia(audit.WithIP(ctx, logging.ClientIP(r)), row.AppName)
		logging.SetUser(ctx, p.StaffID)
		logging.AddField(ctx, "user_name", p.FullName)
		logging.AddField(ctx, "mcp_app", row.AppName)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) unauthorized(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer resource_metadata=%q`, s.Issuer+"/.well-known/oauth-protected-resource/mcp"))
	httpapi.Error(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to Mission Control from your app again.", nil)
}

// serverFor builds the MCP server for one call, holding only the tools this person and connection may use.
func (s *Server) serverFor(r *http.Request) *sdk.Server {
	outer := r.Context()
	p, _ := auth.FromContext(outer)
	c, _ := connFrom(outer)
	srv := sdk.NewServer(&sdk.Implementation{Name: "norave-mission-control", Title: "NORAVÉ Mission Control", Version: s.Version}, &sdk.ServerOptions{
		Instructions: instructions,
		// listChanged: Claude Code holds an update stream (answered at the edge) and refreshes on a "tools" note.
		Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{ListChanged: true}},
	})
	if p == nil {
		return srv
	}
	var tools []*sdk.Tool
	for _, card := range s.cards {
		if card.allowedFor(p, c.CanChange) {
			t := card.tool()
			tools = append(tools, t)
			srv.AddTool(t, s.handler(card, outer))
		}
	}
	fp := fingerprint(tools)
	srv.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			logging.AddField(outer, "mcp_method", method)
			res, err := next(ctx, method, req)
			switch {
			case method == "tools/list" && err == nil && c.Fingerprint != fp:
				// This app now holds the current list (plan section 4, layer 4).
				if err := s.Q.SetMCPToolsFingerprint(ctx, dbq.SetMCPToolsFingerprintParams{ID: c.ID, Fingerprint: fp}); err != nil {
					slog.WarnContext(ctx, "could not note which tools an app loaded", "error", err)
				}
			case method == "tools/call" && c.Fingerprint != "" && c.Fingerprint != fp:
				res, err = withToolsUpdatedNote(res, err)
			}
			// The list differs per person, so no shared cache may keep it; apps ask again after 10 minutes.
			switch v := res.(type) {
			case *sdk.ListToolsResult:
				v.TTLMs, v.CacheScope = int(listTTL.Milliseconds()), "private"
			case *sdk.DiscoverResult:
				v.TTLMs, v.CacheScope = int(listTTL.Milliseconds()), "private"
			}
			return res, err
		}
	})
	return srv
}

// callCtx keeps the SDK's cancellation but reads every value (the person, the app, the request id) from the HTTP
// request the call came in on.
type callCtx struct {
	context.Context
	values context.Context
}

func (c callCtx) Value(k any) any {
	if v := c.values.Value(k); v != nil {
		return v
	}
	return c.Context.Value(k)
}

// handler runs one tool and records the call in the audit log.
func (s *Server) handler(card Card, outer context.Context) sdk.ToolHandler {
	return func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		ctx = callCtx{Context: ctx, values: outer}
		logging.AddField(outer, "mcp_tool", card.Name)
		args := map[string]any{}
		if raw := req.Params.Arguments; len(raw) > 0 && string(raw) != "null" {
			if err := json.Unmarshal(raw, &args); err != nil {
				return failed("The arguments are not valid JSON."), nil
			}
		}
		if card.Kind == Confirm || card.Kind == Approval {
			var res *sdk.CallToolResult
			var err error
			switch {
			case card.Kind == Approval:
				res, err = s.approved(ctx, card, req, args)
			case runsWithoutAsking(outer, card, args):
				res, err = s.atOnce(ctx, card, args)
			default:
				res, err = s.confirmed(ctx, card, req, args)
			}
			s.recordCall(ctx, card, err)
			if err != nil {
				return failed(s.refusalWords(ctx, card, err)), nil
			}
			return res, nil
		}
		out, err := card.Run(ctx, s, args)
		s.recordCall(ctx, card, err)
		if err != nil {
			return failed(s.refusalWords(ctx, card, err)), nil
		}
		return answered(out), nil
	}
}

func failed(text string) *sdk.CallToolResult {
	return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: text}}}
}

// answered sends structured content and, for apps that read only text, the same as JSON text.
func answered(out any) *sdk.CallToolResult {
	if s, ok := out.(string); ok {
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: s}}}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return failed("The answer could not be written out.")
	}
	res := &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: string(b)}}}
	// Structured content must be an object (an app refused get_site part design's bare "current"); the text carries the rest.
	if len(b) > 0 && b[0] == '{' {
		res.StructuredContent = json.RawMessage(b)
	}
	return res
}

// recordCall writes one audit row per call: who, which tool, through which app, done or refused. A change also has
// its own row from the route it called, marked with the app.
func (s *Server) recordCall(ctx context.Context, card Card, callErr error) {
	p, ok := auth.FromContext(ctx)
	if !ok {
		return
	}
	c, _ := connFrom(ctx)
	outcome := "done"
	if callErr != nil {
		outcome = "refused"
	}
	err := audit.Record(ctx, s.Q, audit.Entry{
		ActorID: p.StaffID, ActorLabel: p.FullName, Action: "mcp.tool_used", Entity: "mcp_tool", EntityID: card.Name,
		After: map[string]string{"app": c.App, "outcome": outcome},
	})
	if err != nil {
		slog.WarnContext(ctx, "could not record an app's tool call", "tool", card.Name, "error", err)
	}
}

// refusal is a route's error envelope, in the screen's own words.
type refusal struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

func (e *refusal) Error() string { return e.Message }

// refusalWords is what the agent reads when a tool fails: the screen's words, the fields and, when the person's role
// may not, who may and where to do it on the screen.
func (s *Server) refusalWords(ctx context.Context, card Card, err error) string {
	var rf *refusal
	if !errors.As(err, &rf) {
		var plain plainError
		if errors.As(err, &plain) {
			return string(plain)
		}
		slog.ErrorContext(ctx, "an app's tool call failed", "tool", card.Name, "error", err)
		return "Something went wrong on our side. Please try again."
	}
	msg := rf.Message
	for k, v := range rf.Fields {
		msg += fmt.Sprintf(" %s: %s", k, v)
	}
	if rf.Status == http.StatusForbidden && rf.Code == "FORBIDDEN" {
		msg += " " + whoMay(card.Perm) + " In Mission Control: " + card.Screen
	}
	return msg
}

// plainError is a refusal the tool itself words, for the agent to pass on as it is.
type plainError string

func (e plainError) Error() string { return string(e) }

// changesKey holds, for one confirmed call, whether a change went through, so a refused call gives its key back only
// when it changed nothing.
type changesKey struct{}

func watchChanges(ctx context.Context) (context.Context, *atomic.Bool) {
	changed := new(atomic.Bool)
	return context.WithValue(ctx, changesKey{}, changed), changed
}

// giveBack frees a confirm key or approval whose change was refused before anything changed (a route's refusal or the
// tool's own), so the same yes works once the cause is fixed. A failure after a change, or one we cannot read, keeps
// it used, so nothing ever runs twice.
func (s *Server) giveBack(ctx context.Context, card Card, hash []byte, changed *atomic.Bool, err error) {
	var rf *refusal
	var plain plainError
	refusedEarly := errors.As(err, &rf) && rf.Status < http.StatusInternalServerError || errors.As(err, &plain)
	if changed.Load() || !refusedEarly {
		return
	}
	if err := s.Q.ReleaseMCPConfirm(ctx, hash); err != nil {
		slog.WarnContext(ctx, "could not give back a refused change's key", "tool", card.Name, "error", err)
	}
}

// get calls one of Mission Control's own read routes as the person on ctx.
func (s *Server) get(ctx context.Context, path string, q url.Values) (json.RawMessage, error) {
	return s.call(ctx, http.MethodGet, path, q, nil)
}

// call runs a Mission Control route in process with the person on ctx: the same permission check, validators, audit
// row and live update as the screens, without the session cookie or CSRF (the bearer token stands for both).
func (s *Server) call(ctx context.Context, method, path string, q url.Values, body any) (json.RawMessage, error) {
	return s.send(ctx, method, path, q, body, "")
}

// callOnce is call for the routes that take an Idempotency-Key (stock in, stock count), as the screens send it. A
// fresh key is right: the confirm key, or the claim in atOnce, already lets each change run once.
func (s *Server) callOnce(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	key, err := newKey()
	if err != nil {
		return nil, err
	}
	return s.send(ctx, method, path, nil, body, key)
}

// newKey is a fresh random id in the form of a UUID, for a route that keys one tap.
func newKey() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func (s *Server) send(ctx context.Context, method, path string, q url.Values, body any, key string) (json.RawMessage, error) {
	if s.inner == nil {
		return nil, errors.New("mcp: the routes are not set up")
	}
	target := "/v1" + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	var rd *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	// A fresh route context: chi would otherwise route on the outer POST /mcp request's own.
	req, err := http.NewRequestWithContext(context.WithValue(ctx, chi.RouteCtxKey, nil), method, target, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := &recorder{header: http.Header{}, code: http.StatusOK}
	s.inner.ServeHTTP(rec, req)
	if rec.code >= 400 {
		if rf := readRefusal(rec.code, rec.body.Bytes()); rf != nil {
			return nil, rf
		}
		slog.WarnContext(ctx, "a tool's call into Mission Control failed without words", "path", path, "status", rec.code)
		return nil, &refusal{Status: rec.code, Message: "Mission Control could not do this just now."}
	}
	if changed, ok := ctx.Value(changesKey{}).(*atomic.Bool); ok && method != http.MethodGet {
		changed.Store(true)
	}
	return json.RawMessage(rec.body.Bytes()), nil
}

// readRefusal reads a route's error envelope: its words, its fields, and a list in fields.items (the site's "finish
// these before publishing") written out line by line.
func readRefusal(status int, body []byte) *refusal {
	var env struct {
		Error struct {
			Code    string                     `json:"code"`
			Message string                     `json:"message"`
			Fields  map[string]json.RawMessage `json:"fields"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &env) != nil || env.Error.Message == "" {
		return nil
	}
	rf := &refusal{Status: status, Code: env.Error.Code, Message: env.Error.Message, Fields: map[string]string{}}
	for k, raw := range env.Error.Fields {
		var words string
		if json.Unmarshal(raw, &words) == nil {
			rf.Fields[k] = words
			continue
		}
		var items []struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &items) == nil {
			lines := make([]string, 0, len(items))
			for _, it := range items {
				if it.Message != "" {
					lines = append(lines, it.Message)
				}
			}
			rf.Fields[k] = strings.Join(lines, " ")
		}
	}
	return rf
}

// recorder keeps a route's answer in memory.
type recorder struct {
	header http.Header
	body   bytes.Buffer
	code   int
	wrote  bool
}

func (r *recorder) Header() http.Header { return r.header }
func (r *recorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.body.Write(b)
}
func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.code, r.wrote = code, true
	}
}
