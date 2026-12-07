package mcp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/board"
)

// The team board, the QR maker, the AI settings, system health, the outbox, integrations and the audit log (Phase 18,
// F6c), through their screens' own routes. Keys, their tests and the payments switch stay on Integrations.

var getBoardCard = Card{
	Name: "get_board", Title: "Read the team board", Part: "Team", Kind: Read, Perm: auth.PermBoardView,
	Does:    "Reads the team board: every card in To do, Doing and Done, who it is for, its due day, and who cards can be for.",
	When:    "Before adding, changing or moving a card, to find its id, version and the team member's id.",
	Returns: "the cards and the people cards can be for; can_change on each card says whether the person may change it.",
	Next:    "save_board_card, move_board_card or remove_board_card.",
	Screen:  "Board.",
	Input:   object(nil, map[string]any{}),
	Covers:  []string{"GET /board"},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		return s.get(ctx, "/board", nil)
	},
}

// boardCardNow reads one card the person may change from the board.
func boardCardNow(ctx context.Context, s *Server, args map[string]any) (string, board.Card, error) {
	id, err := idArg(args, "id", "card")
	if err != nil {
		return "", board.Card{}, err
	}
	raw, err := s.get(ctx, "/board", nil)
	if err != nil {
		return "", board.Card{}, err
	}
	var b board.Board
	if err := json.Unmarshal(raw, &b); err != nil {
		return "", board.Card{}, err
	}
	i := slices.IndexFunc(b.Cards, func(c board.Card) bool { return c.ID == id })
	if i < 0 {
		return "", board.Card{}, plainError("No card on the board has this id; get_board lists them.")
	}
	if !b.Cards[i].CanChange {
		return "", board.Card{}, plainError("Only the person who made the card, the person it is for, owners and admins change it.")
	}
	if _, err := versionOf(args, b.Cards[i].Version, "get_board"); err != nil {
		return "", board.Card{}, err
	}
	return id, b.Cards[i], nil
}

var boardLanes = []string{board.LaneTodo, board.LaneDoing, board.LaneDone}

var saveBoardCardCard = Card{
	Name: "save_board_card", Title: "Add or change a board card", Part: "Team", Kind: Direct, Perm: auth.PermBoardUse,
	Does:    "Adds a card to the team board, or changes one: what is to be done, a note, who it is for, its due day and a Mission Control link.",
	When:    "New: fields with the title. A change: id, its version from get_board and only the fields that change. Moving between lanes is move_board_card.",
	Returns: "the board as it now stands.",
	Rules:   "Every role but viewer adds cards; a card is changed by who made it, who it is for, owners and admins.",
	Screen:  "Board, Add a card, or open a card.",
	Input: object([]string{"fields"}, map[string]any{
		"id":      text("A change: the card's id.", 36),
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "A change: the version get_board gave."},
		"fields":  map[string]any{"type": "object", "description": "title, note, lane (todo, doing or done; new cards only), for_id (a team member's id from get_board people, or empty), due_on (YYYY-MM-DD or empty), link (a Mission Control page like /orders?order=…)."},
	}),
	Covers: []string{"GET /board", "POST /board/cards", "PUT /board/cards/{id}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		fields, _ := args["fields"].(map[string]any)
		if len(fields) == 0 {
			return nil, plainError("Send fields: title, note, lane, for_id, due_on, link; for a change only what changes.")
		}
		if _, ok := fields["version"]; ok {
			return nil, plainError("version is set by this tool; leave it out of fields.")
		}
		if _, ok := fields["lane"]; ok && argString(args, "id") != "" {
			return nil, plainError("A card changes lane with move_board_card; leave lane out of a change.")
		}
		merged := maps.Clone(fields)
		id := ""
		if argString(args, "id") != "" {
			var now board.Card
			var err error
			if id, now, err = boardCardNow(ctx, s, args); err != nil {
				return nil, err
			}
			was := board.Input{Version: now.Version, Title: now.Title, Note: now.Note, Lane: now.Lane, ForID: now.ForID, DueOn: now.DueOn, Link: now.Link}
			if merged, err = asMap(was); err != nil {
				return nil, err
			}
			maps.Copy(merged, fields)
		}
		in, err := strictForm[board.Input](merged, "card")
		if err != nil {
			return nil, err
		}
		if id == "" {
			return s.call(ctx, http.MethodPost, "/board/cards", nil, in)
		}
		return s.call(ctx, http.MethodPut, "/board/cards/"+id, nil, in)
	},
}

