package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Approvals (Phase 18, F3a): a step the screens guard with a fresh code is a confirm whose yes comes from the NORAVÉ
// Approve page, where the same member approves it with their code (the screens' own step up, with its attempt limits
// and lockout). The change then runs with that moment as its fresh code, so the route's own step up check still
// decides. The key goes after # in the page's address, so it never reaches a server log.

var errNotApproved = plainError("Not done: the person did not approve it. Nothing changed.")

var errApprovalSpent = plainError("This approval is not open any more: it was used, the person said no, it ran out, or the inputs changed. Nothing changed. Call again without confirm_key for a new approval page.")

// approveURL is the Approve page for a key.
func (s *Server) approveURL(key string) string { return s.Issuer + "/approve#" + key }

// canOpenLink reports an app that opens a page for the person itself (MCP URL elicitation).
func canOpenLink(req *sdk.CallToolRequest) bool {
	if !modern(req) {
		return false
	}
	caps := req.ClientCapabilities()
	return caps != nil && caps.Elicitation != nil && caps.Elicitation.URL != nil
}

// approved runs an Approval tool: the first call only stores the step and gives the Approve page; the change runs once
// the person approved it there, with the key the answer carried.
func (s *Server) approved(ctx context.Context, card Card, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, error) {
	c, _ := connFrom(ctx)
	digest := inputDigest(args)
	key := argString(args, confirmKeyArg)
	fromApp := false
	if key == "" && req.Params.RequestState != "" {
		key, fromApp = req.Params.RequestState, true
	}
	if key == "" {
		return s.askApproval(ctx, card, req, args, c, digest)
	}
	if len(key) > 128 {
		return nil, errApprovalSpent
	}
	hash := auth.HashToken(key)
	now := s.Now()
	if fromApp {
		if r, ok := req.Params.InputResponses["approve"].(*sdk.ElicitResult); ok && r.Action != "accept" {
			// A no in the app closes the page's link too, so it cannot be approved later.
			if p, ok := auth.FromContext(ctx); ok {
				if _, err := s.Q.CancelMCPApproval(ctx, dbq.CancelMCPApprovalParams{KeyHash: hash, StaffID: p.StaffID, Now: now}); err != nil {
					slog.WarnContext(ctx, "could not close a declined approval", "tool", card.Name, "error", err)
				}
			}
			return nil, errNotApproved
		}
	}
	// The approval counts as the fresh code for as long as a fresh code lasts on the screens.
	at, err := s.Q.UseMCPApproval(ctx, dbq.UseMCPApprovalParams{KeyHash: hash, ConnectionID: c.ID, Tool: card.Name, ArgsDigest: digest, Now: now, FreshSince: now.Add(-auth.StepUpWindow)})
	if errors.Is(err, pgx.ErrNoRows) {
		// A repeat of a key already used for this very call answers the first result, never acting twice.
		if prev, err := s.Q.GetMCPConfirmResult(ctx, dbq.GetMCPConfirmResultParams{KeyHash: hash, ConnectionID: c.ID, Tool: card.Name, ArgsDigest: digest}); err == nil {
			var first any
			if json.Unmarshal(prev, &first) == nil {
				return answered(first), nil
			}
		}
		waiting, err := s.Q.MCPApprovalWaiting(ctx, dbq.MCPApprovalWaitingParams{KeyHash: hash, ConnectionID: c.ID, Tool: card.Name, ArgsDigest: digest, Now: s.Now()})
		if err == nil && waiting {
			return answered(map[string]any{
				"approve_url": s.approveURL(key), confirmKeyArg: key,
				"next": "Not approved yet, so nothing changed. Ask the person to open approve_url and approve it with their code; once they say it is done, call again with the same inputs and confirm_key.",
			}), nil
		}
		return nil, errApprovalSpent
	}
	if err != nil {
		return nil, err
	}
	p, ok := auth.FromContext(ctx)
	if !ok {
		return nil, errors.New("mcp: an approval without a person")
	}
	fresh := *p
	fresh.StepUpAt = &at
	run, changed := watchChanges(auth.WithPrincipal(ctx, &fresh))
	out, err := card.Run(run, s, args)
	if err != nil {
		s.giveBack(ctx, card, hash, changed, err)
		return nil, err
	}
	if b, err := json.Marshal(out); err == nil {
		if err := s.Q.SetMCPConfirmResult(ctx, dbq.SetMCPConfirmResultParams{KeyHash: hash, Result: b}); err != nil {
			slog.WarnContext(ctx, "could not keep an approved change's result", "tool", card.Name, "error", err)
		}
	}
	return answered(out), nil
}

