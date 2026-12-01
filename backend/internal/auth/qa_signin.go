package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// ErrQASignInOff is a QA sign in where it may not happen: anywhere but a local development run, a role with no QA
// account, or an account that is not a QA one.
var ErrQASignInOff = errors.New("auth: QA sign in is not available here")

// QASignIn opens a session for a local QA test account (qa-owner, qa-editor, qa-viewer, qa-finance and so on at
// @qa.invalid) without a password, so a browser check (Claude in Chrome, Playwright) signs in by itself and the
// owner is never asked. Only where QA accounts are allowed (local development: never staging or production), only
// for an account that is a QA one and is active.
func (s *Service) QASignIn(ctx context.Context, role string, c Client) (SessionResult, error) {
	if !s.set.AllowQA || !validRole(role) {
		return SessionResult{}, ErrQASignInOff
	}
	email := "qa-" + role + QAEmailSuffix
	var out SessionResult
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		st, err := q.GetStaffByEmail(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrQASignInOff
		}
		if err != nil {
			return fmt.Errorf("read QA account: %w", err)
		}
		if !IsQAEmail(st.Email) || st.Status != "active" {
			return ErrQASignInOff
		}
		out, err = s.newSession(ctx, q, st, c)
		return err
	})
	if err == nil {
		slog.WarnContext(ctx, "QA account signed in without a password, for a local browser check", "account", email)
	}
	return out, err
}

func validRole(role string) bool {
	for _, r := range []string{RoleOwner, RoleAdmin, RoleEditor, RoleOperations, RoleFinance, RoleViewer} {
		if role == r {
			return true
		}
	}
	return false
}

// QALinkLife is how long a QA sign in link works after it is made.
const QALinkLife = 2 * time.Minute

// QALinkSignature signs a QA sign in link for role until exp (Unix seconds) with the run's own SESSION_SECRET, which
// only this computer has: no web page can make one. cmd/qa-link prints the link.
func QALinkSignature(secret, role string, exp int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("norave.qa-sign-in.v1|" + role + "|" + strconv.FormatInt(exp, 10)))
	return hex.EncodeToString(mac.Sum(nil))
}

// qaLinkOK checks a QA sign in link: made with this run's secret, not past its time and never set further ahead than
// one link's life.
func (s *Service) qaLinkOK(role, exp, sig string) bool {
	n, err := strconv.ParseInt(exp, 10, 64)
	now := s.now().Unix()
	if err != nil || s.set.SessionSecret == "" || n < now || n > now+int64(QALinkLife.Seconds()) {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(QALinkSignature(s.set.SessionSecret, role, n)))
}

// fromThisComputer is a request from a loopback address (the browser, or the web app passing /v1 through).
func fromThisComputer(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}
