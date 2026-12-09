package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Gmail sends through Gmail's own mail server with an app password made in the Google account. It needs no
// domain, sends to anyone, and Google allows about 500 emails a day from a personal account. Nothing here is
// logged but the outcome.
const (
	GmailHost = "smtp.gmail.com"
	GmailPort = 587
)

// serviceError is a failure worded for the service that had it, which still counts as the shared kind
// (ErrNotAuthorized, ErrBusy, ErrUnreachable) for errors.Is.
type serviceError struct {
	msg  string
	kind error
}

func (e *serviceError) Error() string { return e.msg }
func (e *serviceError) Unwrap() error { return e.kind }

// What can go wrong with Gmail, in words the owner can act on.
var (
	ErrSMTPNotAuthorized = &serviceError{"Gmail did not accept the address and app password. Check them in Integrations", ErrNotAuthorized}
	errSMTPBusy          = &serviceError{"Gmail is busy right now. Try again in a minute", ErrBusy}
	errSMTPUnreachable   = &serviceError{"Gmail could not be reached. Try again in a minute", ErrUnreachable}
)

// SMTP sends over SMTP with STARTTLS and a username and password.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	Timeout  time.Duration
	// Dial opens the connection; tests replace it.
	Dial func(ctx context.Context, addr string) (net.Conn, error)
	// TLS is the STARTTLS setting; nil uses the host name with TLS 1.2 or newer. Tests replace it.
	TLS *tls.Config
}

// NewGmail returns a sender for a Gmail address and its app password. Google shows the app password in groups
// of four with spaces, which are removed here.
func NewGmail(address, appPassword string) *SMTP {
	return &SMTP{
		Host: GmailHost, Port: GmailPort, Username: strings.TrimSpace(address),
		Password: strings.ReplaceAll(strings.TrimSpace(appPassword), " ", ""), Timeout: 20 * time.Second,
	}
}

func (s *SMTP) dial(ctx context.Context) (*smtp.Client, error) {
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	dctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	var conn net.Conn
	var err error
	if s.Dial != nil {
		conn, err = s.Dial(dctx, addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(dctx, "tcp", addr)
	}
	if err != nil {
		return nil, errSMTPUnreachable
	}
	// One deadline for the whole conversation, so a stuck server cannot hold a request; a caller's sooner one wins.
	end := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(end) {
		end = d
	}
	_ = conn.SetDeadline(end)
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		_ = conn.Close()
		return nil, errSMTPUnreachable
	}
	cfg := s.TLS
	if cfg == nil {
		cfg = &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	}
	if err := c.StartTLS(cfg); err != nil {
		_ = c.Close()
		return nil, errSMTPUnreachable
	}
	if err := c.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
		_ = c.Close()
		var te *textproto.Error
		if errors.As(err, &te) && te.Code >= 500 {
			return nil, ErrSMTPNotAuthorized
		}
		return nil, errSMTPUnreachable
	}
	return c, nil
}

// Check signs in to the mail server without sending anything.
func (s *SMTP) Check(ctx context.Context) error {
	c, err := s.dial(ctx)
	if err != nil {
		return err
	}
	_ = c.Quit()
	return nil
}

// Send implements Sender. The id is the Message-ID of the email.
func (s *SMTP) Send(ctx context.Context, m Message) (string, error) {
	if NoMailbox(m.To) {
		return "", ErrNoMailbox
	}
	from, err := mail.ParseAddress(m.From)
	if err != nil {
		return "", fmt.Errorf("sender address: %w", err)
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return "", &RejectedError{Reason: "the address " + m.To + " does not look like an email address"}
	}
	id, raw, err := buildMIME(m, from, to, time.Now())
	if err != nil {
		return "", err
	}
	c, err := s.dial(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = c.Close() }()
	if err := c.Mail(from.Address); err != nil {
		return "", smtpRefused(err)
	}
	if err := c.Rcpt(to.Address); err != nil {
		return "", smtpRefused(err)
	}
	w, err := c.Data()
	if err != nil {
		return "", smtpRefused(err)
	}
	if _, err := w.Write(raw); err != nil {
		return "", errSMTPUnreachable
	}
	if err := w.Close(); err != nil {
		return "", smtpRefused(err)
	}
	_ = c.Quit()
	return id, nil
}

