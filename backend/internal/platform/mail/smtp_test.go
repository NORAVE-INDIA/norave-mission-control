package mail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP is a small mail server that speaks just enough SMTP for the client: STARTTLS, AUTH PLAIN, MAIL,
// RCPT, DATA and QUIT. It keeps what it receives.
type fakeSMTP struct {
	t        *testing.T
	ln       net.Listener
	tls      *tls.Config
	client   *tls.Config
	user     string
	pass     string
	rcptCode int // 250, or a refusal such as 550 or 451

	mu       sync.Mutex
	received [][]byte
	rcpts    []string
	froms    []string
}

func newFakeSMTP(t *testing.T, user, pass string) *fakeSMTP {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "smtp.test"}, DNSNames: []string{"smtp.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{
		t: t, ln: ln, user: user, pass: pass, rcptCode: 250,
		tls:    &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12},
		client: &tls.Config{RootCAs: pool, ServerName: "smtp.test", MinVersion: tls.VersionTLS12},
	}
	go f.serve()
	t.Cleanup(func() { _ = ln.Close() })
	return f
}

// sender is a client pointed at the fake server.
func (f *fakeSMTP) sender(user, pass string) *SMTP {
	return &SMTP{
		Host: "smtp.test", Port: 587, Username: user, Password: pass, Timeout: 5 * time.Second, TLS: f.client,
		Dial: func(ctx context.Context, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", f.ln.Addr().String())
		},
	}
}

func (f *fakeSMTP) serve() {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.handle(conn)
	}
}

func (f *fakeSMTP) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	r := textproto.NewReader(bufio.NewReader(conn))
	say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
	say("220 smtp.test ready")
	secure, authed := false, false
	for {
		line, err := r.ReadLine()
		if err != nil {
			return
		}
		cmd := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			if secure {
				say("250-smtp.test")
				say("250 AUTH PLAIN")
			} else {
				say("250-smtp.test")
				say("250 STARTTLS")
			}
		case cmd == "STARTTLS":
			say("220 go ahead")
			tc := tls.Server(conn, f.tls)
			if err := tc.Handshake(); err != nil {
				return
			}
			conn, secure = tc, true
			r = textproto.NewReader(bufio.NewReader(conn))
		case strings.HasPrefix(cmd, "AUTH PLAIN"):
			parts := strings.Fields(line)
			raw, _ := base64.StdEncoding.DecodeString(parts[len(parts)-1])
			if string(raw) == "\x00"+f.user+"\x00"+f.pass {
				authed = true
				say("235 2.7.0 accepted")
			} else {
				say("535 5.7.8 Username and Password not accepted")
			}
		case strings.HasPrefix(cmd, "MAIL FROM:"):
			if !authed {
				say("530 5.7.0 Authentication required")
				continue
			}
			f.mu.Lock()
			f.froms = append(f.froms, line[len("MAIL FROM:"):])
			f.mu.Unlock()
			say("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			if f.rcptCode != 250 {
				say(fmt.Sprintf("%d 5.1.1 The email account that you tried to reach does not exist.", f.rcptCode))
				continue
			}
			f.mu.Lock()
			f.rcpts = append(f.rcpts, line[len("RCPT TO:"):])
			f.mu.Unlock()
			say("250 ok")
		case cmd == "DATA":
			say("354 go ahead")
			body, err := r.ReadDotBytes()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.received = append(f.received, body)
			f.mu.Unlock()
			say("250 2.0.0 OK queued")
		case cmd == "QUIT":
			say("221 bye")
			return
		default:
			say("502 not here")
		}
	}
}

func (f *fakeSMTP) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.received)
}

func testMessage() Message {
	return Message{
		From: "NORAVE <norave.india@gmail.com>", To: "Akash Boparai <akash@example.com>", ReplyTo: "norave.india@gmail.com",
		Subject: "Your invite to NORAVE Mission Control, Akash", Text: "Hello Akash,\n\nOpen the link below.",
		HTML: `<p>Hello Akash,</p><p><a href="https://mc.example/invite/abc">Set up my account</a></p>`,
	}
}

