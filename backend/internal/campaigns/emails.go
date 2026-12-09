package campaigns

// A campaign's emails (Phase 15, step 15d): written here (subject, Markdown body, one button), shown and tested with
// the store's own letter, and kept until they are due; emails_send.go hands them to the store. Plan:
// norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.9.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// Limits of a campaign email, the store's own (commerce.campaign_emails).
const (
	MaxEmails      = 20
	MaxSubject     = 150
	MaxBody        = 5000
	MaxButtonLabel = 40
	MaxButtonPath  = 300
	// DailyShare is how many campaign emails the store sends an IST day (15a), shown to say how long a send takes.
	DailyShare = 60
	// testsPerHour is how many test emails a member sends themselves an hour.
	testsPerHour = 5
)

// The email's channel at the store: a campaign's emails go to people who said yes to offers.
const channelOffers = "offers"

// noSend is what a person who may not send reads, next to the controls and from the server.
const noSend = "Only owners and admins send emails to shoppers."

// firstName is the one detail an email may use; the store fills it in for each person.
var firstName = []string{"first_name"}

// storePath is a button's store page: one leading slash, never //host or /\host, no spaces.
var storePath = regexp.MustCompile(`^/([^/\\\s][^\s]*)?$`)

var (
	errEmailGone   = problem(http.StatusNotFound, "NOT_FOUND", "This email is not on the campaign any more.", nil)
	errNotDraft    = problem(http.StatusConflict, "NOT_A_DRAFT", "This email is already on its way, so it cannot change. Refresh to see it.", nil)
	errStoreDown   = problem(http.StatusServiceUnavailable, "STORE_UNAVAILABLE", "The store did not answer. Try again in a minute.", nil)
	errTooManyMail = problem(http.StatusUnprocessableEntity, "TOO_MANY_EMAILS", "A campaign holds at most 20 emails. Delete a draft first.", nil)
)

// StorePost makes one signed call to the store's internal routes (outbox.Client.Post).
type StorePost func(ctx context.Context, path string, body []byte) (int, []byte, error)

// WithEmails lets the service show, test and hand over emails: post calls the store, mailer sends a member their test,
// and everyone says the store sends to every shopper (production) rather than to the team's addresses only.
func (s *Service) WithEmails(post StorePost, mailer func(context.Context) (site.Mailer, error), everyone bool) *Service {
	s.post, s.mailer, s.everyone = post, mailer, everyone
	return s
}

func (s *Service) maySend(a Actor) bool {
	return s.mayView(a) && auth.Can(a.Role, auth.PermCampaignsSend)
}

// EmailInput is an email as it is written.
type EmailInput struct {
	Subject     string `json:"subject" validate:"max=2000"`
	Body        string `json:"body" validate:"max=20000"`
	ButtonLabel string `json:"button_label" validate:"max=200"`
	ButtonPath  string `json:"button_path" validate:"max=1000"`
}

// Email is one of a campaign's emails and what happened to it at the store.
type Email struct {
	ID          string     `json:"id"`
	Subject     string     `json:"subject"`
	Body        string     `json:"body"`
	ButtonLabel string     `json:"button_label"`
	ButtonPath  string     `json:"button_path"`
	State       string     `json:"state"` // draft, scheduled, sent, stopped
	SendAt      *time.Time `json:"send_at"`
	HandedAt    *time.Time `json:"handed_at"`
	StoppedAt   *time.Time `json:"stopped_at"`
	// People is how many the store was given; the rest is what it did with them so far.
	People       int       `json:"people"`
	Sent         int       `json:"sent"`
	Waiting      int       `json:"waiting"`
	SaidNo       int       `json:"said_no"`
	CalledOff    int       `json:"called_off"`
	Cannot       int       `json:"cannot"`
	Failed       int       `json:"failed"`
	Unsubscribed int       `json:"unsubscribed"`
	UpdatedAt    time.Time `json:"updated_at"`
	UpdatedBy    string    `json:"updated_by"`
	SentBy       string    `json:"sent_by"`
}

// Results is what the campaign's code brought: visits and the paid orders they made.
type Results struct {
	Visits     int `json:"visits"`
	PaidOrders int `json:"paid_orders"`
}

