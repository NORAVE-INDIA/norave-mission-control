// Package mail sends email through Resend (https://resend.com/docs/api-reference/emails/send-email). The key
// and the sender address are saved in Integrations; nothing here is logged but the outcome.
package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

// DefaultBase is Resend's API address.
const DefaultBase = "https://api.resend.com"

// TestSender is Resend's own sender address. Without a verified domain it only delivers to the address the
// Resend account was opened with, which is enough to try sending.
const TestSender = "NORAVÉ <onboarding@resend.dev>"

// What can go wrong, in words the owner can act on.
var (
	ErrNotAuthorized = errors.New("Resend did not accept the API key. Check it in Integrations")
	ErrBusy          = errors.New("Resend is busy right now. Try again in a minute")
	ErrUnreachable   = errors.New("Resend could not be reached. Try again in a minute")
)

// RejectedError is Resend refusing this email, with its own reason (for example a sender domain that is not
// verified yet).
type RejectedError struct{ Reason string }

// Error ends without a full stop, so callers can add one (Resend's own reasons often end with one).
func (e *RejectedError) Error() string {
	return "Resend refused the email: " + strings.TrimRight(e.Reason, ". ")
}

// ErrNoMailbox is an address on a domain kept for tests (RFC 6761: .invalid, .test, .example, .localhost). It can
// never receive email, so it is refused before anything is sent: a test account never bounces into the shop's inbox.
var ErrNoMailbox = &RejectedError{Reason: "this is a test address, which can never receive email"}

// NoMailbox reports whether an address is on a domain kept for tests. An address that cannot be read is not.
func NoMailbox(addr string) bool {
	a, err := mail.ParseAddress(addr)
	if err != nil {
		return false
	}
	domain := strings.ToLower(a.Address[strings.LastIndex(a.Address, "@")+1:])
	tld := domain[strings.LastIndex(domain, ".")+1:]
	return tld == "invalid" || tld == "test" || tld == "example" || tld == "localhost"
}

// Attachment is a file sent with the email.
type Attachment struct {
	FileName string
	Content  []byte
}

// Message is one email.
type Message struct {
	From        string
	To          string
	ReplyTo     string
	Subject     string
	Text        string
	HTML        string
	Attachments []Attachment
}

// Sender sends email. Tests use a fake.
type Sender interface {
	Send(ctx context.Context, m Message) (id string, err error)
}

// Resend sends through the Resend API.
type Resend struct {
	APIKey string
	Base   string
	HTTP   *http.Client
}

// NewResend returns a Resend client for the key.
func NewResend(key string) *Resend {
	return &Resend{APIKey: key, Base: DefaultBase, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

type attachmentJSON struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
}

type sendJSON struct {
	From        string           `json:"from"`
	To          []string         `json:"to"`
	ReplyTo     []string         `json:"reply_to,omitempty"`
	Subject     string           `json:"subject"`
	Text        string           `json:"text,omitempty"`
	HTML        string           `json:"html,omitempty"`
	Attachments []attachmentJSON `json:"attachments,omitempty"`
}

type errorJSON struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

// Send implements Sender.
func (r *Resend) Send(ctx context.Context, m Message) (string, error) {
	if NoMailbox(m.To) {
		return "", ErrNoMailbox
	}
	body := sendJSON{From: m.From, To: []string{m.To}, Subject: m.Subject, Text: m.Text, HTML: m.HTML}
	if m.ReplyTo != "" {
		body.ReplyTo = []string{m.ReplyTo}
	}
	for _, a := range m.Attachments {
		body.Attachments = append(body.Attachments, attachmentJSON{Filename: a.FileName, Content: base64.StdEncoding.EncodeToString(a.Content)})
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("mail: encode: %w", err)
	}
	status, out, err := r.do(ctx, http.MethodPost, "/emails", raw)
	if err != nil {
		return "", err
	}
	if status/100 != 2 {
		return "", failure(status, out)
	}
	var ok struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(out, &ok) // the id is only for the log; a send that went through is not undone by a bad body
	return ok.ID, nil
}

// Check asks Resend whether the key works without sending anything. A key limited to sending is answered
// "restricted", which still proves the key is real.
func (r *Resend) Check(ctx context.Context) error {
	status, out, err := r.do(ctx, http.MethodGet, "/domains", nil)
	if err != nil {
		return err
	}
	if status/100 == 2 {
		return nil
	}
	var e errorJSON
	_ = json.Unmarshal(out, &e)
	if status == http.StatusUnauthorized && e.Name == "restricted_api_key" {
		return nil
	}
	return failure(status, out)
}

func (r *Resend) do(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(r.Base, "/")+path, rd)
	if err != nil {
		return 0, nil, fmt.Errorf("mail: request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "norave-mission-control")
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return 0, nil, ErrUnreachable
	}
	defer func() { _ = resp.Body.Close() }()
	out, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return 0, nil, ErrUnreachable
	}
	return resp.StatusCode, out, nil
}

// failure turns a Resend error answer into one of the errors above.
func failure(status int, out []byte) error {
	var e errorJSON
	_ = json.Unmarshal(out, &e)
	switch {
	case status == http.StatusUnauthorized || (status == http.StatusForbidden && e.Name == "invalid_api_key"):
		return ErrNotAuthorized
	case status == http.StatusTooManyRequests:
		return ErrBusy
	case status >= 500:
		return ErrUnreachable
	}
	reason := strings.TrimSpace(e.Message)
	if reason == "" {
		reason = fmt.Sprintf("answer %d", status)
	}
	return &RejectedError{Reason: reason}
}
