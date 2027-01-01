package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// confirmLife is how long a preview's key works.
const confirmLife = 10 * time.Minute

// confirmKeyArg is the input a Confirm tool takes back with the preview's key.
const confirmKeyArg = "confirm_key"

// inputDigest is the digest of a call's inputs without its key, so the key runs exactly what was previewed (JSON
// writes a map's keys in order, so the same inputs always give the same digest).
func inputDigest(args map[string]any) []byte {
	clean := make(map[string]any, len(args))
	for k, v := range args {
		if k != confirmKeyArg {
			clean[k] = v
		}
	}
	b, _ := json.Marshal(clean)
	sum := sha256.Sum256(b)
	return sum[:]
}

// modern reports a call on protocol 2026-07-28 or later, the only one that can carry an "input required" answer
// without a server held session.
func modern(req *sdk.CallToolRequest) bool {
	if req == nil || req.Params == nil {
		return false
	}
	v, _ := req.Params.Meta["io.modelcontextprotocol/protocolVersion"].(string)
	return v >= "2026-07-28"
}

// canShowForm reports an app that shows the person a confirm box (MCP form elicitation).
func canShowForm(req *sdk.CallToolRequest) bool {
	if !modern(req) {
		return false
	}
	caps := req.ClientCapabilities()
	return caps != nil && caps.Elicitation != nil && caps.Elicitation.Form != nil
}

// boxAnswer reads the app's confirm box: "yes" for accept with the box ticked, and otherwise what
// the app sent ("decline", "cancel" when it closed the box, "accept" without the tick, "" for nothing).
func boxAnswer(req *sdk.CallToolRequest) string {
	r, ok := req.Params.InputResponses["confirm"].(*sdk.ElicitResult)
	if !ok {
		return ""
	}
	if yes, _ := r.Content["confirm"].(bool); yes && r.Action == "accept" {
		return "yes"
	}
	return r.Action
}

var errKeySpent = plainError("This confirmation is not valid any more: it was used, ran out after 10 minutes, or the inputs changed. Call again without confirm_key for a new preview.")

// runsWithoutAsking reports an everyday change through an app whose owner turned asking off for it. A call that carries
// a key from an earlier preview still goes through the key, so a repeat never acts twice.
func runsWithoutAsking(ctx context.Context, card Card, args map[string]any) bool {
	c, ok := connFrom(ctx)
	return ok && card.Everyday && !c.AskFirst && argString(args, confirmKeyArg) == "" && (card.StillAsks == nil || !card.StillAsks(args))
}

// repeatLife is how long an adding change made at once answers a repeat of itself instead of acting again: an app
// that lost the first answer sends the same call again within moments.
const repeatLife = 2 * time.Minute

// atOnce makes an everyday change without asking, after the same checks its preview makes.
func (s *Server) atOnce(ctx context.Context, card Card, args map[string]any) (*sdk.CallToolResult, error) {
	run := func(ctx context.Context) (any, error) {
		if _, err := card.Preview(ctx, s, args); err != nil {
			return nil, err
		}
		return card.Run(ctx, s, args)
	}
	if !card.Adds || argString(args, "id") != "" {
		out, err := run(ctx)
		if err != nil {
			return nil, err
		}
		return answered(out), nil
	}
	c, _ := connFrom(ctx)
	// Its own digest, so this row can never stand for a preview's key.
	digest := sha256.Sum256(append([]byte("at once"), inputDigest(args)...))
	hash := auth.HashToken("at once " + c.ID + card.Name + string(digest[:]))
	now := s.Now()
	n, err := s.Q.ClaimMCPChange(ctx, dbq.ClaimMCPChangeParams{KeyHash: hash, ConnectionID: c.ID, Tool: card.Name, ArgsDigest: digest[:], Now: now, ExpiresAt: now.Add(repeatLife)})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		prev, err := s.Q.GetMCPConfirmResult(ctx, dbq.GetMCPConfirmResultParams{KeyHash: hash, ConnectionID: c.ID, Tool: card.Name, ArgsDigest: digest[:]})
		if err != nil {
			return nil, plainError("This same change was sent a moment ago and may still be on its way, so it was not made again. Read the record to see it before you send anything more.")
		}
		return answered(map[string]any{"already_made": true, "first_answer": json.RawMessage(prev), "next": "This same change was made a moment ago, so it was not made again. If the person wants it a second time, send it again in two minutes."}), nil
	}
	return s.keepResult(ctx, card, hash, run)
}

