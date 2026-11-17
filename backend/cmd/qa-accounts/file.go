package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
)

// account is one QA person and what a browser test needs to sign in as them.
type account struct {
	Role       string `json:"role"`
	Email      string `json:"email"`
	Password   string `json:"password"`
	TOTPSecret string `json:"totp_secret"`
}

type accountsFile struct {
	MadeAt   string    `json:"made_at"`
	Accounts []account `json:"accounts"`
}

// requireDevelopment refuses unless APP_ENV was set to development on purpose.
// config.Load treats an empty value as development, which is not proof enough
// to write sign in credentials into a database.
func requireDevelopment(getenv func(string) string) error {
	if got := getenv("APP_ENV"); got != config.EnvDevelopment {
		return fmt.Errorf("qa-accounts only runs when APP_ENV is set to development, it is %q", got)
	}
	return nil
}

// refuseInsideGitTree refuses a target file that sits inside a git working
// tree, so the passwords can never be committed by accident. It walks up from
// the file's folder looking for .git (a folder, or a file in a worktree), even
// when the folders do not exist yet.
func refuseInsideGitTree(target string) error {
	abs, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", target, err)
	}
	dir := filepath.Dir(abs)
	// Follow links for the part that exists, so a link cannot hide a repo.
	existing := dir
	var rest []string
	for {
		if _, err := os.Stat(existing); err == nil { //nolint:gosec // G703: the path is the operator's own command line argument
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			break
		}
		rest = append([]string{filepath.Base(existing)}, rest...)
		existing = parent
	}
	if real, err := filepath.EvalSymlinks(existing); err == nil {
		existing = real
	}
	dir = filepath.Join(append([]string{existing}, rest...)...)
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil { //nolint:gosec // G703: same, only looks for a .git entry
			return errors.New("that file is inside a git working tree, so it could be committed. Choose a folder outside every repository")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
}

// passwordAlphabet leaves out look alike characters (0 O o 1 l I).
const (
	passwordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"
	passwordLen      = 28
)

// generatePassword is a new random password from crypto/rand, with no
// modulo bias.
func generatePassword() (string, error) {
	max := big.NewInt(int64(len(passwordAlphabet)))
	out := make([]byte, passwordLen)
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", fmt.Errorf("random password: %w", err)
		}
		out[i] = passwordAlphabet[n.Int64()]
	}
	return string(out), nil
}

// inviteToken takes the token out of an invite link.
func inviteToken(link string) (string, error) {
	u, err := url.Parse(link)
	if err != nil || path.Dir(u.Path) != "/invite" || path.Base(u.Path) == "" || path.Base(u.Path) == "/" || path.Base(u.Path) == "invite" {
		return "", errors.New("the invite link has an unexpected shape")
	}
	return path.Base(u.Path), nil
}

// writeAccountsFile writes the accounts as JSON with mode 0600, through a temp
// file in the same folder and a rename, so the file is never half written and
// is never readable by anyone else, even for a moment.
func writeAccountsFile(target string, madeAt time.Time, accounts []account) error {
	raw, err := json.MarshalIndent(accountsFile{MadeAt: madeAt.UTC().Format(time.RFC3339), Accounts: accounts}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode accounts: %w", err)
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil { //nolint:gosec // G703: the path is the operator's own command line argument
		return fmt.Errorf("make folder: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".qa-accounts-*.tmp") // created with mode 0600
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	done := false
	defer func() {
		if !done {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name()) //nolint:gosec // G703: our own temp file
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return fmt.Errorf("set file mode: %w", err)
	}
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("save file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close file: %w", err)
	}
	if err := os.Rename(tmp.Name(), target); err != nil { //nolint:gosec // G703: the target is the operator's own command line argument
		return fmt.Errorf("replace file: %w", err)
	}
	done = true
	return nil
}