var moveBoardCardCard = Card{
	Name: "move_board_card", Title: "Move a board card", Part: "Team", Kind: Direct, Perm: auth.PermBoardUse,
	Does:    "Moves a card on the team board to To do, Doing or Done.",
	When:    "get_board gives the card's id and version.",
	Returns: "the board as it now stands.",
	Screen:  "Board, drag the card, or its Move.",
	Input: object([]string{"id", "version", "lane"}, map[string]any{
		"id":      text("The card's id.", 36),
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "The version get_board gave."},
		"lane":    map[string]any{"type": "string", "enum": boardLanes, "description": "Where it goes."},
	}),
	Covers: []string{"GET /board", "POST /board/cards/{id}/move"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		lane := trimmed(args, "lane")
		if !slices.Contains(boardLanes, lane) {
			return nil, plainError("lane is todo, doing or done.")
		}
		id, now, err := boardCardNow(ctx, s, args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/board/cards/"+id+"/move", nil, map[string]any{"version": now.Version, "lane": lane})
	},
}

var removeBoardCardCard = Card{
	Name: "remove_board_card", Title: "Remove a board card", Part: "Team", Kind: Confirm, Perm: auth.PermBoardUse,
	Does:    "Takes a card off the team board.",
	When:    "For a card made by mistake or no longer needed; a finished one moves to Done instead. get_board gives its id and version.",
	Returns: "the board as it now stands.",
	Screen:  "Board, open the card, Remove.",
	Input: object([]string{"id", "version"}, map[string]any{
		"id":      text("The card's id.", 36),
		"version": map[string]any{"type": "integer", "minimum": 1, "description": "The version get_board gave."},
	}),
	Covers: []string{"GET /board", "POST /board/cards/{id}/remove"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		_, c, err := boardCardNow(ctx, s, args)
		if err != nil {
			return "", err
		}
		return "Take the card \"" + c.Title + "\" off the board.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, c, err := boardCardNow(ctx, s, args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/board/cards/"+id+"/remove", nil, map[string]any{"version": c.Version})
	},
}

var qrLinkCard = Card{
	Name: "qr_link", Title: "Make a QR code", Part: "Team", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Gives the Mission Control link that makes a QR code for a store page, to print or share as a picture.",
	When:    "address is a store path like /collections/hats, or the store's full address. Give the person the link to open in their signed in browser.",
	Returns: "the link; it opens the QR code as a PNG picture or an SVG drawing.",
	Screen:  "Tools, QR code.",
	Input: object([]string{"address"}, map[string]any{
		"address": text("The store page, like /collections/hats.", 500),
		"format":  map[string]any{"type": "string", "enum": []string{"png", "svg"}, "description": "png when left out; svg for print."},
	}),
	Covers: []string{"GET /tools/qr"},
	Run: func(_ context.Context, s *Server, args map[string]any) (any, error) {
		address := trimmed(args, "address")
		if !strings.HasPrefix(address, "/") && !strings.HasPrefix(address, "https://") {
			return nil, plainError("address is a store path starting with /, or the store's https address.")
		}
		format := trimmed(args, "format")
		if format == "" {
			format = "png"
		}
		if format != "png" && format != "svg" {
			return nil, plainError("format is png or svg.")
		}
		q := url.Values{"address": {address}, "format": {format}}
		return map[string]any{"link": s.Issuer + "/v1/tools/qr?" + q.Encode(), "next": "Give the person this link to open in their signed in browser."}, nil
	},
}

var aiViews = map[string]moneyView{
	"bots":   {"/ai/bots", nil, "AI bots"},
	"models": {"/ai/models", nil, "AI bots, Models"},
	"ready":  {"/ai", nil, "the SEO boxes' Write with AI"},
}

