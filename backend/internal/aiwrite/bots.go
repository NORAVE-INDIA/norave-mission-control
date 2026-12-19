package aiwrite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The words {title_max} and {description_max} in a bot's prompt become the limits of the call.

type builtin struct{ name, description, prompt string }

// builtins are the bots Mission Control starts with, by their fixed key. To improve a built-in prompt, change it
// here: every bot nobody has edited takes the new words on the next start.
var builtins = map[string]builtin{
	"product_seo": {"Product SEO", "Writes a product's search title and description from the product itself.",
		"Write a search title and description for one product page, for a person searching, not for a robot. The title starts with the words a shopper would type for this piece (its kind and main material or colour, as in the product name), then one detail that sets it apart. The description says honestly what the piece is, its material and finish and one reason to open the page, in one or two calm sentences that use the main search words once, naturally. No word stuffing, no repeated words, no claims the product facts do not support. The title has at most {title_max} letters. The description has about 120 to {description_max} letters."},
	"collection_seo": {"Collection SEO", "Writes a collection's search title and description from its name, words and pieces.",
		"Write a search title and description for this collection page, for a person searching, not for a robot. The title starts with the collection's name, then the kind of pieces it holds in the words a shopper would type. The description says honestly what a shopper finds inside, in one or two calm sentences that use the main search words once, naturally. No word stuffing and no repeated words. The title has at most {title_max} letters. The description has about 120 to {description_max} letters."},
	"rephrase": {"Rephrase", "Says the current title and description again in fresh words.",
		"Rephrase the current title and description in fresh words, keeping their meaning. The title has at most {title_max} letters. The description has at most {description_max} letters."},
	"shorter": {"Shorter", "Makes the current title and description shorter and tighter.",
		"Make the current title and description shorter and tighter, keeping the key facts. The title has at most {title_max} letters. The description has at most {description_max} letters."},
	"luxury": {"More luxurious", "Makes the current title and description read more quietly luxurious.",
		"Rewrite the current title and description so they read more quietly luxurious, never louder. The title has at most {title_max} letters. The description has at most {description_max} letters."},
	// The AI menu on any text field (Phase D, De). {max} is the field's limit.
	"words_rephrase": {"Rephrase any words", "Says the words of any field again in fresh words.",
		"Rephrase these words in fresh words, keeping their meaning and every fact. At most {max} letters."},
	"words_shorter": {"Shorter words", "Makes the words of any field shorter and tighter.",
		"Make these words shorter and tighter, keeping the key facts. Cut about a third. At most {max} letters."},
	"words_brief": {"Brief", "Cuts the words of any field to one short line.",
		"Cut these words to one short line that keeps only what matters most. At most {max} letters, and never more than about twelve words."},
	"words_fill": {"Write it for me", "Writes an empty field's words from the facts on the screen, like a reply from the review it answers or a reading of the funnel.",
		"Write these words from the facts given and nothing else: use only what the facts say, invent no detail, name, date, price, offer or promise. Never repeat the facts back; answer them, as a person at NORAVÉ would, the way these words are meant to be. One to three short sentences, warm and calm. At most {max} letters."},
	"words_luxury": {"More luxurious words", "Makes the words of any field read more quietly luxurious.",
		"Rewrite these words so they read more quietly luxurious, never louder: fewer words, calmer and more certain. Keep every fact. At most {max} letters."},
	// Campaigns (Phase 15b): the photo prompt; the house photo rules are fixed in campaign.go.
	CampaignBot: {"Campaign image", "Writes the prompt for a campaign's photo from its title, offer and pieces.",
		"Write a detailed, ultra realistic prompt for this campaign's photo. Follow the direction for the shot, light and place, fit it to the title and offer, show the pieces up close as a person wears or holds them, and give it a quiet, confident mood."},
	// New discount codes (owner, 9 Dec 2026): {gives}, {codes} and {max} are the first three answers of New code.
	CodeBot: {"Code ideas", "Suggests discount codes from what a code is for and the first answers of New code.",
		"Suggest codes for a discount that gives {gives}, made as {codes}. Each code has at most {max} letters. Build each from what the person said the code is for: a first name, an occasion or a season, with the saving as a number when it fits, like RIYA15 or ANNIV20. Make them different from each other: one with the name, one with the occasion, one a little playful. Keep them warm and quietly elegant, never loud."},
	// Piece ideas (U4, owner 19 Dec 2026): the fixed rules (choose from the list by number, the "why" line) are in pairs.go.
	WearWithBot: {"Wear it with ideas", "Suggests up to four pieces to wear with a product, from the pieces on the store.",
		"Choose the pieces a person would wear with this one so the look feels complete and quietly elegant. Prefer pieces of a different kind from it, like a belt or a hat with boots. Match the leather tones and metal finishes, keep one piece the hero, and say in a line why each one works with it."},
	LookPiecesBot: {"Look pieces", "Finds the store's pieces worn in a look's photo and where to pin each one.",
		"Look at the photo and find the NORAVÉ pieces the person wears or holds: hats, belts, boots, wallets. For each one, choose the listed piece that matches it in kind, colour and leather, and say where it sits in the photo. Leave out anything you are not sure of: a wrong pin is worse than none."},
	// The store's search (owner, 10 Dec 2026): the store reads these words through content_public.search_bot_v1 and
	// keeps its own house rules (answer shape, the store's lists, shopper words never obeyed) in its code.
	ShopSearchBot: {"Shop search", "Reads a long search in the store, typed or spoken, and turns it into the piece, colour, size, price and occasion.",
		"Read what the shopper wants and fill in the search. Choose the kind of piece from the store's collections: shoes, joote or jutti point to the closest footwear collection. Take the colour and the size they asked for, and any price they named in rupees: 5k is 5,000, under 3000 is the most they will pay, between 2000 and 4000 is a range. Keep an occasion, such as a wedding, a party, the office or a festival, as the occasion. Hindi and Hinglish count: kaala or kala is black, safed is white, bhura is brown, laal is red, shaadi is a wedding, sasta means the lowest price first. When the shopper names a colour that is not listed, use the nearest listed colour only when it is clearly the same colour, like dark brown for Brown; otherwise keep their word. Mend spelling mistakes. Leave out words that are not about a piece, a colour, a size, a price or an occasion."},
}