// Emails is a campaign's emails with what the screen needs around them.
type Emails struct {
	Emails   []Email    `json:"emails"`
	Defaults EmailInput `json:"defaults"`
	// Reach is how many of the campaign's people the emails go to now; LeftOut the NORAVÉ people they leave out
	// (no yes to offers, or no email). People from a file who are not NORAVÉ people never get emails.
	Reach      int     `json:"reach"`
	LeftOut    int     `json:"left_out"`
	Results    Results `json:"results"`
	DailyShare int     `json:"daily_share"`
	// TeamOnly says this is not the live store: only the team's addresses get emails.
	TeamOnly bool `json:"team_only"`
	CanEdit  bool `json:"can_edit"`
	CanSend  bool `json:"can_send"`
	// CanSeeLog says the person may read the send log with partly hidden addresses (people.manage).
	CanSeeLog bool `json:"can_see_log"`
}

// EmailPreview is the email as the store sends it.
type EmailPreview struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Text    string `json:"text"`
}

// TestResult says where a test went, partly hidden.
type TestResult struct {
	SentTo string `json:"sent_to"`
}

// checkEmail cleans an email and answers what is wrong with it, by field, in plain words. The limits are the store's,
// counted as typed: the store refuses anything longer.
func checkEmail(in EmailInput) (EmailInput, map[string]string) { return checkEmailWith(in, firstName) }

// checkEmailWith is checkEmail with the details that may be filled in (a journey's {product} and {batch} too).
func checkEmailWith(in EmailInput, details []string) (EmailInput, map[string]string) {
	bad := map[string]string{}
	var out EmailInput
	subject, ok := catalog.CleanText(in.Subject, false)
	switch {
	case !ok || mail.HasPrivate(subject) || mail.HasBidi(subject):
		bad["subject"] = "Keep the subject on one line, without special characters."
	case unknownDetail(subject, details) != "":
		bad["subject"] = onlyDetails(unknownDetail(subject, details), details)
	case subject == "":
		bad["subject"] = "Write a subject."
	case utf8.RuneCountInString(subject) > MaxSubject:
		bad["subject"] = fmt.Sprintf("Keep the subject to %d letters or fewer. This is %d.", MaxSubject, utf8.RuneCountInString(subject))
	}
	out.Subject = subject
	body, ok := catalog.CleanText(in.Body, true)
	protected := mail.Protect(body, details)
	switch {
	case !ok || mail.HasPrivate(body) || mail.HasBidi(body):
		bad["body"] = "Remove the special characters."
	case unknownDetail(body, details) != "":
		bad["body"] = onlyDetails(unknownDetail(body, details), details)
	case strings.TrimSpace(body) == "":
		bad["body"] = "Write the email."
	case utf8.RuneCountInString(body) > MaxBody:
		bad["body"] = fmt.Sprintf("Keep the email to %d letters or fewer. This is %d.", MaxBody, utf8.RuneCountInString(body))
	case mail.DetailInAddress(protected):
		bad["body"] = "A link address cannot hold a detail like {first_name}. Use it in the words of the link instead."
	default:
		if msg := site.CheckEmailMarkdown(protected, MaxBody); msg != "" {
			bad["body"] = msg
		}
	}
	out.Body = body
	label, ok := catalog.CleanText(in.ButtonLabel, false)
	path := strings.TrimSpace(in.ButtonPath)
	switch {
	case !ok || mail.HasPrivate(label) || mail.HasBidi(label) || strings.ContainsAny(label, "{}"):
		bad["button_label"] = "Keep the button's words plain, on one line."
	case utf8.RuneCountInString(label) > MaxButtonLabel:
		bad["button_label"] = fmt.Sprintf("Keep the button to %d letters or fewer.", MaxButtonLabel)
	case label == "" && path != "":
		bad["button_label"] = "Name the button, or clear its page for an email with no button."
	}
	switch {
	case path == "" && label != "":
		bad["button_path"] = "Add the store page the button opens, like /shop."
	case path != "" && (!storePath.MatchString(path) || utf8.RuneCountInString(path) > MaxButtonPath):
		bad["button_path"] = "Use a page of the store that starts with one /, like /products/the-ranger."
	}
	out.ButtonLabel, out.ButtonPath = label, path
	return out, bad
}

