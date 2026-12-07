package mcp

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// partLines are the plain lines the Connect page shows for what an app may do, per part, looking and changing.
var partLines = map[string][2]string{
	"Help":          {"Answer how to do anything in Mission Control", "Answer how to do anything in Mission Control"},
	"Search":        {"Search Mission Control and read your news", "Mark your news as seen"},
	"Store content": {"Read pages and site words", "Edit pages and site words"},
}

// partOrder keeps the Connect page's lines in a steady order.
var partOrder = []string{"Help", "Search", "Store content"}

// never is what no connection can ever do, shown on the Connect page.
const never = "Refunds, the Vault, the team, keys and sign in settings stay in Mission Control."

// environment names where this Mission Control runs, as the Connect page and whoami say it.
func (s *Server) environment() string {
	switch s.Env {
	case "production":
		return "Production"
	case "staging":
		return "Staging"
	}
	return "Development"
}

// mayLines are the lines for what a person's app may do, looking or changing, built from the tool cards.
func (s *Server) mayLines(p *auth.Principal, canChange bool) []string {
	look, change := map[string]bool{}, map[string]bool{}
	for _, c := range s.cards {
		if !c.allowedFor(p, canChange) {
			continue
		}
		if c.Kind.Changes() {
			change[c.Part] = true
		} else {
			look[c.Part] = true
		}
	}
	var out []string
	for _, part := range partOrder {
		l := partLines[part]
		if change[part] && l[1] != l[0] {
			out = append(out, l[1])
		}
		if look[part] {
			out = append(out, l[0])
		}
	}
	return out
}

// mayChange reports whether a person's role can change anything at all, so their app may be Look and change. Only a
// viewer who is not a partner only looks. It follows the role, not today's tools, so an app connected now can use
// change tools added later.
func mayChange(p *auth.Principal) bool { return p.Role != auth.RoleViewer || p.Partner }

// connectCheck answers the Connect page: is this request real, which app, where it sends back, and what this person's
// app could do, looking only and looking and changing.
func (s *Server) connectCheck(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	a := authRequestFrom(r.URL.Query())
	ap, where, err := s.checkRequest(r.Context(), a)
	if err != nil {
		connectFail(w, r, err)
		return
	}
	look, both := s.mayLines(p, false), s.mayLines(p, true)
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"app": ap.Name, "sends_back_to": where, "environment": s.environment(),
		"name": p.FullName, "role": p.Role, "two_factor_on": p.TwoFactorOn,
		"look_only": look, "look_and_change": both, "can_change": mayChange(p), "never": never,
	})
}

func connectFail(w http.ResponseWriter, r *http.Request, err error) {
	var plain plainError
	if errors.As(err, &plain) {
		httpapi.Error(w, r, http.StatusBadRequest, "BAD_CONNECT_REQUEST", string(plain), nil)
		return
	}
	httpapi.Internal(w, r, err)
}

// connectApprove makes the one time sign in code after the person's fresh code (stepUp) and sends them back.
func (s *Server) connectApprove(w http.ResponseWriter, r *http.Request) {
	var in struct {
		authRequest
		CanChange bool `json:"can_change"`
	}
	if !httpapi.Decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	p, _ := auth.FromContext(ctx)
	if !p.TwoFactorOn {
		httpapi.Error(w, r, http.StatusForbidden, "LOGIN_CODE_OFF", "Turn on your login code in Account to connect an app.", nil)
		return
	}
	ap, _, err := s.checkRequest(ctx, in.authRequest)
	if err != nil {
		connectFail(w, r, err)
		return
	}
	canChange := in.CanChange && mayChange(p)
	code, err := auth.NewToken()
	if err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	now := s.Now()
	if err := s.Q.CreateMCPCode(ctx, dbq.CreateMCPCodeParams{
		CodeHash: auth.HashToken(code), StaffID: p.StaffID, ClientID: ap.ClientID, AppName: ap.Name, RedirectUri: in.RedirectURI,
		CodeChallenge: in.CodeChallenge, Resource: s.resource(), CanChange: canChange, ExpiresAt: now.Add(codeLife),
	}); err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	if err := audit.Record(ctx, s.Q, audit.Entry{
		ActorID: p.StaffID, ActorLabel: p.FullName, Action: "mcp.app_connected", Entity: "mcp_connection", EntityID: ap.Name,
		After: map[string]any{"app": ap.Name, "look_and_change": canChange},
	}); err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]string{"redirect": s.backTo(in.authRequest, url.Values{"code": {code}})})
}

// connectDeny sends the person back to the app with "denied", only for a request that checked out.
func (s *Server) connectDeny(w http.ResponseWriter, r *http.Request) {
	var in authRequest
	if !httpapi.Decode(w, r, &in) {
		return
	}
	if _, _, err := s.checkRequest(r.Context(), in); err != nil {
		connectFail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]string{"redirect": s.backTo(in, url.Values{"error": {"access_denied"}})})
}

// appItem is one connected app on Account, Connected apps.
type appItem struct {
	ID         string     `json:"id"`
	App        string     `json:"app"`
	CanChange  bool       `json:"look_and_change"`
	Connected  time.Time  `json:"connected_at"`
	LastUsed   *time.Time `json:"last_used_at"`
	PersonName string     `json:"person"`
	Yours      bool       `json:"yours"`
}

// listConnections is the person's own apps, or with ?everyone=1 every member's (owners only).
func (s *Server) listConnections(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	arg := &p.StaffID
	if r.URL.Query().Get("everyone") == "1" {
		if p.Role != auth.RoleOwner {
			httpapi.Error(w, r, http.StatusForbidden, "FORBIDDEN", "Only owners see everyone's connected apps.", nil)
			return
		}
		arg = nil
	}
	rows, err := s.Q.ListMCPConnections(r.Context(), arg)
	if err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	out := make([]appItem, 0, len(rows))
	for _, row := range rows {
		out = append(out, appItem{ID: row.ID, App: row.AppName, CanChange: row.CanChange, Connected: row.CreatedAt, LastUsed: row.LastUsedAt, PersonName: row.FullName, Yours: row.StaffID == p.StaffID})
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": out, "can_see_everyone": p.Role == auth.RoleOwner})
}

// disconnect ends an app: the person's own, or anyone's for an owner. Its tokens stop at once.
func (s *Server) disconnect(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, _ := auth.FromContext(ctx)
	id := chi.URLParam(r, "id")
	if !uuidShape.MatchString(id) {
		httpapi.Error(w, r, http.StatusNotFound, "NOT_FOUND", "This app is not connected.", nil)
		return
	}
	row, err := s.Q.GetMCPConnection(ctx, id)
	if errors.Is(err, errNoRows) || (err == nil && row.EndedAt != nil) {
		httpapi.Error(w, r, http.StatusNotFound, "NOT_FOUND", "This app is not connected.", nil)
		return
	}
	if err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	if row.StaffID != p.StaffID && p.Role != auth.RoleOwner {
		httpapi.Error(w, r, http.StatusForbidden, "FORBIDDEN", "Only owners disconnect another member's apps.", nil)
		return
	}
	if _, err := s.Q.EndMCPConnection(ctx, dbq.EndMCPConnectionParams{ID: id, Reason: "disconnected", Now: s.Now()}); err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	if err := audit.Record(ctx, s.Q, audit.Entry{
		ActorID: p.StaffID, ActorLabel: p.FullName, Action: "mcp.app_disconnected", Entity: "mcp_connection", EntityID: id,
		Before: map[string]any{"app": row.AppName},
	}); err != nil {
		slog.WarnContext(ctx, "could not record a disconnected app", "error", err)
	}
	httpapi.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}