func TestSMTPSendsTextHTMLAndAttachment(t *testing.T) {
	f := newFakeSMTP(t, "norave.india@gmail.com", "abcdefghijklmnop")
	s := f.sender("norave.india@gmail.com", "abcdefghijklmnop")
	m := testMessage()
	pdf := []byte("%PDF-1.7 a small invoice " + strings.Repeat("x", 200))
	m.Attachments = []Attachment{{FileName: "NRV-2026-27-0001.pdf", Content: pdf}}

	id, err := s.Send(context.Background(), m)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if !strings.HasSuffix(id, "@gmail.com>") {
		t.Fatalf("message id: %q", id)
	}
	if f.count() != 1 || f.rcpts[0] != "<akash@example.com>" || f.froms[0] != "<norave.india@gmail.com>" {
		t.Fatalf("envelope: from %v to %v, %d emails", f.froms, f.rcpts, f.count())
	}

	msg, err := mail.ReadMessage(strings.NewReader(string(f.received[0])))
	if err != nil {
		t.Fatalf("the email does not parse: %v", err)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if subject != m.Subject || msg.Header.Get("To") != `"Akash Boparai" <akash@example.com>` || msg.Header.Get("Reply-To") != "<norave.india@gmail.com>" {
		t.Fatalf("headers: subject %q to %q reply %q", subject, msg.Header.Get("To"), msg.Header.Get("Reply-To"))
	}
	mt, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if mt != "multipart/mixed" {
		t.Fatalf("with an attachment the email is multipart/mixed, got %s", mt)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	alt, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	amt, aparams, _ := mime.ParseMediaType(alt.Header.Get("Content-Type"))
	if amt != "multipart/alternative" {
		t.Fatalf("first part: %s", amt)
	}
	ar := multipart.NewReader(alt, aparams["boundary"])
	var text, html string
	for {
		p, err := ar.NextPart()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(p) // the reader undoes quoted-printable
		switch {
		case strings.HasPrefix(p.Header.Get("Content-Type"), "text/plain"):
			text = string(b)
		case strings.HasPrefix(p.Header.Get("Content-Type"), "text/html"):
			html = string(b)
		}
	}
	if text != m.Text || html != m.HTML {
		t.Fatalf("bodies: text %q html %q", text, html)
	}
	att, err := mr.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	if att.FileName() != "NRV-2026-27-0001.pdf" || att.Header.Get("Content-Type") != "application/pdf" {
		t.Fatalf("attachment: %q %q", att.FileName(), att.Header.Get("Content-Type"))
	}
	raw, _ := io.ReadAll(att)
	got, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(string(raw), "\r\n", ""))
	if err != nil || string(got) != string(pdf) {
		t.Fatalf("the attached file came out different: %v", err)
	}
}

func TestSMTPWithoutAttachmentIsAlternativeOnly(t *testing.T) {
	f := newFakeSMTP(t, "u@gmail.com", "pw")
	if _, err := f.sender("u@gmail.com", "pw").Send(context.Background(), testMessage()); err != nil {
		t.Fatal(err)
	}
	msg, _ := mail.ReadMessage(strings.NewReader(string(f.received[0])))
	if mt, _, _ := mime.ParseMediaType(msg.Header.Get("Content-Type")); mt != "multipart/alternative" {
		t.Fatalf("want multipart/alternative, got %s", mt)
	}
}

func TestSMTPWrongAppPassword(t *testing.T) {
	f := newFakeSMTP(t, "u@gmail.com", "right")
	_, err := f.sender("u@gmail.com", "wrong").Send(context.Background(), testMessage())
	if !errors.Is(err, ErrSMTPNotAuthorized) {
		t.Fatalf("want not authorized, got %v", err)
	}
	if err := f.sender("u@gmail.com", "wrong").Check(context.Background()); !errors.Is(err, ErrSMTPNotAuthorized) {
		t.Fatalf("check with a wrong password: %v", err)
	}
	if err := f.sender("u@gmail.com", "right").Check(context.Background()); err != nil {
		t.Fatalf("check with the right password: %v", err)
	}
	if f.count() != 0 {
		t.Fatal("nothing should be sent by a check or a refused sign in")
	}
}

func TestSMTPRefusedAndBusyRecipients(t *testing.T) {
	f := newFakeSMTP(t, "u@gmail.com", "pw")
	f.rcptCode = 550
	_, err := f.sender("u@gmail.com", "pw").Send(context.Background(), testMessage())
	var rej *RejectedError
	if !errors.As(err, &rej) || !strings.Contains(rej.Reason, "does not exist") {
		t.Fatalf("a refused address should say why: %v", err)
	}
	f.rcptCode = 451
	if _, err := f.sender("u@gmail.com", "pw").Send(context.Background(), testMessage()); !errors.Is(err, ErrBusy) {
		t.Fatalf("a 4xx answer is busy, got %v", err)
	}
}

func TestSMTPRefusesHeaderInjection(t *testing.T) {
	f := newFakeSMTP(t, "u@gmail.com", "pw")
	m := testMessage()
	m.Subject = "Hello\r\nBcc: everyone@example.com"
	if _, err := f.sender("u@gmail.com", "pw").Send(context.Background(), m); err == nil {
		t.Fatal("a subject with a line break must be refused")
	}
	m = testMessage()
	m.To = "akash@example.com\r\nBcc: x@example.com"
	if _, err := f.sender("u@gmail.com", "pw").Send(context.Background(), m); err == nil {
		t.Fatal("an address with a line break must be refused")
	}
	if f.count() != 0 {
		t.Fatal("nothing may be sent")
	}
}

func TestSMTPUnreachable(t *testing.T) {
	s := &SMTP{Host: "smtp.test", Port: 587, Username: "u", Password: "p", Timeout: time.Second,
		Dial: func(context.Context, string) (net.Conn, error) { return nil, errors.New("refused") }}
	if _, err := s.Send(context.Background(), testMessage()); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("want unreachable, got %v", err)
	}
}