var getAISettingsCard = Card{
	Name: "get_ai_settings", Title: "Read the AI settings", Part: "Team", Kind: Read, Perm: auth.PermCatalogView,
	Does:    "Reads Mission Control's AI bots with their prompts and whether each is on, the models each job uses, or whether Write with AI is ready.",
	When:    "view bots, models or ready (ready is for people who edit the catalog). Read a bot before set_ai_bot.",
	Returns: "what the AI bots screen shows.",
	Screen:  "AI bots.",
	Input: object([]string{"view"}, map[string]any{
		"view": map[string]any{"type": "string", "enum": slices.Sorted(maps.Keys(aiViews)), "description": "What to read."},
	}),
	Covers: []string{"GET /ai/bots", "GET /ai/models", "GET /ai"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		v, ok := aiViews[trimmed(args, "view")]
		if !ok {
			return nil, plainError("view is bots, models or ready.")
		}
		return s.get(ctx, v.path, nil)
	},
}

var setAIBotCard = Card{
	Name: "set_ai_bot", Title: "Change an AI bot", Part: "Team", Kind: Confirm, Perm: auth.PermAIManage,
	Does:    "Changes one of Mission Control's AI bots: its prompt, switching it on or off, or putting its prompt back as built.",
	When:    "get_ai_settings bots gives each bot's key, prompt and the fields a prompt may use. Send only what changes.",
	Returns: "the bot as saved.",
	Rules:   "Owners and admins. A prompt keeps the bot's {fields} as they are listed.",
	Screen:  "AI bots, the bot's Edit, switch or Restore.",
	Input: object([]string{"key"}, map[string]any{
		"key":     text("The bot's key from get_ai_settings bots.", 60),
		"prompt":  text("The new prompt.", 4000),
		"enabled": map[string]any{"type": "boolean", "description": "true switches it on, false off."},
		"reset":   map[string]any{"type": "boolean", "description": "true puts the prompt back as built."},
	}),
	Covers: []string{"PATCH /ai/bots/{key}"},
	Preview: func(_ context.Context, _ *Server, args map[string]any) (string, error) {
		key, body, err := aiBotBody(args)
		if err != nil {
			return "", err
		}
		var parts []string
		if body["reset"] == true {
			parts = append(parts, "put its prompt back as built")
		}
		if _, ok := body["prompt"]; ok {
			parts = append(parts, "save the new prompt")
		}
		if on, ok := body["enabled"].(bool); ok {
			parts = append(parts, map[bool]string{true: "switch it on", false: "switch it off"}[on])
		}
		return "For the AI bot " + key + ": " + strings.Join(parts, ", ") + ".", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		key, body, err := aiBotBody(args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPatch, "/ai/bots/"+url.PathEscape(key), nil, body)
	},
}

func aiBotBody(args map[string]any) (string, map[string]any, error) {
	key := trimmed(args, "key")
	if key == "" {
		return "", nil, plainError("Send key, the bot's key from get_ai_settings bots.")
	}
	body := map[string]any{}
	if p, ok := args["prompt"].(string); ok {
		body["prompt"] = p
	}
	if on, ok := args["enabled"].(bool); ok {
		body["enabled"] = on
	}
	if args["reset"] == true {
		body["reset"] = true
	}
	if len(body) == 0 {
		return "", nil, plainError("Send prompt, enabled or reset: there is nothing to save.")
	}
	return key, body, nil
}

var setAIModelCard = Card{
	Name: "set_ai_model", Title: "Choose an AI job's model", Part: "Team", Kind: Confirm, Perm: auth.PermAIManage,
	Does:    "Chooses which AI model a job in Mission Control uses, or puts it back to the one chosen for it.",
	When:    "get_ai_settings models lists each job (purpose) and the models offered.",
	Returns: "the models as they now stand.",
	Rules:   "Owners and admins. The model is tried first, so a model that does not answer is refused.",
	Screen:  "AI bots, Models, the job's model.",
	Input: object([]string{"purpose"}, map[string]any{
		"purpose": text("The job, as get_ai_settings models names it.", 60),
		"model":   text("The model from the list offered.", 200),
		"reset":   map[string]any{"type": "boolean", "description": "true puts back the model chosen for it."},
	}),
	Covers: []string{"PUT /ai/models/{purpose}"},
	Preview: func(_ context.Context, _ *Server, args map[string]any) (string, error) {
		purpose, model, err := aiModelArgs(args)
		if err != nil {
			return "", err
		}
		if model == "" {
			return "Put the " + purpose + " job back to the model chosen for it.", nil
		}
		return "Use " + model + " for the " + purpose + " job.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		purpose, model, err := aiModelArgs(args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPut, "/ai/models/"+url.PathEscape(purpose), nil, map[string]any{"model": model, "reset": model == ""})
	},
}

