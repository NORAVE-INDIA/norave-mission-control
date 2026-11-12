// Command admin is the operator's break glass tool for Mission Control access:
//
//	go run ./cmd/admin invite <email>     new invite link for someone who has not joined yet
//	go run ./cmd/admin reset-2fa <email>  clear a person's password and 2FA, print a new invite link
//	go run ./cmd/admin unlock <email>     clear a person's failed sign ins and lockout
//	go run ./cmd/admin list               names, roles, statuses and whether 2FA is on
//
// It talks to the database in DATABASE_URL (the app role) and works in every
// environment with only APP_ENV, DATABASE_URL and PUBLIC_BASE_URL set, so
// APP_ENV must be set on purpose. Every change is audited with
// the actor "command line (<your os user>)".
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/logging"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/team"
)

const usage = "usage: admin invite <email> | reset-2fa <email> | unlock <email> | list"

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("admin command failed", "error", err)
		os.Exit(1)
	}
}

// ops is the part of the team service the commands use.
type ops interface {
	List(ctx context.Context) ([]team.Member, error)
	FindByEmail(ctx context.Context, email string) (dbq.AdminStaffUser, error)
	RenewInvite(ctx context.Context, actor team.Actor, id string) (team.InviteLink, error)
	Reset2FA(ctx context.Context, actor team.Actor, id string) (team.InviteLink, error)
	Unlock(ctx context.Context, actor team.Actor, id string) error
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cmd := strings.ToLower(args[0])
	switch cmd {
	case "invite", "reset-2fa", "unlock":
		if len(args) != 2 {
			return errors.New(usage)
		}
	case "list":
		if len(args) != 1 {
			return errors.New(usage)
		}
	default:
		return fmt.Errorf("unknown command %q. %s", cmd, usage)
	}

	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	logging.Init(logging.OptionsFromEnv("MC", "35", os.Getenv))
	// This tool can reach any database, so the environment is never a guess.
	if os.Getenv("APP_ENV") == "" {
		return errors.New("APP_ENV must be set on purpose (development, staging or production)")
	}
	cfg, err := config.LoadForAdmin(os.Getenv)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is empty")
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-admin")
	if err != nil {
		return err
	}
	defer pool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	svc := team.NewService(pool, cfg.PublicBaseURL, cfg.IsDev(), nil)
	slog.InfoContext(ctx, "Working on the "+cfg.Env+" database", "environment", cfg.Env)
	return execute(ctx, svc, args, os.Stdin, os.Stdout)
}

// execute runs one command against svc. Output for the operator goes to out.
func execute(ctx context.Context, svc ops, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	actor := team.Actor{Name: audit.CommandLineActor(), System: true}
	switch strings.ToLower(args[0]) {
	case "list":
		return list(ctx, svc, out)
	case "invite":
		if len(args) != 2 {
			return errors.New(usage)
		}
		st, err := svc.FindByEmail(ctx, args[1])
		if err != nil {
			return err
		}
		link, err := svc.RenewInvite(ctx, actor, st.ID)
		if err != nil {
			return err
		}
		printLink(out, "New invite link for "+st.FullName, link)
		return nil
	case "unlock":
		if len(args) != 2 {
			return errors.New(usage)
		}
		st, err := svc.FindByEmail(ctx, args[1])
		if err != nil {
			return err
		}
		if err := svc.Unlock(ctx, actor, st.ID); err != nil {
			return err
		}
		say(out, "%s can try to sign in again. Their failed attempts and lock are cleared.\n", st.FullName)
		return nil
	case "reset-2fa":
		if len(args) != 2 {
			return errors.New(usage)
		}
		st, err := svc.FindByEmail(ctx, args[1])
		if err != nil {
			return err
		}
		say(out, "This clears the password, 2FA and recovery codes of %s and signs them out everywhere.\n", st.FullName)
		say(out, "Type the email again to confirm: ")
		if !confirmed(in, st.Email) {
			say(out, "\n")
			return errors.New("the email did not match, nothing was changed")
		}
		link, err := svc.Reset2FA(ctx, actor, st.ID)
		if err != nil {
			return err
		}
		printLink(out, "2FA reset for "+st.FullName+". Send them this link", link)
		return nil
	}
	return errors.New(usage)
}

// confirmed reads one line from in and compares it with email, ignoring case and spaces.
func confirmed(in io.Reader, email string) bool {
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && line == "" {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(line), strings.TrimSpace(email))
}

func printLink(out io.Writer, heading string, l team.InviteLink) {
	say(out, "%s (valid until %s):\n%s\n", heading, l.ExpiresAt.In(time.FixedZone("IST", 5*3600+1800)).Format("2 Jan 2006, 3:04 PM"), l.URL)
}

func list(ctx context.Context, svc ops, out io.Writer) error {
	members, err := svc.List(ctx)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	say(tw, "NAME\tEMAIL\tROLE\tSTATUS\t2FA\n")
	for _, m := range members {
		twoFA := "off"
		if m.TwoFactor {
			twoFA = "on"
		}
		say(tw, "%s\t%s\t%s\t%s\t%s\n", m.FullName, m.Email, m.Role, m.Status, twoFA)
	}
	return tw.Flush()
}

// say writes to the operator's terminal. A failed write to a terminal is not worth stopping for.
func say(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
