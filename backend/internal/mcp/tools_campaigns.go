package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Campaigns (Phase 15h): read them, save a campaign and its emails, write its photo prompt, send tests, send or stop
// its emails, and change or switch the journeys. People, the download, the send log, the calendar link, the email
// pictures and deleting stay on the screen (the campaign how to entries).

const campaignsPart = "Campaigns"

// emailWordKeys are the words of a campaign or journey email, as the routes take them.
var emailWordKeys = []string{"subject", "body", "button_label", "button_path"}

var emailWordProps = map[string]any{
	"subject":      text("The subject line.", 2000),
	"body":         text("The email's words in Markdown.", 20000),
	"button_label": text("The button's words; empty for no button.", 200),
	"button_path":  text("The store page the button opens, starting with /, for example /shop.", 300),
}

// overlay copies onto base every key the person sent, an empty string included, so only what they named changes.
func overlay(base, args map[string]any, keys ...string) {
	for _, k := range keys {
		if v, ok := args[k]; ok {
			base[k] = v
		}
	}
}

type campaignEmail struct {
	ID          string `json:"id"`
	Subject     string `json:"subject"`
	Body        string `json:"body"`
	ButtonLabel string `json:"button_label"`
	ButtonPath  string `json:"button_path"`
}

type campaignEmails struct {
	Emails   []campaignEmail `json:"emails"`
	Reach    int             `json:"reach"`
	TeamOnly bool            `json:"team_only"`
}

// oneEmail reads a campaign's emails and finds one of them.
func oneEmail(ctx context.Context, s *Server, id, emailID string) (campaignEmail, campaignEmails, error) {
	var list campaignEmails
	raw, err := s.get(ctx, "/campaigns/"+id+"/emails", nil)
	if err != nil {
		return campaignEmail{}, list, err
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return campaignEmail{}, list, err
	}
	for _, e := range list.Emails {
		if e.ID == emailID {
			return e, list, nil
		}
	}
	return campaignEmail{}, list, plainError("That campaign has no such email. Read it with get_campaigns id to find its emails.")
}

func (e campaignEmail) words() map[string]any {
	return map[string]any{"subject": e.Subject, "body": e.Body, "button_label": e.ButtonLabel, "button_path": e.ButtonPath}
}

type campaignJourney struct {
	Kind      string         `json:"kind"`
	Title     string         `json:"title"`
	When      string         `json:"when"`
	Who       string         `json:"who"`
	On        bool           `json:"on"`
	WaitHours int            `json:"wait_hours"`
	WaitDays  bool           `json:"wait_days"`
	Words     map[string]any `json:"words"`
}

// oneJourney reads the journeys and finds one by its kind.
func oneJourney(ctx context.Context, s *Server, kind string) (campaignJourney, error) {
	raw, err := s.get(ctx, "/campaigns/journeys", nil)
	if err != nil {
		return campaignJourney{}, err
	}
	var list struct {
		Items []campaignJourney `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return campaignJourney{}, err
	}
	for _, j := range list.Items {
		if j.Kind == kind {
			return j, nil
		}
	}
	return campaignJourney{}, plainError("There is no such journey. get_campaigns journeys lists their kinds.")
}

// campaignNamed reads a campaign's title and says what its emails' button does with its discount now.
func campaignNamed(ctx context.Context, s *Server, id string) (title, discount string, err error) {
	raw, err := s.get(ctx, "/campaigns/"+id, nil)
	if err != nil {
		return "", "", err
	}
	var c struct {
		Title    string `json:"title"`
		Discount *struct {
			Code  string `json:"code"`
			Works bool   `json:"works"`
		} `json:"discount"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return "", "", err
	}
	if c.Discount == nil {
		return c.Title, discountLine(false, false, ""), nil
	}
	return c.Title, discountLine(true, c.Discount.Works, c.Discount.Code), nil
}

