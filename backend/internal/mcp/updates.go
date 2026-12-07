package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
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
