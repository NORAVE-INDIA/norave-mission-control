// Command qa-link prints a link that signs a browser in to the local Mission Control as a QA test account, for a
// browser check with Claude in Chrome or by hand, so nobody types a password and the owner is never asked:
//
//	go run ./cmd/qa-link owner            # or editor, viewer, finance, operations, admin
//	go run ./cmd/qa-link viewer /orders   # and open a page after signing in
//
// The link is signed with this run's SESSION_SECRET, works for 2 minutes, and only on a local development run, only
// from this computer, only for a @qa.invalid account (internal/auth/qa_signin.go). It refuses unless APP_ENV is
// development. The QA accounts themselves come from cmd/qa-accounts.
package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
)

const usage = "usage: go run ./cmd/qa-link <owner|admin|editor|operations|finance|viewer> [/page]"

func main() {
	link, err := run(os.Args[1:], os.Getenv, time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(link)
}

func run(args []string, getenv func(string) string, now time.Time) (string, error) {
	if len(args) < 1 || len(args) > 2 {
		return "", errors.New(usage)
	}
	if err := config.LoadDotEnv(".env"); err != nil {
		return "", err
	}
	if got := getenv("APP_ENV"); got != config.EnvDevelopment {
		return "", fmt.Errorf("qa-link only runs when APP_ENV is development, it is %q", got)
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return "", fmt.Errorf("settings: %w", err)
	}
	return linkFor(cfg.PublicBaseURL, cfg.SessionSecret, args, now)
}

// linkFor builds the signed link; next is a page of Mission Control, "/" when not given.
func linkFor(base, secret string, args []string, now time.Time) (string, error) {
	role := strings.TrimSpace(args[0])
	switch role {
	case auth.RoleOwner, auth.RoleAdmin, auth.RoleEditor, auth.RoleOperations, auth.RoleFinance, auth.RoleViewer:
	default:
		return "", errors.New(usage)
	}
	if secret == "" {
		return "", errors.New("SESSION_SECRET is empty in .env")
	}
	next := "/"
	if len(args) == 2 && strings.HasPrefix(args[1], "/") && !strings.HasPrefix(args[1], "//") {
		next = args[1]
	}
	exp := now.Add(auth.QALinkLife).Unix()
	q := url.Values{"as": {role}, "next": {next}, "exp": {strconv.FormatInt(exp, 10)}, "sig": {auth.QALinkSignature(secret, role, exp)}}
	return strings.TrimRight(base, "/") + "/v1/auth/qa-sign-in?" + q.Encode(), nil
}