// smtpRefused turns a refusal into words: a 5xx answer is the server saying no, a 4xx one is busy, anything else
// is the network.
func smtpRefused(err error) error {
	var te *textproto.Error
	if errors.As(err, &te) {
		if te.Code >= 400 && te.Code < 500 {
			return errSMTPBusy
		}
		if te.Code >= 500 {
			return &RejectedError{Reason: strings.TrimSpace(te.Msg)}
		}
	}
	return errSMTPUnreachable
}

// noBreaks refuses a header value with a line break, so nothing typed can add headers of its own.
func noBreaks(v string) error {
	if strings.ContainsAny(v, "\r\n") {
		return errors.New("a header cannot contain a line break")
	}
	return nil
}

// buildMIME writes the email: plain text and HTML alternatives, and any attachments.
func buildMIME(m Message, from, to *mail.Address, now time.Time) (string, []byte, error) {
	for _, v := range []string{m.Subject, m.ReplyTo, m.From, m.To} {
		if err := noBreaks(v); err != nil {
			return "", nil, err
		}
	}
	idBytes := make([]byte, 12)
	if _, err := rand.Read(idBytes); err != nil {
		return "", nil, err
	}
	domain := from.Address[strings.LastIndex(from.Address, "@")+1:]
	id := "<" + hex.EncodeToString(idBytes) + "@" + domain + ">"

	var body bytes.Buffer
	outer := multipart.NewWriter(&body)
	alt := outer
	var altBody bytes.Buffer
	if len(m.Attachments) > 0 {
		alt = multipart.NewWriter(&altBody)
	}
	if err := writePart(alt, "text/plain; charset=utf-8", m.Text); err != nil {
		return "", nil, err
	}
	if m.HTML != "" {
		if err := writePart(alt, "text/html; charset=utf-8", m.HTML); err != nil {
			return "", nil, err
		}
	}
	contentType := "multipart/alternative; boundary=" + outer.Boundary()
	if len(m.Attachments) > 0 {
		if err := alt.Close(); err != nil {
			return "", nil, err
		}
		h := textproto.MIMEHeader{}
		h.Set("Content-Type", "multipart/alternative; boundary="+alt.Boundary())
		pw, err := outer.CreatePart(h)
		if err != nil {
			return "", nil, err
		}
		if _, err := pw.Write(altBody.Bytes()); err != nil {
			return "", nil, err
		}
		for _, a := range m.Attachments {
			if err := writeAttachment(outer, a); err != nil {
				return "", nil, err
			}
		}
		contentType = "multipart/mixed; boundary=" + outer.Boundary()
	}
	if err := outer.Close(); err != nil {
		return "", nil, err
	}

	var head bytes.Buffer
	header := func(k, v string) { head.WriteString(k + ": " + v + "\r\n") }
	header("From", from.String())
	header("To", to.String())
	if m.ReplyTo != "" {
		if r, err := mail.ParseAddress(m.ReplyTo); err == nil {
			header("Reply-To", r.String())
		}
	}
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", id)
	header("MIME-Version", "1.0")
	header("Content-Type", contentType)
	head.WriteString("\r\n")
	return id, append(head.Bytes(), body.Bytes()...), nil
}

func writePart(w *multipart.Writer, contentType, text string) error {
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", contentType)
	h.Set("Content-Transfer-Encoding", "quoted-printable")
	pw, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	qp := quotedprintable.NewWriter(pw)
	if _, err := qp.Write([]byte(text)); err != nil {
		return err
	}
	return qp.Close()
}

func writeAttachment(w *multipart.Writer, a Attachment) error {
	name := strings.Map(func(r rune) rune {
		if r == '"' || r == '\r' || r == '\n' || r == '\\' {
			return '_'
		}
		return r
	}, a.FileName)
	kind := mime.TypeByExtension(filepath.Ext(name))
	if kind == "" {
		kind = "application/octet-stream"
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", kind)
	h.Set("Content-Transfer-Encoding", "base64")
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	pw, err := w.CreatePart(h)
	if err != nil {
		return err
	}
	enc := base64.StdEncoding.EncodeToString(a.Content)
	for len(enc) > 76 {
		if _, err := pw.Write([]byte(enc[:76] + "\r\n")); err != nil {
			return err
		}
		enc = enc[76:]
	}
	_, err = pw.Write([]byte(enc + "\r\n"))
	return err
}
