package site

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/httprate"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/mail"
)

// Mailer is how the test email goes out: the sender and the address it comes from. A nil Sender means email is
// not set up yet. The app gives the site the same one the invoices use.
type Mailer struct {
	Sender mail.Sender
	From   string
}

// WithMailer reads the email settings on each test, so saving the key in Integrations is all it takes.
func (s *Service) WithMailer(f func(context.Context) (Mailer, error)) *Service {
	s.mailer = f
	return s
}

// EmailDraft is the wording a person is writing, not saved yet.
type EmailDraft struct {
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// EmailPreview is the email as a customer would see it, with sample details.
type EmailPreview struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Text    string `json:"text"`
}

// EmailTestResult is the answer of a test: where it went, masked.
type EmailTestResult struct {
	SentTo string `json:"sent_to"`
}

const (
	emailTestsPerHour   = 5
	emailPreviewsPerMin = 60
)

func (k emailKind) render(t EmailTemplate, vals map[string]string, storeURL, brand, contact string) EmailPreview {
	details := make([]mail.Detail, len(k.Details))
	for i, d := range k.Details {
		max := d.Max
		if max == 0 {
			max = defaultMaxValue
		}
		details[i] = mail.Detail{Name: d.Name, Value: mail.CleanDetail(vals[d.Name], max)}
	}
	in := mail.CustomerInput{Subject: t.Subject, Body: t.Body, Details: details, StoreURL: storeURL, Brand: brand, ContactEmail: contact}
	if k.Card {
		in.Card = codeCard(vals, storeURL)
	}
	out := mail.RenderCustomer(in)
	return EmailPreview{Subject: out.Subject, HTML: out.HTML, Text: out.Text}
}

// codeCard is the kept code's card. Its button opens the store with ?code=, which keeps the code for the bag and
// checkout (store proxy.ts), so the shopper never has to copy it.
func codeCard(vals map[string]string, storeURL string) *mail.CodeCard {
	code := mail.CleanDetail(vals["code"], defaultMaxValue)
	c := &mail.CodeCard{Label: "Kept for you", Code: code, Offer: vals["offer"], Note: vals["dates_line"], Button: "Use my code"}
	if base := strings.TrimRight(storeURL, "/"); base != "" && code != "" {
		c.Href = base + "/?code=" + url.QueryEscape(code)
	}
	return c
}

func (k emailKind) samples() map[string]string {
	out := make(map[string]string, len(k.Details))
	for _, d := range k.Details {
		out[d.Name] = d.Sample
	}
	return out
}

// publishedDoc reads the published site payload (a stand in for it is set in tests only).
func (s *Service) publishedDoc(ctx context.Context) (map[string]any, bool, error) {
	if s.publishedPayload != nil {
		return s.publishedPayload(ctx)
	}
	d, ok, err := s.published(ctx)
	return d.payload, ok, err
}

// CustomerEmail writes the email of one kind for a real customer from the published wording. When the published
// wording cannot be read, no longer passes today's rules or names a detail the email lost, the default wording is
// used and a warning is logged: a customer never gets a literal {name} and a send is never blocked. vals holds the
// details by name, brand and contact fill the footer.
func (s *Service) CustomerEmail(ctx context.Context, kind string, vals map[string]string, brand, contact string) (subject, html, text string, err error) {
	k, ok := emailKindOf(kind)
	if !ok {
		return "", "", "", fmt.Errorf("unknown customer email %q", kind)
	}
	t := EmailTemplate{Subject: k.Subject, Body: k.Body}
	payload, has, rerr := s.publishedDoc(ctx)
	switch {
	case rerr != nil:
		slog.WarnContext(ctx, "Customer email wording could not be read, using the default", "kind", kind, "error", rerr)
	case has:
		stored := emailsOf(payload)[kind]
		if _, bad := checkEmailTemplate(k, stored); len(bad) > 0 {
			slog.WarnContext(ctx, "Published customer email wording fails the rules, using the default", "kind", kind, "problems", bad)
		} else {
			t = stored
		}
	}
	out := k.render(t, vals, s.storeBase, brand, contact)
	return out.Subject, out.HTML, out.Text, nil
}

// ShopperEmail writes an email Mission Control sends a shopper itself (a code kept for them), with the brand and
// the care email of the published site (the starter's brand before anything is published).
func (s *Service) ShopperEmail(ctx context.Context, kind string, vals map[string]string) (subject, html, text string, err error) {
	doc, _, err := s.publishedDoc(ctx)
	if err != nil {
		return "", "", "", fmt.Errorf("read the brand name: %w", err)
	}
	brand := strings.TrimSpace(brandOf(doc).Name)
	if brand == "" {
		brand = brandOf(Starter()).Name
	}
	vals = maps.Clone(vals) // the caller's map stays as it was
	vals["brand"] = brand
	return s.CustomerEmail(ctx, kind, vals, brand, contactOf(doc).Email)
}

// checkDraft validates a draft of one email, as a 422 with the fields when it is refused.
func checkDraft(in EmailDraft) (emailKind, EmailTemplate, error) {
	k, ok := emailKindOf(in.Kind)
	if !ok {
		return k, EmailTemplate{}, &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "That email does not exist.", Fields: map[string]string{"kind": "That email does not exist."}}
	}
	t, bad := checkEmailTemplate(k, EmailTemplate{Subject: in.Subject, Body: in.Body})
	if len(bad) > 0 {
		return k, t, &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the highlighted fields.", Fields: bad}
	}
	return k, t, nil
}