// keepResult runs a claimed change and keeps its answer for a repeat; a change refused before anything changed gives
// its claim back.
func (s *Server) keepResult(ctx context.Context, card Card, hash []byte, run func(context.Context) (any, error)) (*sdk.CallToolResult, error) {
	watched, changed := watchChanges(ctx)
	out, err := run(watched)
	if err != nil {
		s.giveBack(ctx, card, hash, changed, err)
		return nil, err
	}
	if b, err := json.Marshal(out); err == nil {
		if err := s.Q.SetMCPConfirmResult(ctx, dbq.SetMCPConfirmResultParams{KeyHash: hash, Result: b}); err != nil {
			slog.WarnContext(ctx, "could not keep a confirmed change's result", "tool", card.Name, "error", err)
		}
	}
	return answered(out), nil
}

// confirmed runs a Confirm tool: the first call only previews and asks; the change runs once the person said yes,
// through their app's confirm box or the preview's key.
func (s *Server) confirmed(ctx context.Context, card Card, req *sdk.CallToolRequest, args map[string]any) (*sdk.CallToolResult, error) {
	c, _ := connFrom(ctx)
	digest := inputDigest(args)
	key := argString(args, confirmKeyArg)
	fromBox := false
	if key == "" && req.Params.RequestState != "" {
		key, fromBox = req.Params.RequestState, true
	}
	if key == "" {
		return s.preview(ctx, card, req, args, c, digest)
	}
	if len(key) > 128 {
		return nil, errKeySpent
	}
	if fromBox {
		if answer := boxAnswer(req); answer != "yes" {
			// No yes in the box, a decline included: ask in the conversation instead, with the box's key. Some apps
			// cannot show the box and decline on their own (Claude Code in an editor); the owner wants a yes in the box
			// or in the conversation to count (9 Dec 2026). The key still runs only after that yes.
			slog.InfoContext(ctx, "confirm box came back without a yes, asking in the conversation", "tool", card.Name, "answer", answer)
			words, err := card.Preview(ctx, s, args)
			if err != nil {
				return nil, err
			}
			return askInChat(words+" ("+s.environment()+")", key), nil
		}
	}
	hash := auth.HashToken(key)
	n, err := s.Q.UseMCPConfirm(ctx, dbq.UseMCPConfirmParams{KeyHash: hash, ConnectionID: c.ID, Tool: card.Name, ArgsDigest: digest, Now: s.Now()})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		// A repeat of a key already used for this very call answers the first result, never acting twice.
		if prev, err := s.Q.GetMCPConfirmResult(ctx, dbq.GetMCPConfirmResultParams{KeyHash: hash, ConnectionID: c.ID, Tool: card.Name, ArgsDigest: digest}); err == nil {
			var first any
			if json.Unmarshal(prev, &first) == nil {
				return answered(first), nil // read back and written out the same way as the first answer
			}
		}
		return nil, errKeySpent
	}
	return s.keepResult(ctx, card, hash, func(ctx context.Context) (any, error) { return card.Run(ctx, s, args) })
}

// preview stores the key and asks: in the app's confirm box when it has one, else by giving the agent the key.
func (s *Server) preview(ctx context.Context, card Card, req *sdk.CallToolRequest, args map[string]any, c connection, digest []byte) (*sdk.CallToolResult, error) {
	if card.Preview == nil {
		return nil, errors.New("mcp: a Confirm tool has no preview")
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
	if err := s.Q.CreateMCPConfirm(ctx, dbq.CreateMCPConfirmParams{KeyHash: auth.HashToken(key), ConnectionID: c.ID, Tool: card.Name, ArgsDigest: digest, Preview: words, Now: now, ExpiresAt: now.Add(confirmLife)}); err != nil {
		return nil, err
	}
	if canShowForm(req) {
		return &sdk.CallToolResult{
			InputRequests: sdk.InputRequestMap{"confirm": &sdk.ElicitParams{
				Mode:    "form",
				Message: words,
				RequestedSchema: map[string]any{
					"type":       "object",
					"properties": map[string]any{"confirm": map[string]any{"type": "boolean", "title": "Go ahead", "description": "Tick to make this change."}},
					"required":   []string{"confirm"},
				},
			}},
			RequestState: key,
		}, nil
	}
	return askInChat(words, key), nil
}

// askInChat gives the agent the preview and its key, to send back once the person says yes in the conversation.
func askInChat(words, key string) *sdk.CallToolResult {
	return answered(map[string]any{
		"preview": words, confirmKeyArg: key, "expires_in_minutes": int(confirmLife.Minutes()),
		"next": "Nothing changed yet. Show the person this preview, then call again with the same inputs and confirm_key only after they say yes in this conversation.",
	})
}