// unknownDetail is the first {name} that may not be filled in, or "".
func unknownDetail(s string, details []string) string {
	for _, n := range mail.FindDetails(s) {
		if !slices.Contains(details, n) {
			return n
		}
	}
	return ""
}

func onlyDetails(name string, details []string) string {
	if len(details) == 1 {
		return fmt.Sprintf("Only {%s} can be filled in. Remove {%s}.", details[0], name)
	}
	names := make([]string, len(details))
	for i, d := range details {
		names[i] = "{" + d + "}"
	}
	return fmt.Sprintf("Only %s and %s can be filled in. Remove {%s}.", strings.Join(names[:len(names)-1], ", "), names[len(names)-1], name)
}

// defaults are the words a new email starts with, from the campaign: its title, its offer, and a button to its one
// piece or to the shop.
func defaults(c dbq.GetCampaignRow, pieces []dbq.ListCampaignProductsRow) EmailInput {
	offer := strings.TrimSpace(c.Offer)
	if offer == "" {
		offer = "There is something new at NORAVÉ."
	}
	d := EmailInput{Subject: c.Title, Body: "{first_name},\n\n" + offer + "\n\nEvery piece is made in small batches, and each one is finished by hand.",
		ButtonLabel: "See the pieces", ButtonPath: "/shop"}
	if len(pieces) == 1 {
		d.ButtonLabel, d.ButtonPath = "See the piece", "/products/"+pieces[0].Slug
	}
	return d
}

func emailRow(r dbq.CampaignEmailsRow) Email {
	return Email{ID: r.ID, Subject: r.Subject, Body: r.Body, ButtonLabel: r.ButtonLabel, ButtonPath: r.ButtonPath, State: r.State,
		SendAt: r.SendAt, HandedAt: r.HandedAt, StoppedAt: r.StoppedAt, People: int(r.People), Sent: int(r.Sent),
		Waiting: int(r.Waiting), SaidNo: int(r.SaidNo), CalledOff: int(r.CalledOff), Cannot: int(r.Cannot), Failed: int(r.Failed),
		Unsubscribed: int(r.Unsubscribed), UpdatedAt: r.UpdatedAt.UTC(), UpdatedBy: r.UpdatedByName, SentBy: r.SentByName}
}

// Emails answers a campaign's emails, the words a new one starts with, who they reach and what the code brought.
func (s *Service) Emails(ctx context.Context, a Actor, id string) (Emails, error) {
	if !s.mayView(a) {
		return Emails{}, forbidden("Your role does not see campaigns.")
	}
	if !auth.IsUUID(id) {
		return Emails{}, errNotFound
	}
	c, err := s.q.GetCampaign(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Emails{}, errNotFound
	} else if err != nil {
		return Emails{}, fmt.Errorf("read campaign: %w", err)
	}
	return s.emails(ctx, a, s.q, c)
}

func (s *Service) emails(ctx context.Context, a Actor, q *dbq.Queries, c dbq.GetCampaignRow) (Emails, error) {
	rows, err := q.CampaignEmails(ctx, c.ID)
	if err != nil {
		return Emails{}, fmt.Errorf("read campaign emails: %w", err)
	}
	pieces, err := q.ListCampaignProducts(ctx, c.ID)
	if err != nil {
		return Emails{}, fmt.Errorf("read campaign pieces: %w", err)
	}
	reach, err := q.CampaignEmailAudience(ctx, c.ID)
	if err != nil {
		return Emails{}, fmt.Errorf("read campaign reach: %w", err)
	}
	res, err := q.CampaignResults(ctx, dbq.CampaignResultsParams{Code: c.Code, Since: c.CreatedAt})
	if err != nil {
		return Emails{}, fmt.Errorf("read campaign results: %w", err)
	}
	out := Emails{Emails: make([]Email, 0, len(rows)), Defaults: defaults(c, pieces), Reach: int(reach.Reach), LeftOut: int(reach.LeftOut),
		Results: Results{Visits: int(res.Visits), PaidOrders: int(res.PaidOrders)}, DailyShare: DailyShare, TeamOnly: !s.everyone,
		CanEdit: s.mayEdit(a), CanSend: s.maySend(a), CanSeeLog: s.mayManage(a)}
	for _, r := range rows {
		out.Emails = append(out.Emails, emailRow(r))
	}
	return out, nil
}

