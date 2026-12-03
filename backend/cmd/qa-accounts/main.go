// Command qa-accounts makes (or refreshes) the QA test accounts that browser
// tests sign in with, so nobody has to use their own login:
//
//	go run ./cmd/qa-accounts <path-to-file>
//
// The accounts are qa-owner, qa-editor, qa-viewer, qa-operations, qa-admin and qa-finance at @qa.invalid, so every
// build can be tried as the owner and as a limited role (owner rule, every role
// every build). The owner stays first in the file. Each run gives them a new random password and a newly enrolled
// authenticator, clears failed sign ins and lockouts, and ends their old
// sessions. Passwords and authenticator secrets go only into the file, written
// with mode 0600, and never to the terminal or the logs.
//
// It refuses unless APP_ENV is set to development, and refuses a file inside a
// git working tree. The accounts work on development and staging, which share
// one database. The sign in code treats a @qa.invalid address on production as
// an email nobody has.
//
// Every change goes through the same code as a real person joining, and is
// audited with the actor "command line (<your os user>)".
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/team"
)

const usage = "usage: go run ./cmd/qa-accounts <path-to-file>"

type spec struct{ role, email, name string }

var specs = []spec{
	{auth.RoleOwner, "qa-owner" + auth.QAEmailSuffix, "QA Owner"},
	{auth.RoleEditor, "qa-editor" + auth.QAEmailSuffix, "QA Editor"},
	{auth.RoleViewer, "qa-viewer" + auth.QAEmailSuffix, "QA Viewer"},
	// The people who pack: their screens differ from the owner's (they mark and send again, never refund).
	{auth.RoleOperations, "qa-operations" + auth.QAEmailSuffix, "QA Operations"},
	// The other two roles, so a browser check can walk every role (S14b): admin (all but the Vault and live
	// payments) and finance (invoices and money, never packing).
	{auth.RoleAdmin, "qa-admin" + auth.QAEmailSuffix, "QA Admin"},
	{auth.RoleFinance, "qa-finance" + auth.QAEmailSuffix, "QA Finance"},
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("qa-accounts failed", "error", err)
		os.Exit(1)
	}
}

// teamOps is the part of the team service this command uses.
type teamOps interface {
	FindByEmail(ctx context.Context, email string) (dbq.AdminStaffUser, error)
	Invite(ctx context.Context, actor team.Actor, in team.InviteInput) (team.InviteResult, error)
	RenewInvite(ctx context.Context, actor team.Actor, id string) (team.InviteLink, error)
	Reset2FA(ctx context.Context, actor team.Actor, id string) (team.InviteLink, error)
	Update(ctx context.Context, actor team.Actor, id string, role, status *string) (team.Member, error)
	Unlock(ctx context.Context, actor team.Actor, id string) error
}

// authOps is the part of the sign in service this command uses.
type authOps interface {
	AcceptInvite(ctx context.Context, token, password string) (auth.EnrolStart, error)
	FinishEnrolment(ctx context.Context, token, mfaToken, code string, c auth.Client) (auth.EnrolResult, error)
	Logout(ctx context.Context, p *auth.Principal) error
}

func run(args []string) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	target := args[0]
	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	logging.Init(logging.OptionsFromEnv("MC", "35", os.Getenv))
	if err := requireDevelopment(os.Getenv); err != nil {
		return err
	}
	if err := refuseInsideGitTree(target); err != nil {
		return err
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is empty")
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-qa-accounts")
	if err != nil {
		return err
	}
	defer pool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	// dev is false for the team service on purpose: in development it logs every
	// new invite link, and these links must never reach a log.
	teamSvc := team.NewService(pool, cfg.PublicBaseURL, false, nil)
	authSvc := auth.NewService(pool, auth.Settings{
		PublicBaseURL: cfg.PublicBaseURL, SessionSecret: cfg.SessionSecret, TOTPKey: cfg.TOTPKey, Dev: true, AllowQA: true,
	}, nil, nil)

	accounts, err := ensureAll(ctx, teamSvc, authSvc)
	if err != nil {
		return err
	}
	if err := writeAccountsFile(target, time.Now(), accounts); err != nil {
		return err
	}
	fmt.Printf("%d QA accounts are ready.\nThe sign in details are in %s\n", len(accounts), target)
	return nil
}