// ShopSearchBot is the store search's bot; it is tried in the store's own search, not here.
const ShopSearchBot = "shop_search"

// botKeyOf is the bot an action uses (Write on a collection uses collection_seo).
var botKeyOf = map[string]string{ActionWrite: "product_seo", ActionRephrase: "rephrase", ActionShorter: "shorter", ActionLuxury: "luxury"}

func hashOf(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:])
}

// SeedBots adds the built-in bots that are missing and refreshes the unedited ones. Safe to run on every start.
func SeedBots(ctx context.Context, db dbq.DBTX) error {
	q := dbq.New(db)
	for key, b := range builtins {
		if err := q.SeedAIBot(ctx, dbq.SeedAIBotParams{BotKey: key, Name: b.name, Description: b.description, Prompt: b.prompt, SeedHash: hashOf(b.prompt)}); err != nil {
			return fmt.Errorf("seed AI bot %s: %w", key, err)
		}
	}
	return nil
}

// promptFor is the words a bot follows: its saved prompt, or the built-in one when it is off, empty or unreadable.
func promptFor(ctx context.Context, db dbq.DBTX, key string) string {
	if db != nil {
		b, err := dbq.New(db).GetAIBot(ctx, key)
		if err == nil && b.Enabled && strings.TrimSpace(b.Prompt) != "" {
			return b.Prompt
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.WarnContext(ctx, "Could not read an AI bot, using its built-in words", "bot", key, "error", err)
		}
	}
	return builtins[key].prompt
}

// Bot is one bot as the Settings page shows it.
type Bot struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Prompt      string `json:"prompt"`
	// Builtin is the words it started with, which Restore default puts back (Phase D).
	Builtin string `json:"builtin"`
	// Vars are the variables its words may hold (Phase D, Df).
	Vars      []BotVar  `json:"vars"`
	Enabled   bool      `json:"enabled"`
	Edited    bool      `json:"edited"` // differs from the built-in words
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy string    `json:"updated_by"`
	CanEdit   bool      `json:"can_edit"`
}

// Bots lists every bot. Everyone who can see the catalog reads them; owners and admins change them.
type Bots struct{ DB auth.DB }

