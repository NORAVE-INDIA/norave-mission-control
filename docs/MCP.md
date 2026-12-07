# Mission Control by MCP

Phase 18. Apps such as Claude Code, Claude and ChatGPT connect to a team member's account and act with exactly that
member's role. Plan and every decision: `norave-workspace/08-strategy/tech/S12F-MCP-PLAN.md`.

## Connecting

| App | How |
|---|---|
| Claude Code | `claude mcp add --transport http norave-mc https://<Mission Control address>/mcp`, then `/mcp` and sign in |
| Claude | Connectors, Add, Add custom connector, the same address |
| ChatGPT | Its Apps settings, the same address |

The app opens the NORAVÉ Connect page (`/connect`): sign in if needed, pick **Look only** or **Look and change**, enter a
fresh code from the authenticator app, and the app is connected. A member with the login code off cannot connect an
app. Account, Connected apps lists each app and disconnects it; owners see everyone's.

An app stops at once when the member disconnects it, changes their password, switches or resets the login code,
changes role, becomes or stops being a partner, or leaves (a database trigger, `admin.end_mcp_connections`), and when
a used refresh token comes back (it was copied).

## How it is built (`backend/internal/mcp`)

- **Protocol:** the official Go SDK, stateless, one handler for the 2026-07-28 protocol and the older ones, at `/mcp`.
- **Sign in:** OAuth 2.1 with PKCE (S256). Apps identify themselves with their published client file (claude.ai,
  claude.com and chatgpt.com only). Metadata at `/.well-known/oauth-authorization-server` and
  `/.well-known/oauth-protected-resource/mcp`; tokens at `/oauth/token`; one hour access tokens and 30 day refresh
  tokens rotated on every use, all kept only as hashes (`admin.mcp_tokens`).
- **Tools call the screens' own routes in process** as the signed in person (`Server.call`), so the permission check,
  validators, audit row and live update are the screen's own. Every call is also one `mcp.tool_used` audit row, and
  every audit row it writes says which app it came through (`admin.audit_log.via`).
- **Tool cards (`card.go`):** every tool is one `Card` with its name, title, part, permission, kind (Read, Draft,
  Confirm, Approval, Direct), what it does, when to use it, what comes back, rules, what comes next, where to do it on
  the screen, its input schema and the routes it covers. The description and the MCP hints are built from the card.
  `TestEveryCardIsComplete` refuses a card with a missing field, a description over 1,500 characters, a dash or a
  plain NORAVE.
- **Server instructions (`instructions.go`):** under 4,000 characters (Claude Code cuts at 4,096), tested.
- **What MCP never does:** `how_to_in_mission_control` answers with the exact steps from `howto_steps.json`. A
  frontend test checks every page exists and every quoted button name is on a screen.
- **Lists:** each person's tool list is filtered by role, partner flag and Look only, sent with `ttlMs` 10 minutes
  and `cacheScope` private.

## Adding a tool

1. Write its card next to the tools of its part, with every field filled; `Run` calls the route with `s.get` or
   `s.call`.
2. Add it to `allCards()` (the order apps see).
3. Run `go test ./internal/mcp ./internal/app` (the card test and the end to end test).
4. A route that is never a tool gets a `howto_steps.json` entry instead.

## Tools so far

| Part | Tools |
|---|---|
| Help | `whoami`, `how_to_in_mission_control`, `check_words` |
| Search | `search` (emails masked), `whats_new` |
| Store content | `get_site`, `site_changes`, `list_site_versions` |