// PreviewEmail renders a draft with sample details. Nothing is saved or sent.
func (s *Service) PreviewEmail(in EmailDraft) (*EmailPreview, error) {
	k, t, err := checkDraft(in)
	if err != nil {
		return nil, err
	}
	out := k.render(t, k.samples(), s.storeBase, "NORAVÉ", "")
	return &out, nil
}

var errEmailNotSetUp = &httpapi.Problem{Status: http.StatusConflict, Code: "EMAIL_NOT_SET_UP", Message: "Email is not set up yet. Add the Resend key in Integrations."}

func (s *Service) testsSent(ctx context.Context, actorID string, since time.Time) (int64, error) {
	if s.emailTestCount != nil {
		return s.emailTestCount(ctx, actorID, since)
	}
	return s.q.CountAuditActionSince(ctx, dbq.CountAuditActionSinceParams{ActorID: actorID, Action: audit.ActionSiteEmailTestSent, Since: since})
}

func (s *Service) logTest(ctx context.Context, actor Actor, kind, masked string) error {
	if s.emailTestLog != nil {
		return s.emailTestLog(ctx, actor, kind, masked)
	}
	return record(ctx, s.q, actor, audit.ActionSiteEmailTestSent, "home", nil, map[string]any{"kind": kind, "to": masked})
}

// SendEmailTest sends a draft with sample details to the signed in person's own address, never to one from the
// request. At most five an hour per person, counted from the audit log so a restart does not reset it. The count
// is read before the send, so two tests at the same moment can both pass it.
func (s *Service) SendEmailTest(ctx context.Context, actor Actor, to string, in EmailDraft) (*EmailTestResult, error) {
	k, t, err := checkDraft(in)
	if err != nil {
		return nil, err
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return nil, &httpapi.Problem{Status: http.StatusConflict, Code: "NO_ADDRESS", Message: "Your account has no email address to send the test to."}
	}
	var m Mailer
	if s.mailer != nil {
		if m, err = s.mailer(ctx); err != nil {
			return nil, fmt.Errorf("read email settings: %w", err)
		}
	}
	if m.Sender == nil {
		return nil, errEmailNotSetUp
	}
	n, err := s.testsSent(ctx, actor.ID, s.now().Add(-time.Hour))
	if err != nil {
		return nil, fmt.Errorf("count email tests: %w", err)
	}
	if n >= emailTestsPerHour {
		return nil, &httpapi.Problem{Status: http.StatusTooManyRequests, Code: "TOO_MANY_EMAILS", Message: fmt.Sprintf("You have sent %d test emails in the last hour. Try again later.", emailTestsPerHour)}
	}
	out := k.render(t, k.samples(), s.storeBase, "NORAVÉ", "")
	if _, err := m.Sender.Send(ctx, mail.Message{From: m.From, To: to, Subject: "Test: " + out.Subject, Text: out.Text, HTML: out.HTML}); err != nil {
		return nil, SendProblem(ctx, err)
	}
	masked := mail.MaskEmail(to)
	if err := s.logTest(ctx, actor, k.Key, masked); err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Test %s sent by %s to %s", strings.ToLower(k.Title), actor.Name, masked))
	return &EmailTestResult{SentTo: masked}, nil
}

// SendProblem turns a failed test send into a message the person can act on (the campaign emails' test uses it too).
func SendProblem(ctx context.Context, err error) error {
	slog.WarnContext(ctx, "Test email could not be sent", "error", err)
	var rej *mail.RejectedError
	switch {
	case errors.As(err, &rej):
		return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "EMAIL_REFUSED", Message: rej.Error() + "."}
	case errors.Is(err, mail.ErrNotAuthorized):
		return &httpapi.Problem{Status: http.StatusConflict, Code: "EMAIL_NOT_SET_UP", Message: err.Error() + "."}
	case errors.Is(err, mail.ErrBusy), errors.Is(err, mail.ErrUnreachable):
		return &httpapi.Problem{Status: http.StatusServiceUnavailable, Code: "EMAIL_UNAVAILABLE", Message: err.Error() + ". Nothing was sent."}
	}
	return fmt.Errorf("send test email: %w", err)
}

// limitEmailPreview allows emailPreviewsPerMin previews a minute per signed in person, enough for typing with a
// short pause, then answers 429. The count lives in this process.
func limitEmailPreview() func(http.Handler) http.Handler {
	return httprate.LimitBy(emailPreviewsPerMin, time.Minute,
		func(r *http.Request) (string, error) {
			if p, ok := auth.FromContext(r.Context()); ok {
				return p.StaffID, nil
			}
			return "", nil
		},
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", strconv.Itoa(60))
			httpapi.Error(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Too many previews. Please wait a moment and try again.", nil)
		}),
	)
}

func (h *handler) emailPreview(w http.ResponseWriter, r *http.Request) {
	var req EmailDraft
	if !decodeBody(w, r, &req) {
		return
	}
	out, err := h.s.PreviewEmail(req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, out)
}

// emailTest has no address in its request on purpose: the test goes to the signed in person's own address.
func (h *handler) emailTest(w http.ResponseWriter, r *http.Request) {
	var req EmailDraft
	if !decodeBody(w, r, &req) {
		return
	}
	p, _ := auth.FromContext(r.Context())
	ctx, cancel := deadline(r)
	defer cancel()
	res, err := h.s.SendEmailTest(ctx, actorOf(r), p.Email, req)
	if err != nil {
		httpapi.Fail(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, res)
}