// A mail server that answers the door and then says nothing must not hold a
// save longer than its caller allows, even when the sender's own wait is longer.
func TestSMTPStuckServerEndsAtTheCallersDeadline(t *testing.T) {
	a, b := net.Pipe()
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	s := &SMTP{Host: "smtp.test", Port: 587, Username: "u", Password: "p", Timeout: 20 * time.Second,
		Dial: func(context.Context, string) (net.Conn, error) { return a, nil }}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := s.Send(ctx, testMessage()); err == nil {
		t.Fatal("a silent server must fail the send")
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("send waited %v, past the caller's 200ms", took)
	}
}

func TestNewGmailDropsSpacesFromTheAppPassword(t *testing.T) {
	s := NewGmail(" norave.india@gmail.com ", " abcd efgh ijkl mnop ")
	if s.Username != "norave.india@gmail.com" || s.Password != "abcdefghijklmnop" || s.Host != GmailHost || s.Port != GmailPort {
		t.Fatalf("gmail client: %+v", s)
	}
}

func TestRejectedErrorHasNoDoubleFullStop(t *testing.T) {
	e := &RejectedError{Reason: "Verify a domain first."}
	if got := e.Error() + "."; strings.Contains(got, "..") {
		t.Fatalf("double full stop: %q", got)
	}
}

func TestGmailFailuresNameGmailAndKeepTheirKind(t *testing.T) {
	for _, c := range []struct {
		err  error
		kind error
	}{{ErrSMTPNotAuthorized, ErrNotAuthorized}, {errSMTPBusy, ErrBusy}, {errSMTPUnreachable, ErrUnreachable}} {
		if !errors.Is(c.err, c.kind) || !strings.HasPrefix(c.err.Error(), "Gmail ") || strings.Contains(c.err.Error(), "Resend") {
			t.Errorf("%q should name Gmail and count as %q", c.err, c.kind)
		}
	}
}