// discountLine says what an email's button does with the campaign's discount.
func discountLine(has, works bool, code string) string {
	switch {
	case !has:
		return "Its button carries no discount code."
	case works:
		return "Its button puts the code " + code + " in the shopper's bag."
	}
	return "Its button goes without the code " + code + ", which does not work now."
}

var getCampaignsCard = Card{
	Name: "get_campaigns", Title: "Read campaigns", Part: campaignsPart, Kind: Read, Perm: auth.PermCampaignsView,
	Does:    "Reads the campaigns: all of them or those matching words, one with its emails and what its code brought, a month of the calendar, or the journeys.",
	When:    "Read a campaign before save_campaign or save_campaign_email and send back its version; read the journeys before save_journey and send back its updated_at.",
	Returns: "the campaigns; or one campaign with its emails, how many its emails reach now and whether only the team gets them; or the month; or the journeys with their words, wait, on or off and counts.",
	Screen:  "Campaigns under People: the list, a campaign's page, and the Calendar and Journeys tabs.",
	Input: object(nil, map[string]any{
		"id":       text("One campaign's id, for it and its emails.", 36),
		"q":        text("Words of a campaign's title or code.", 100),
		"month":    text("A calendar month like 2027-01.", 7),
		"journeys": map[string]any{"type": "boolean", "description": "true reads the journeys."},
	}),
	Covers: []string{"GET /campaigns", "GET /campaigns/{id}", "GET /campaigns/{id}/emails", "GET /campaigns/calendar", "GET /campaigns/journeys"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if on, _ := args["journeys"].(bool); on {
			return s.get(ctx, "/campaigns/journeys", nil)
		}
		if m := argString(args, "month"); m != "" {
			return s.get(ctx, "/campaigns/calendar", url.Values{"month": {m}})
		}
		if argString(args, "id") == "" {
			return s.get(ctx, "/campaigns", url.Values{"q": {argString(args, "q")}})
		}
		id, err := idArg(args, "id", "campaign")
		if err != nil {
			return nil, err
		}
		one, err := s.get(ctx, "/campaigns/"+id, nil)
		if err != nil {
			return nil, err
		}
		emails, err := s.get(ctx, "/campaigns/"+id+"/emails", nil)
		if err != nil {
			return nil, err
		}
		return map[string]json.RawMessage{"campaign": one, "emails": emails}, nil
	},
}

var campaignFieldKeys = []string{"title", "offer", "code", "starts_on", "ends_on", "thumb_asset_id", "product_ids", "discount_id"}