func aiModelArgs(args map[string]any) (string, string, error) {
	purpose, model := trimmed(args, "purpose"), trimmed(args, "model")
	switch {
	case purpose == "":
		return "", "", plainError("Send purpose, the job from get_ai_settings models.")
	case (model == "") == (args["reset"] != true):
		return "", "", plainError("Send model, or reset true, not both.")
	}
	return purpose, model, nil
}

var systemViews = map[string]moneyView{
	"status":   {"/system/status", nil, "System"},
	"jobs":     {"/system/jobs", nil, "System, Jobs"},
	"services": {"/system/services", nil, "System, Services"},
}

var getSystemCard = Card{
	Name: "get_system", Title: "Read system health", Part: "Team", Kind: Read, Perm: auth.PermSystemView,
	Does:    "Reads Mission Control's health: the version and database, the background jobs and when they last ran, or the outside services.",
	When:    "view status, jobs or services, when something seems stuck or the person asks how things are running.",
	Returns: "what the System screen shows for the person's role.",
	Screen:  "System.",
	Input: object([]string{"view"}, map[string]any{
		"view": map[string]any{"type": "string", "enum": slices.Sorted(maps.Keys(systemViews)), "description": "What to read."},
	}),
	Covers: []string{"GET /system/status", "GET /system/jobs", "GET /system/services"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		v, ok := systemViews[trimmed(args, "view")]
		if !ok {
			return nil, plainError("view is status, jobs or services.")
		}
		return s.get(ctx, v.path, nil)
	},
}

var getOutboxCard = Card{
	Name: "get_outbox", Title: "Read the store's update queue", Part: "Team", Kind: Read, Perm: auth.PermContentView,
	Does:    "Reads the queue of changes on their way to the store: how many wait or failed, or the list with each one's last error.",
	When:    "When a change does not show on the store. Without status it gives the counts; with status (pending, dead, sent or all) the list, for owners and admins.",
	Returns: "the counts, or a page of the queue.",
	Next:    "outbox_action to send failed ones again or set them aside.",
	Screen:  "System, Store updates.",
	Input: object(nil, map[string]any{
		"status": map[string]any{"type": "string", "enum": []string{"pending", "dead", "sent", "all"}, "description": "The list of this status; the counts when left out."},
		"page":   map[string]any{"type": "integer", "minimum": 1, "description": "Page number, from 1."},
		"size":   map[string]any{"type": "integer", "enum": []int{10, 20, 50}, "description": "Rows per page."},
	}),
	Covers: []string{"GET /outbox/summary", "GET /outbox"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if trimmed(args, "status") == "" {
			if _, err := viewQuery(args, "store update counts (page and size go with a status)", nil); err != nil {
				return nil, err
			}
			return s.get(ctx, "/outbox/summary", nil)
		}
		q, err := viewQuery(args, "list", []string{"status", "page", "size"})
		if err != nil {
			return nil, err
		}
		return s.get(ctx, "/outbox", q)
	},
}

var outboxActionCard = Card{
	Name: "outbox_action", Title: "Retry or set aside store updates", Part: "Team", Kind: Confirm, Perm: auth.PermOutboxManage,
	Does:    "Sends a store update that failed again, or sets it aside, one or all of them.",
	When:    "get_outbox with a status lists them with their ids. Retry after the cause is fixed; set aside one that no longer matters.",
	Returns: "how many were retried or set aside.",
	Rules:   "Owners and admins.",
	Screen:  "System, Store updates, Retry or Dismiss.",
	Input: object([]string{"action"}, map[string]any{
		"action": map[string]any{"type": "string", "enum": []string{"retry", "dismiss"}, "description": "retry sends it again; dismiss sets it aside."},
		"id":     text("One update's id; left out for all failed ones.", 36),
	}),
	Covers: []string{"POST /outbox/{id}/retry", "POST /outbox/retry-all", "POST /outbox/{id}/dismiss", "POST /outbox/dismiss-all"},
	Preview: func(_ context.Context, _ *Server, args map[string]any) (string, error) {
		path, err := outboxPath(args)
		if err != nil {
			return "", err
		}
		what := map[bool]string{true: "every failed store update", false: "this store update"}[strings.HasSuffix(path, "-all")]
		if strings.Contains(path, "retry") {
			return "Send " + what + " to the store again.", nil
		}
		return "Set aside " + what + ": it will not be sent again.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		path, err := outboxPath(args)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, path, nil, nil)
	},
}