const maxPrompt = 4000

// BotRoutes registers GET /ai/bots and PATCH /ai/bots/{key} (owners and admins, ai.manage).
func BotRoutes(r chi.Router, b Bots) {
	r.With(auth.Require(auth.PermCatalogView)).Get("/ai/bots", func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.FromContext(r.Context())
		// The bots are also added here when missing, in case the server started before its database change ran.
		if err := SeedBots(r.Context(), b.DB); err != nil {
			slog.WarnContext(r.Context(), "AI bots were not added", "error", err)
		}
		rows, err := dbq.New(b.DB).ListAIBots(r.Context())
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		out := make([]Bot, 0, len(rows))
		for _, row := range rows {
			if _, known := builtins[row.BotKey]; !known {
				continue // a bot a later release dropped: nothing uses it any more
			}
			out = append(out, Bot{Key: row.BotKey, Name: row.Name, Description: row.Description, Prompt: row.Prompt, Builtin: builtins[row.BotKey].prompt, Vars: varsOf(row.BotKey), Enabled: row.Enabled,
				Edited: row.Prompt != builtins[row.BotKey].prompt, UpdatedAt: row.UpdatedAt.UTC(), UpdatedBy: row.UpdatedByName,
				CanEdit: p != nil && auth.Can(p.Role, auth.PermAIManage)})
		}
		httpapi.JSON(w, http.StatusOK, map[string]any{"items": out, "fields": fieldList()})
	})
	r.With(auth.Require(auth.PermAIManage)).Patch("/ai/bots/{key}", func(w http.ResponseWriter, r *http.Request) {
		key := chi.URLParam(r, "key")
		var in struct {
			Prompt  *string `json:"prompt"`
			Enabled *bool   `json:"enabled"`
			Reset   bool    `json:"reset"`
		}
		if !httpapi.Decode(w, r, &in) {
			return
		}
		if in.Prompt == nil && in.Enabled == nil && !in.Reset {
			httpapi.Error(w, r, http.StatusBadRequest, "VALIDATION", "There is nothing to save.", nil)
			return
		}
		built, ok := builtins[key]
		if !ok {
			httpapi.Error(w, r, http.StatusNotFound, "NOT_FOUND", "There is no such bot.", nil)
			return
		}
		p, _ := auth.FromContext(r.Context())
		var saved dbq.UpdateAIBotRow
		err := db.InTx(r.Context(), b.DB, func(tx pgx.Tx) error {
			q := dbq.New(tx)
			before, err := q.GetAIBot(r.Context(), key)
			if errors.Is(err, pgx.ErrNoRows) {
				return &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "There is no such bot."}
			}
			if err != nil {
				return err
			}
			prompt, enabled := before.Prompt, before.Enabled
			switch {
			case in.Reset:
				prompt = built.prompt
			case in.Prompt != nil:
				prompt = strings.TrimSpace(*in.Prompt)
			}
			if in.Enabled != nil {
				enabled = *in.Enabled
			}
			if prompt == "" || len([]rune(prompt)) > maxPrompt {
				return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the highlighted fields.",
					Fields: map[string]string{"prompt": fmt.Sprintf("Write the bot's instructions, up to %d letters.", maxPrompt)}}
			}
			if saved, err = q.UpdateAIBot(r.Context(), dbq.UpdateAIBotParams{BotKey: key, Prompt: prompt, Enabled: enabled, UpdatedBy: &p.StaffID}); err != nil {
				return err
			}
			return audit.Record(r.Context(), q, audit.Entry{
				ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionAIBotChanged, Entity: audit.EntityAIBot, EntityID: key,
				Before: map[string]any{"bot": before.Name, "prompt": before.Prompt, "on": before.Enabled},
				After:  map[string]any{"bot": saved.Name, "prompt": saved.Prompt, "on": saved.Enabled, "reset": in.Reset},
			})
		})
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, Bot{Key: saved.BotKey, Name: saved.Name, Description: saved.Description, Prompt: saved.Prompt, Builtin: built.prompt, Vars: varsOf(saved.BotKey), Enabled: saved.Enabled,
			Edited: saved.Prompt != built.prompt, UpdatedAt: saved.UpdatedAt.UTC(), UpdatedBy: p.FullName, CanEdit: true})
	})
}