// readLive reads a campaign that is not deleted, inside a transaction where it is locked.
func readLive(ctx context.Context, q *dbq.Queries, id string) (dbq.GetCampaignRow, error) {
	if _, err := lockLive(ctx, q, id); err != nil {
		return dbq.GetCampaignRow{}, err
	}
	c, err := q.GetCampaign(ctx, id)
	if err != nil {
		return dbq.GetCampaignRow{}, fmt.Errorf("read campaign: %w", err)
	}
	return c, nil
}

// lockEmail locks one of the campaign's emails.
func lockEmail(ctx context.Context, q *dbq.Queries, id, emailID string) (dbq.LockCampaignEmailRow, error) {
	if !auth.IsUUID(emailID) {
		return dbq.LockCampaignEmailRow{}, errEmailGone
	}
	e, err := q.LockCampaignEmail(ctx, dbq.LockCampaignEmailParams{ID: emailID, CampaignID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return e, errEmailGone
	}
	return e, err
}

// SaveEmail keeps a draft: a new one when emailID is empty, else the words of a draft. A saved email changes only
// while it is a draft.
func (s *Service) SaveEmail(ctx context.Context, a Actor, id, emailID string, in EmailInput) (Emails, error) {
	if !s.mayEdit(a) {
		return Emails{}, forbidden(noEdit)
	}
	clean, bad := checkEmail(in)
	if len(bad) > 0 {
		return Emails{}, invalid(bad)
	}
	var out Emails
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		c, err := readLive(ctx, q, id)
		if err != nil {
			return err
		}
		// The button must still fit once the campaign's code is added, or the code would quietly go missing.
		if d := discountOf(c, s.now()); d != nil && d.Works && clean.ButtonPath != "" {
			if _, ok := codeOn(clean.ButtonPath, d); !ok {
				return invalid(map[string]string{"button_path": "With the code " + d.Code + " added, this address is too long. Shorten it."})
			}
		}
		if emailID == "" {
			n, err := q.CampaignEmailCount(ctx, id)
			if err != nil {
				return err
			}
			if n >= MaxEmails {
				return errTooManyMail
			}
			if emailID, err = q.InsertCampaignEmail(ctx, dbq.InsertCampaignEmailParams{CampaignID: id, Subject: clean.Subject, Body: clean.Body,
				ButtonLabel: clean.ButtonLabel, ButtonPath: clean.ButtonPath, ByName: a.Name}); err != nil {
				return err
			}
		} else {
			cur, err := lockEmail(ctx, q, id, emailID)
			if err != nil {
				return err
			}
			if cur.State != "draft" {
				return errNotDraft
			}
			if cur.Subject == clean.Subject && cur.Body == clean.Body && cur.ButtonLabel == clean.ButtonLabel && cur.ButtonPath == clean.ButtonPath {
				out, err = s.emails(ctx, a, q, c)
				return err
			}
			if _, err := q.UpdateCampaignEmail(ctx, dbq.UpdateCampaignEmailParams{ID: emailID, Subject: clean.Subject, Body: clean.Body,
				ButtonLabel: clean.ButtonLabel, ButtonPath: clean.ButtonPath, ByName: a.Name}); err != nil {
				return err
			}
		}
		if err := record(ctx, q, a, audit.ActionCampaignEmailSaved, id, nil, map[string]any{"title": c.Title, "email": emailID, "subject": clean.Subject}); err != nil {
			return err
		}
		out, err = s.emails(ctx, a, q, c)
		return err
	})
	return out, err
}