func outboxPath(args map[string]any) (string, error) {
	action := trimmed(args, "action")
	if action != "retry" && action != "dismiss" {
		return "", plainError("action is retry or dismiss.")
	}
	if argString(args, "id") == "" {
		return "/outbox/" + action + "-all", nil
	}
	id, err := idArg(args, "id", "store update")
	if err != nil {
		return "", err
	}
	return "/outbox/" + id + "/" + action, nil
}

var getIntegrationsCard = Card{
	Name: "get_integrations", Title: "Read integration status", Part: "Team", Kind: Read, Perm: auth.PermIntegrationsView,
	Does:    "Reads whether each outside service (payments, email, couriers, AI and the rest) is set up and when it was last tested, and which payments run.",
	When:    "When something from an outside service fails. Keys, their tests and the payments switch stay on Integrations.",
	Returns: "each service with how many of its settings are saved and its last test; never a key or a hint of one.",
	Screen:  "Integrations.",
	Input:   object(nil, map[string]any{}),
	Covers:  []string{"GET /integrations", "GET /integrations/razorpay/payments"},
	Run: func(ctx context.Context, s *Server, _ map[string]any) (any, error) {
		raw, err := s.get(ctx, "/integrations", nil)
		if err != nil {
			return nil, err
		}
		var l struct {
			Items []struct {
				Key        string  `json:"key"`
				Name       string  `json:"name"`
				Status     string  `json:"status"`
				LastTested *string `json:"last_tested_at"`
				LastTestOK *bool   `json:"last_test_ok"`
				Fields     []struct {
					Set      bool `json:"set"`
					Optional bool `json:"optional"`
				} `json:"fields"`
			} `json:"items"`
		}
		if err := json.Unmarshal(raw, &l); err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(l.Items))
		for _, it := range l.Items {
			set, needed := 0, 0
			for _, f := range it.Fields {
				if f.Set {
					set++
				}
				if !f.Optional {
					needed++
				}
			}
			out = append(out, map[string]any{"key": it.Key, "name": it.Name, "status": it.Status, "settings_saved": set, "settings_needed": needed,
				"last_tested_at": it.LastTested, "last_test_ok": it.LastTestOK})
		}
		pay, err := s.get(ctx, "/integrations/razorpay/payments", nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"services": out, "payments": pay}, nil
	},
}

var getAuditCard = Card{
	Name: "get_audit", Title: "Read the audit log", Part: "Team", Kind: Read, Perm: auth.PermAuditView,
	Does:    "Reads the audit log: who changed what in Mission Control and when, and which app a change came through.",
	When:    "actor (a name or staff id), action, entity, from and to (YYYY-MM-DD), page and size narrow it.",
	Returns: "who, what, which record, when and through which app; what changed in detail stays on the Audit screen.",
	Screen:  "Audit log.",
	Input: object(nil, map[string]any{
		"actor":  text("Only changes by this person (a name or staff id).", 100),
		"action": text("Only this action, like product.published.", 100),
		"entity": text("Only this kind of record, like product.", 100),
		"from":   map[string]any{"type": "string", "pattern": "^[0-9]{4}-[0-9]{2}-[0-9]{2}$", "description": "From this day."},
		"to":     map[string]any{"type": "string", "pattern": "^[0-9]{4}-[0-9]{2}-[0-9]{2}$", "description": "To this day."},
		"page":   map[string]any{"type": "integer", "minimum": 1, "description": "Page number, from 1."},
		"size":   map[string]any{"type": "integer", "enum": []int{10, 20, 50, 100}, "description": "Rows per page."},
	}),
	Covers: []string{"GET /audit"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		q, err := viewQuery(args, "audit log", []string{"actor", "action", "entity", "from", "to", "page", "size"})
		if err != nil {
			return nil, err
		}
		raw, err := s.get(ctx, "/audit", q)
		if err != nil {
			return nil, err
		}
		var l map[string]any
		if err := json.Unmarshal(raw, &l); err != nil {
			return nil, err
		}
		items, _ := l["items"].([]any)
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				// The before and after may hold shopper or team contact details; the screen shows them to its roles.
				delete(m, "before")
				delete(m, "after")
				delete(m, "ip")
			}
		}
		return l, nil
	},
}