func ensureAll(ctx context.Context, t teamOps, a authOps) ([]account, error) {
	actor := team.Actor{Name: audit.CommandLineActor(), System: true}
	out := make([]account, 0, len(specs))
	for _, s := range specs {
		acc, err := ensure(ctx, t, a, actor, s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.email, err)
		}
		out = append(out, acc)
	}
	return out, nil
}

// ensure makes the account if it is missing, or sends it back to the start of
// joining if it exists, then joins it with a new password and authenticator.
func ensure(ctx context.Context, t teamOps, a authOps, actor team.Actor, s spec) (account, error) {
	id, link, err := openInvite(ctx, t, actor, s)
	if err != nil {
		return account{}, err
	}
	token, err := inviteToken(link)
	if err != nil {
		return account{}, err
	}
	password, err := generatePassword()
	if err != nil {
		return account{}, err
	}
	enrol, err := a.AcceptInvite(ctx, token, password)
	if err != nil {
		return account{}, fmt.Errorf("accept invite: %w", err)
	}
	code, err := totp.GenerateCode(enrol.Secret, time.Now())
	if err != nil {
		return account{}, fmt.Errorf("make first code: %w", err)
	}
	res, err := a.FinishEnrolment(ctx, token, enrol.MFAToken, code, auth.Client{})
	if err != nil {
		return account{}, fmt.Errorf("finish enrolment: %w", err)
	}
	// Joining signs the person in. Nobody uses that session, so it ends at once.
	if err := a.Logout(ctx, &auth.Principal{SessionID: res.Session.ID, StaffID: id, FullName: s.name, Email: s.email, Role: s.role}); err != nil {
		return account{}, fmt.Errorf("end the joining session: %w", err)
	}
	if err := t.Unlock(ctx, actor, id); err != nil {
		return account{}, fmt.Errorf("clear failed sign ins: %w", err)
	}
	return account{Role: s.role, Email: s.email, Password: password, TOTPSecret: enrol.Secret}, nil
}

// openInvite leaves the account invited with the right role and returns its id
// and a live invite link. A new account is invited. An existing one is enabled
// if needed, given the right role (which ends its sessions), and then either
// gets a new invite (still invited) or has its password and authenticator
// cleared and its sessions ended (already joined).
func openInvite(ctx context.Context, t teamOps, actor team.Actor, s spec) (string, string, error) {
	st, err := t.FindByEmail(ctx, s.email)
	var p *httpapi.Problem
	if errors.As(err, &p) && p.Code == "NOT_FOUND" {
		res, err := t.Invite(ctx, actor, team.InviteInput{Email: s.email, FullName: s.name, Role: s.role})
		if err != nil {
			return "", "", fmt.Errorf("invite: %w", err)
		}
		return res.Member.ID, res.URL, nil
	}
	if err != nil {
		return "", "", err
	}
	if st.Status == "disabled" {
		active := "active"
		if _, err := t.Update(ctx, actor, st.ID, nil, &active); err != nil {
			return "", "", fmt.Errorf("enable: %w", err)
		}
	}
	if st.Role != s.role {
		role := s.role
		if _, err := t.Update(ctx, actor, st.ID, &role, nil); err != nil {
			return "", "", fmt.Errorf("set role: %w", err)
		}
	}
	st, err = t.FindByEmail(ctx, s.email)
	if err != nil {
		return "", "", err
	}
	var link team.InviteLink
	if st.Status == "invited" {
		link, err = t.RenewInvite(ctx, actor, st.ID)
	} else {
		link, err = t.Reset2FA(ctx, actor, st.ID)
	}
	if err != nil {
		return "", "", fmt.Errorf("new invite: %w", err)
	}
	return st.ID, link.URL, nil
}
