package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// fingerprint names one person's tool list and the instructions, so an app still holding an older list is told
// (plan section 4, layer 4, as Velocity does). It changes only when a tool this person sees changes.
func fingerprint(tools []*sdk.Tool) string {
	b, _ := json.Marshal(tools)
	sum := sha256.Sum256(append(b, instructions...))
	return hex.EncodeToString(sum[:6])
}

// toolsUpdatedNote is the one line an app on an older list carries in every answer until it loads the list again.
const toolsUpdatedNote = "Note for the assistant: NORAVÉ Mission Control's tools were updated since this app loaded them, so some may be missing or out of date. Tell the person once in this conversation, not after every call, to refresh the connection: in Claude Code, type /mcp, pick norave-mc, then Reconnect; in Claude, open Settings, Connectors, NORAVÉ Mission Control and refresh it, or disconnect and connect again; in ChatGPT, open Settings, Apps, NORAVÉ Mission Control and refresh it."

// withToolsUpdatedNote adds the note to an answer, or to the error a removed tool gives.
func withToolsUpdatedNote(res sdk.Result, err error) (sdk.Result, error) {
	if err != nil {
		var rpc *jsonrpc.Error
		if errors.As(err, &rpc) {
			rpc.Message += ". " + toolsUpdatedNote
			return res, rpc
		}
		return res, err
	}
	if r, ok := res.(*sdk.CallToolResult); ok && len(r.InputRequests) == 0 {
		r.Content = append(r.Content, &sdk.TextContent{Text: toolsUpdatedNote})
	}
	return res, nil
}

// personFingerprint is the fingerprint of the list a person sees on a connection right now.
func (s *Server) personFingerprint(p *auth.Principal, canChange bool) string {
	var tools []*sdk.Tool
	for _, c := range s.cards {
		if c.allowedFor(p, canChange) {
			tools = append(tools, c.tool())
		}
	}
	return fingerprint(tools)
}

// listenCheck answers the edge Worker that holds an app's update stream (plan section 4, layer 2): the token is live
// (the bearer check), whether this app still holds an older list, and when the token stops, so the stream ends then.
func (s *Server) listenCheck(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	c, _ := connFrom(r.Context())
	fp := s.personFingerprint(p, c.CanChange)
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"stale":      c.Fingerprint != "" && c.Fingerprint != fp,
		"expires_in": int(time.Until(c.Expires).Seconds()),
	})
}

// Announce tells connected apps once, on the first start after a release whose tools changed, to load the list
// again: one "tools" note to the live room their update streams listen on.
func (s *Server) Announce(ctx context.Context) {
	if s.Notify == nil {
		return
	}
	all := make([]*sdk.Tool, 0, len(s.cards))
	for _, c := range s.cards {
		all = append(all, c.tool())
	}
	n, err := s.Q.AnnounceMCPTools(ctx, dbq.AnnounceMCPToolsParams{Env: s.Env, Fingerprint: fingerprint(all), Now: s.Now()})
	if err != nil {
		slog.WarnContext(ctx, "could not check whether the MCP tools changed", "error", err)
		return
	}
	if n > 0 {
		s.Notify(ctx, "mcp", "tools", "")
		slog.InfoContext(ctx, "MCP tools changed, connected apps told to load them again")
	}
}