// DeleteEmail deletes a draft. An email on its way is called back or stopped instead.
func (s *Service) DeleteEmail(ctx context.Context, a Actor, id, emailID string) (Emails, error) {
	if !s.mayEdit(a) {
		return Emails{}, forbidden(noEdit)
	}
	var out Emails
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		c, err := readLive(ctx, q, id)
		if err != nil {
			return err
		}
		cur, err := lockEmail(ctx, q, id, emailID)
		if err != nil {
			return err
		}
		if cur.State != "draft" {
			return errNotDraft
		}
		if _, err := q.DeleteCampaignEmail(ctx, emailID); err != nil {
			return err
		}
		if err := record(ctx, q, a, audit.ActionCampaignEmailDeleted, id, map[string]any{"title": c.Title, "email": emailID, "subject": cur.Subject}, nil); err != nil {
			return err
		}
		out, err = s.emails(ctx, a, q, c)
		return err
	})
	return out, err
}

// previewBody is what the store's preview route reads.
type previewBody struct {
	Channel     string `json:"channel"`
	Subject     string `json:"subject"`
	Body        string `json:"body"`
	ButtonLabel string `json:"button_label"`
	ButtonPath  string `json:"button_path"`
	Code        string `json:"code"`
	FullName    string `json:"full_name"`
	ImageKey    string `json:"image_key,omitempty"`
	ImageAlt    string `json:"image_alt,omitempty"`
}

// picture is a campaign's 16:9 thumbnail as its emails carry it (step 15g): its key on the media host and its
// description. The store shows it from its own media host; the zero value is no picture (journeys send none).
type picture struct{ Key, Alt string }

// thumbPicture is the campaign's thumbnail at the width an email shows it sharp (488 at twice the density). With no
// description of its own, the campaign's title stands in, so a mail app that shows no picture still says something.
func thumbPicture(variants []byte, alt *string, title string) picture {
	key := media.PickKey(variants, "16x9", 960)
	if key == "" {
		return picture{}
	}
	if a := strings.TrimSpace(text(alt)); a != "" {
		return picture{Key: key, Alt: a}
	}
	return picture{Key: key, Alt: title}
}