// askApproval stores the step and gives the Approve page: opened by the app itself when it can, else as a link.
func (s *Server) askApproval(ctx context.Context, card Card, req *sdk.CallToolRequest, args map[string]any, c connection, digest []byte) (*sdk.CallToolResult, error) {
	if card.Preview == nil {
		return nil, errors.New("mcp: an Approval tool has no preview")
	}
	words, err := card.Preview(ctx, s, args)
	if err != nil {
		return nil, err
	}
	words += " (" + s.environment() + ")"
	key, err := auth.NewToken()
	if err != nil {
		return nil, err
	}
	now := s.Now()
	if err := s.Q.CreateMCPConfirm(ctx, dbq.CreateMCPConfirmParams{
		KeyHash: auth.HashToken(key), ConnectionID: c.ID, Tool: card.Name, ArgsDigest: digest, Preview: words, Now: now,
		ExpiresAt: now.Add(confirmLife), Approval: true,
	}); err != nil {
		return nil, err
	}
	if canOpenLink(req) {
		id := sha256.Sum256([]byte(key))
		return &sdk.CallToolResult{
			InputRequests: sdk.InputRequestMap{"approve": &sdk.ElicitParams{
				Mode: "url", Message: words + " Approve it with your code on the NORAVÉ page.", URL: s.approveURL(key),
				ElicitationID: hex.EncodeToString(id[:8]),
			}},
			RequestState: key,
		}, nil
	}
	return answered(map[string]any{
		"approval": words, "approve_url": s.approveURL(key), confirmKeyArg: key, "expires_in_minutes": int(confirmLife.Minutes()),
		"next": "Nothing changed yet. Ask the person to open approve_url, check the step and approve it with their code there. Once they say it is done, call again with the same inputs and confirm_key.",
	}), nil
}

// The Approve page's routes. The key comes in the body, never the address.

type approvalKey struct {
	Key string `json:"key" validate:"required,max=128"`
}

// approvalMissing is the one answer for a key that is wrong, someone else's, used or run out: nothing about whose.
func approvalMissing(w http.ResponseWriter, r *http.Request) {
	httpapi.Error(w, r, http.StatusNotFound, "APPROVAL_NOT_OPEN", "This approval is not open any more. Ask the app again for a new one.", nil)
}

func (s *Server) approvalCheck(w http.ResponseWriter, r *http.Request) {
	var in approvalKey
	if !httpapi.Decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	p, _ := auth.FromContext(ctx)
	a, err := s.Q.GetMCPApproval(ctx, dbq.GetMCPApprovalParams{KeyHash: auth.HashToken(in.Key), StaffID: p.StaffID})
	if errors.Is(err, pgx.ErrNoRows) {
		approvalMissing(w, r)
		return
	}
	if err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	// An approval works until it runs out, and once approved only while that counts as a fresh code (UseMCPApproval).
	now := s.Now()
	state := "waiting"
	switch {
	case a.UsedAt != nil:
		state = "done"
	case !now.Before(a.ExpiresAt), a.ApprovedAt != nil && now.Sub(*a.ApprovedAt) >= auth.StepUpWindow:
		state = "expired"
	case a.ApprovedAt != nil:
		state = "approved"
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"action": a.Preview, "app": a.AppName, "asked_at": a.CreatedAt, "expires_at": a.ExpiresAt, "state": state,
		"environment": s.environment(), "two_factor_on": p.TwoFactorOn,
	})
}

func (s *Server) approvalApprove(w http.ResponseWriter, r *http.Request) {
	s.approvalDecide(w, r, true)
}

func (s *Server) approvalCancel(w http.ResponseWriter, r *http.Request) {
	s.approvalDecide(w, r, false)
}

// approvalDecide records the member's yes (behind their fresh code) or no, with an audit row either way.
func (s *Server) approvalDecide(w http.ResponseWriter, r *http.Request, yes bool) {
	var in approvalKey
	if !httpapi.Decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	p, _ := auth.FromContext(ctx)
	hash := auth.HashToken(in.Key)
	a, err := s.Q.GetMCPApproval(ctx, dbq.GetMCPApprovalParams{KeyHash: hash, StaffID: p.StaffID})
	if errors.Is(err, pgx.ErrNoRows) {
		approvalMissing(w, r)
		return
	}
	if err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	var n int64
	if yes {
		n, err = s.Q.ApproveMCPApproval(ctx, dbq.ApproveMCPApprovalParams{KeyHash: hash, StaffID: p.StaffID, Now: s.Now()})
	} else {
		n, err = s.Q.CancelMCPApproval(ctx, dbq.CancelMCPApprovalParams{KeyHash: hash, StaffID: p.StaffID, Now: s.Now()})
	}
	if err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	if n == 0 {
		approvalMissing(w, r)
		return
	}
	action := "mcp.approval_cancelled"
	if yes {
		action = "mcp.approval_approved"
	}
	if err := audit.Record(ctx, s.Q, audit.Entry{
		ActorID: p.StaffID, ActorLabel: p.FullName, Action: action, Entity: "mcp_approval", EntityID: a.AppName,
		After: map[string]any{"app": a.AppName, "step": a.Preview},
	}); err != nil {
		httpapi.Internal(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"app": a.AppName, "approved": yes})
}