// savedCampaign is a campaign as get returns it, laid out as the save route takes it.
func savedCampaign(raw json.RawMessage, version int) (map[string]any, error) {
	var c struct {
		Title        string  `json:"title"`
		Offer        string  `json:"offer"`
		Code         string  `json:"code"`
		StartsOn     *string `json:"starts_on"`
		EndsOn       *string `json:"ends_on"`
		ThumbAssetID *string `json:"thumb_asset_id"`
		Pieces       []struct {
			ProductID string `json:"product_id"`
		} `json:"pieces"`
		Discount *struct {
			ID string `json:"id"`
		} `json:"discount"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	pieces := make([]string, 0, len(c.Pieces))
	for _, p := range c.Pieces {
		pieces = append(pieces, p.ProductID)
	}
	out := map[string]any{"version": version, "title": c.Title, "offer": c.Offer, "code": c.Code, "starts_on": deref(c.StartsOn),
		"ends_on": deref(c.EndsOn), "thumb_asset_id": deref(c.ThumbAssetID), "product_ids": pieces, "discount_id": ""}
	if c.Discount != nil {
		out["discount_id"] = c.Discount.ID
	}
	return out, nil
}

var saveCampaignCard = Card{
	Name: "save_campaign", Title: "Make or change a campaign", Part: campaignsPart, Kind: Draft, Perm: auth.PermCampaignsEdit,
	Does:    "Makes a campaign, or changes only the fields named on one: title, offer, code, days, thumbnail, pieces and its discount code.",
	When:    "For a change, read it with get_campaigns id and send its version. The discount is a code everyone can use, from get_discounts; an empty discount_id takes it off.",
	Returns: "the campaign as saved, with its new version.",
	Rules:   "Run check_words on the title and offer first. Days are dates like 2027-01-12.",
	Next:    "Say what changed; a discount goes on its emails' buttons and links while it works.",
	Screen:  "Campaigns, New campaign, or the campaign's page and Save.",
	Input: object(nil, map[string]any{
		"id":             text("The campaign's id when changing one; left out makes a new campaign.", 36),
		"version":        map[string]any{"type": "integer", "description": "The version get_campaigns returned, when changing one."},
		"title":          text("The campaign's title.", 400),
		"offer":          text("What it offers, in Markdown.", 2000),
		"code":           text("Its short code for links: lower case letters, digits and dashes; made from the title when empty.", 60),
		"starts_on":      text("Its first day, like 2027-01-12; empty for none.", 20),
		"ends_on":        text("Its last day; empty for none.", 20),
		"thumb_asset_id": text("A media library picture's id for its 16:9 thumbnail; empty for none.", 40),
		"product_ids":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": 50, "description": "The pieces' product ids, all of them."},
		"discount_id":    text("A discount code's id from get_discounts; empty for none.", 40),
	}),
	Covers: []string{"POST /campaigns", "PUT /campaigns/{id}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if argString(args, "id") == "" {
			body := map[string]any{"version": 0}
			overlay(body, args, campaignFieldKeys...)
			return s.call(ctx, http.MethodPost, "/campaigns", nil, body)
		}
		id, err := idArg(args, "id", "campaign")
		if err != nil {
			return nil, err
		}
		version, ok := intArg(args, "version")
		if !ok || version < 1 {
			return nil, plainError("Read the campaign with get_campaigns id and send its version.")
		}
		raw, err := s.get(ctx, "/campaigns/"+id, nil)
		if err != nil {
			return nil, err
		}
		body, err := savedCampaign(raw, version)
		if err != nil {
			return nil, err
		}
		overlay(body, args, campaignFieldKeys...)
		return s.call(ctx, http.MethodPut, "/campaigns/"+id, nil, body)
	},
}

var campaignImagePromptCard = Card{
	Name: "campaign_image_prompt", Title: "Write a campaign's photo prompt", Part: campaignsPart, Kind: Direct, Perm: auth.PermCampaignsEdit,
	Does:    "Writes a campaign's photo prompt for an image tool from the campaign and an idea, or saves a prompt as given.",
	When:    "Send idea to have it written (it can take up to a minute), or prompt to save words as they are. Send the version get_campaigns returned.",
	Returns: "the campaign with its prompt and new version, and anything to check in a written prompt.",
	Screen:  "The campaign's page, Photo prompt, Write the image prompt or Save prompt.",
	Input: object([]string{"id", "version"}, map[string]any{
		"id":      text("The campaign's id.", 36),
		"version": map[string]any{"type": "integer", "description": "The version get_campaigns returned."},
		"idea":    text("A few words on the photo wanted, to write the prompt from.", 2000),
		"prompt":  text("A finished prompt to save as it is.", 20000),
	}),
	Covers: []string{"POST /campaigns/{id}/prompt", "PUT /campaigns/{id}/prompt"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "campaign")
		if err != nil {
			return nil, err
		}
		version, _ := intArg(args, "version")
		if _, ok := args["prompt"]; ok {
			return s.call(ctx, http.MethodPut, "/campaigns/"+id+"/prompt", nil, map[string]any{"version": version, "prompt": argString(args, "prompt")})
		}
		return s.call(ctx, http.MethodPost, "/campaigns/"+id+"/prompt", nil, map[string]any{"version": version, "idea": argString(args, "idea")})
	},
}

var saveCampaignEmailCard = Card{
	Name: "save_campaign_email", Title: "Write a campaign's email", Part: campaignsPart, Kind: Draft, Perm: auth.PermCampaignsEdit,
	Does:    "Saves a new draft email for a campaign, or changes only the words named on one of its drafts.",
	When:    "Find the campaign and its emails with get_campaigns id. Only a draft changes; send_campaign_email sends it.",
	Returns: "the campaign's emails as they now stand.",
	Rules:   "Run check_words on the subject and words first.",
	Next:    "Offer send_test_campaign_email so the person sees it in their own inbox.",
	Screen:  "The campaign's page, Emails, New email or the email, Save email.",
	Input: object([]string{"id"}, map[string]any{
		"id":           text("The campaign's id.", 36),
		"email_id":     text("The email's id when changing one; left out writes a new draft.", 36),
		"subject":      emailWordProps["subject"],
		"body":         emailWordProps["body"],
		"button_label": emailWordProps["button_label"],
		"button_path":  emailWordProps["button_path"],
	}),
	Covers: []string{"POST /campaigns/{id}/emails", "PUT /campaigns/{id}/emails/{emailId}"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, err := idArg(args, "id", "campaign")
		if err != nil {
			return nil, err
		}
		if argString(args, "email_id") == "" {
			body := map[string]any{}
			overlay(body, args, emailWordKeys...)
			return s.call(ctx, http.MethodPost, "/campaigns/"+id+"/emails", nil, body)
		}
		emailID, err := idArg(args, "email_id", "email")
		if err != nil {
			return nil, err
		}
		e, _, err := oneEmail(ctx, s, id, emailID)
		if err != nil {
			return nil, err
		}
		body := e.words()
		overlay(body, args, emailWordKeys...)
		return s.call(ctx, http.MethodPut, "/campaigns/"+id+"/emails/"+emailID, nil, body)
	},
}

var sendTestCampaignEmailCard = Card{
	Name: "send_test_campaign_email", Title: "Send yourself a campaign or journey email", Part: campaignsPart, Kind: Direct, Perm: auth.PermCampaignsEdit,
	Does:    "Sends one saved campaign email, or a journey's email, to the person's own address as a test, never to a shopper.",
	When:    "Send id and email_id for a campaign's email, or journey with its kind from get_campaigns journeys.",
	Returns: "that it was sent, and to which of their addresses.",
	Screen:  "The email's Send me a test, on the campaign's page or a journey's card.",
	Input: object(nil, map[string]any{
		"id":       text("The campaign's id.", 36),
		"email_id": text("The campaign email's id.", 36),
		"journey":  text("A journey's kind, instead of a campaign email.", 40),
	}),
	Covers: []string{"POST /campaigns/{id}/emails/test", "POST /campaigns/journeys/{kind}/test"},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		if kind := argString(args, "journey"); kind != "" {
			j, err := oneJourney(ctx, s, kind)
			if err != nil {
				return nil, err
			}
			return s.call(ctx, http.MethodPost, "/campaigns/journeys/"+url.PathEscape(j.Kind)+"/test", nil, j.Words)
		}
		id, emailID, err := campaignEmailIDs(args)
		if err != nil {
			return nil, err
		}
		e, _, err := oneEmail(ctx, s, id, emailID)
		if err != nil {
			return nil, err
		}
		return s.call(ctx, http.MethodPost, "/campaigns/"+id+"/emails/test", nil, e.words())
	},
}

func campaignEmailIDs(args map[string]any) (string, string, error) {
	id, err := idArg(args, "id", "campaign")
	if err != nil {
		return "", "", err
	}
	emailID, err := idArg(args, "email_id", "email")
	return id, emailID, err
}

var sendCampaignEmailCard = Card{
	Name: "send_campaign_email", Title: "Send, call back or stop a campaign email", Part: campaignsPart, Kind: Confirm, Perm: auth.PermCampaignsSend,
	Does:    "Sends a campaign's draft email now or at a time to its people who said yes to offers, calls back one waiting for its time, or stops one going out.",
	When:    "Find the email with get_campaigns id; send_test_campaign_email first is wise. action is send, call_back or stop.",
	Returns: "the campaign's emails as they now stand.",
	Rules:   "send_at is a time like 2027-01-12T10:00:00+05:30; left out sends now. The store sends a set number a day, so a long list takes days.",
	Next:    "Say when it goes and to how many.",
	Screen:  "The campaign's page, Emails, the email's Send now, Send later, Call back or Stop sending.",
	Input: object([]string{"id", "email_id", "action"}, map[string]any{
		"id":       text("The campaign's id.", 36),
		"email_id": text("The email's id.", 36),
		"action":   map[string]any{"type": "string", "enum": []string{"send", "call_back", "stop"}, "description": "send, call_back or stop."},
		"send_at":  text("When to send it; left out sends now.", 40),
	}),
	Covers: []string{"POST /campaigns/{id}/emails/{emailId}/send", "POST /campaigns/{id}/emails/{emailId}/call-back", "POST /campaigns/{id}/emails/{emailId}/stop"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		id, emailID, err := campaignEmailIDs(args)
		if err != nil {
			return "", err
		}
		e, list, err := oneEmail(ctx, s, id, emailID)
		if err != nil {
			return "", err
		}
		title, discount, err := campaignNamed(ctx, s, id)
		if err != nil {
			return "", err
		}
		at, err := timeArg(args, "send_at", false)
		if err != nil {
			return "", err
		}
		return sendWords(argString(args, "action"), fmt.Sprintf("%q from %s", e.Subject, title), at, list, discount, s.environment())
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		id, emailID, err := campaignEmailIDs(args)
		if err != nil {
			return nil, err
		}
		base := "/campaigns/" + id + "/emails/" + emailID
		switch argString(args, "action") {
		case "call_back":
			return s.call(ctx, http.MethodPost, base+"/call-back", nil, nil)
		case "stop":
			return s.call(ctx, http.MethodPost, base+"/stop", nil, nil)
		case "send":
			at, err := timeArg(args, "send_at", false)
			if err != nil {
				return nil, err
			}
			return s.call(ctx, http.MethodPost, base+"/send", nil, map[string]any{"send_at": at})
		}
		return nil, plainError("action must be send, call_back or stop.")
	},
}

// sendWords is the send preview: what happens, to how many, with which code, and who really gets it off production.
func sendWords(action, name string, at *time.Time, list campaignEmails, discount, env string) (string, error) {
	switch action {
	case "call_back":
		return "Call back " + name + ": it is a draft again and nobody gets it.", nil
	case "stop":
		return "Stop sending " + name + ": people not reached yet do not get it.", nil
	case "send":
		out := fmt.Sprintf("Send %s %s to %d people who said yes to offers. %s", name, whenWords(at, "now"), list.Reach, discount)
		if list.TeamOnly {
			out += " This is " + env + ", so only the team's own addresses get it."
		}
		return out, nil
	}
	return "", plainError("action must be send, call_back or stop.")
}

var saveJourneyCard = Card{
	Name: "save_journey", Title: "Change a journey's email or wait", Part: campaignsPart, Kind: Confirm, Perm: auth.PermCampaignsEdit,
	Does:    "Changes the words of a journey's email (the email that goes on its own) or how long it waits; only the parts named change.",
	When:    "Read it with get_campaigns journeys and send back its kind and updated_at; a newer change by someone else is turned down.",
	Returns: "the journey as saved.",
	Rules:   "Run check_words on the words first. A batch journey's words may use {product} and {batch}; back_in_stock and saved_less may use {product} and open its page; the review request's (review_request) may use {product}, and its button opens the buyer's order. wait_hours stays between the journey's min_wait and max_wait.",
	Screen:  "Campaigns, Journeys, the card's Change the email, or its wait.",
	Input: object([]string{"kind", "updated_at"}, map[string]any{
		"kind":         text("The journey's kind from get_campaigns journeys.", 40),
		"updated_at":   text("The journey's updated_at as get_campaigns journeys returned it.", 40),
		"wait_hours":   map[string]any{"type": "integer", "description": "How many hours it waits before it emails."},
		"subject":      emailWordProps["subject"],
		"body":         emailWordProps["body"],
		"button_label": emailWordProps["button_label"],
		"button_path":  emailWordProps["button_path"],
	}),
	Covers: []string{"PUT /campaigns/journeys/{kind}"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		j, err := oneJourney(ctx, s, argString(args, "kind"))
		if err != nil {
			return "", err
		}
		return journeyChangeWords(j, args), nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		j, err := oneJourney(ctx, s, argString(args, "kind"))
		if err != nil {
			return nil, err
		}
		body := map[string]any{"wait_hours": j.WaitHours, "updated_at": argString(args, "updated_at")}
		for _, k := range emailWordKeys {
			body[k] = j.Words[k]
		}
		overlay(body, args, append(emailWordKeys, "wait_hours")...)
		return s.call(ctx, http.MethodPut, "/campaigns/journeys/"+url.PathEscape(j.Kind), nil, body)
	},
}

var switchJourneyCard = Card{
	Name: "switch_journey", Title: "Turn a journey on or off", Part: campaignsPart, Kind: Confirm, Perm: auth.PermCampaignsSend,
	Does:    "Turns a journey on, so its email goes to shoppers on its own when they qualify, or off, so it stops.",
	When:    "Find its kind with get_campaigns journeys.",
	Returns: "the journey as it now stands.",
	Screen:  "Campaigns, Journeys, the card's Turn on or Turn off.",
	Input: object([]string{"kind", "on"}, map[string]any{
		"kind": text("The journey's kind from get_campaigns journeys.", 40),
		"on":   map[string]any{"type": "boolean", "description": "true turns it on, false off."},
	}),
	Covers: []string{"POST /campaigns/journeys/{kind}/switch"},
	Preview: func(ctx context.Context, s *Server, args map[string]any) (string, error) {
		j, err := oneJourney(ctx, s, argString(args, "kind"))
		if err != nil {
			return "", err
		}
		if on, _ := args["on"].(bool); on {
			return "Turn on the " + j.Title + " journey: from now it emails shoppers on its own. When: " + j.When + ". Who: " + j.Who + ".", nil
		}
		return "Turn off the " + j.Title + " journey: it stops emailing shoppers.", nil
	},
	Run: func(ctx context.Context, s *Server, args map[string]any) (any, error) {
		j, err := oneJourney(ctx, s, argString(args, "kind"))
		if err != nil {
			return nil, err
		}
		on, _ := args["on"].(bool)
		return s.call(ctx, http.MethodPost, "/campaigns/journeys/"+url.PathEscape(j.Kind)+"/switch", nil, map[string]any{"on": on})
	},
}

// journeyChangeWords is the save_journey preview: every part the app sent (the words, the wait, in days for a journey
// that counts in days), and whether shoppers get it at once.
func journeyChangeWords(j campaignJourney, args map[string]any) string {
	var parts []string
	for _, k := range emailWordKeys {
		if _, ok := args[k]; ok {
			parts = append(parts, "its email's words")
			break
		}
	}
	if h, ok := intArg(args, "wait_hours"); ok {
		wait := fmt.Sprintf("its wait, to %d hours", h)
		if j.WaitDays {
			wait = fmt.Sprintf("its wait, to %d days", h/24)
		}
		parts = append(parts, wait)
	}
	out := "Change the " + j.Title + " journey: nothing named, so nothing changes."
	if len(parts) > 0 {
		out = "Change the " + j.Title + " journey: " + strings.Join(parts, " and ") + "."
	}
	if j.On {
		return out + " It is on, so shoppers get the new version from now."
	}
	return out + " It is off, so nobody gets it until it is turned on."
}