// callStore makes one signed call to the store and reads its answer into out. Any failure is the store not answering:
// the reason is logged, the person reads a plain line.
func (s *Service) callStore(ctx context.Context, path string, in, out any) error {
	if s.post == nil {
		return errStoreDown
	}
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	status, reply, err := s.post(ctx, path, b)
	if err != nil || status != http.StatusOK {
		slog.WarnContext(ctx, "The store did not take a campaign call", "path", path, "status", status, "error", err)
		return errStoreDown
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(reply, out); err != nil {
		slog.WarnContext(ctx, "The store's answer to a campaign call could not be read", "path", path, "error", err)
		return errStoreDown
	}
	return nil
}

// preview asks the store for the email as it sends it, {first_name} filled with name.
func (s *Service) preview(ctx context.Context, channel, code string, in EmailInput, name string, pic picture) (EmailPreview, error) {
	var out EmailPreview
	err := s.callStore(ctx, "/internal/v1/messages/preview", previewBody{Channel: channel, Subject: in.Subject, Body: in.Body,
		ButtonLabel: in.ButtonLabel, ButtonPath: in.ButtonPath, Code: code, FullName: name, ImageKey: pic.Key, ImageAlt: pic.Alt}, &out)
	return out, err
}

// sampleName fills {first_name} in a preview.
const sampleName = "Meher"

// PreviewEmail shows an email as shoppers get it, with a sample first name. Nothing is saved or sent.
func (s *Service) PreviewEmail(ctx context.Context, a Actor, id string, in EmailInput) (EmailPreview, error) {
	if !s.mayView(a) {
		return EmailPreview{}, forbidden("Your role does not see campaigns.")
	}
	clean, bad := checkEmail(in)
	if len(bad) > 0 {
		return EmailPreview{}, invalid(bad)
	}
	if err := s.exists(ctx, id); err != nil {
		return EmailPreview{}, err
	}
	c, err := s.q.GetCampaign(ctx, id)
	if err != nil {
		return EmailPreview{}, fmt.Errorf("read campaign: %w", err)
	}
	clean.ButtonPath = withCode(clean.ButtonPath, discountOf(c, s.now()))
	return s.preview(ctx, channelOffers, c.Code, clean, sampleName, thumbPicture(c.ThumbVariants, c.ThumbAlt, c.Title))
}

// TestEmail sends the email, as shoppers get it, to the member's own address, never one from the request: at most five
// an hour per member, counted from the audit log. Its links carry the campaign's code like the real one.
func (s *Service) TestEmail(ctx context.Context, a Actor, id string, in EmailInput) (TestResult, error) {
	if !s.mayEdit(a) {
		return TestResult{}, forbidden(noEdit)
	}
	clean, bad := checkEmail(in)
	if len(bad) > 0 {
		return TestResult{}, invalid(bad)
	}
	if err := s.exists(ctx, id); err != nil {
		return TestResult{}, err
	}
	c, err := s.q.GetCampaign(ctx, id)
	if err != nil {
		return TestResult{}, fmt.Errorf("read campaign: %w", err)
	}
	clean.ButtonPath = withCode(clean.ButtonPath, discountOf(c, s.now()))
	return s.sendTest(ctx, a, channelOffers, c.Code, clean, thumbPicture(c.ThumbVariants, c.ThumbAlt, c.Title), audit.EntityCampaign, id, c.Title)
}

// sendTest sends a checked email, as shoppers get it with the member's own name, to the member's own address: at most
// five an hour per member, campaign and journey tests together, counted from the audit log.
func (s *Service) sendTest(ctx context.Context, a Actor, channel, code string, clean EmailInput, pic picture, entity, id, title string) (TestResult, error) {
	to := strings.TrimSpace(a.Email)
	if to == "" {
		return TestResult{}, problem(http.StatusConflict, "NO_ADDRESS", "Your account has no email address to send the test to.", nil)
	}
	var m site.Mailer
	if s.mailer != nil {
		var err error
		if m, err = s.mailer(ctx); err != nil {
			return TestResult{}, fmt.Errorf("read email settings: %w", err)
		}
	}
	if m.Sender == nil {
		return TestResult{}, problem(http.StatusConflict, "EMAIL_NOT_SET_UP", "Email is not set up yet. Add the Resend key in Integrations.", nil)
	}
	n, err := s.q.CountAuditActionSince(ctx, dbq.CountAuditActionSinceParams{ActorID: a.ID, Action: audit.ActionCampaignEmailTestSent, Since: s.now().Add(-time.Hour)})
	if err != nil {
		return TestResult{}, fmt.Errorf("count test emails: %w", err)
	}
	if n >= testsPerHour {
		return TestResult{}, problem(http.StatusTooManyRequests, "TOO_MANY_EMAILS", fmt.Sprintf("You have sent %d test emails in the last hour. Try again later.", testsPerHour), nil)
	}
	letter, err := s.preview(ctx, channel, code, clean, a.Name, pic)
	if err != nil {
		return TestResult{}, err
	}
	if _, err := m.Sender.Send(ctx, mail.Message{From: m.From, To: to, Subject: "Test: " + letter.Subject, Text: letter.Text, HTML: letter.HTML}); err != nil {
		return TestResult{}, site.SendProblem(ctx, err)
	}
	masked := mail.MaskEmail(to)
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionCampaignEmailTestSent, Entity: entity, EntityID: id,
		After: map[string]any{"title": title, "subject": clean.Subject, "to": masked}}); err != nil {
		return TestResult{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Test of a campaign email sent by %s to %s", a.Name, masked), "campaign", title)
	return TestResult{SentTo: masked}, nil
}

// withCode adds the campaign's discount to a button's store path (?code=), so a tap puts it in the shopper's bag, but
// only while the code works; a path that would pass the store's limit stays as it is.
func withCode(path string, d *Discount) string {
	if out, ok := codeOn(path, d); ok {
		return out
	}
	return path
}

// codeOn is the path with the working code added, and whether it fits: false when there is no working code to add or
// the path would pass the store's limit.
func codeOn(path string, d *Discount) (string, bool) {
	if path == "" || d == nil || !d.Works {
		return path, false
	}
	u, err := url.Parse(path)
	if err != nil {
		return path, false
	}
	q := u.Query()
	q.Set("code", d.Code)
	u.RawQuery = q.Encode()
	out := u.String()
	return out, utf8.RuneCountInString(out) <= MaxButtonPath
}
