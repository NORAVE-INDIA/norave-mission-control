package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRequireDevelopment(t *testing.T) {
	for _, tc := range []struct {
		env     string
		wantErr bool
	}{
		{"development", false},
		{"", true},
		{"staging", true},
		{"production", true},
		{"Development", true},
	} {
		get := func(string) string { return tc.env }
		if err := requireDevelopment(get); (err != nil) != tc.wantErr {
			t.Errorf("APP_ENV=%q: err = %v, wantErr %v", tc.env, err, tc.wantErr)
		}
	}
}

func TestRefuseInsideGitTree(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	deep := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "notes")
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	// a worktree has .git as a file, not a folder
	wt := filepath.Join(root, "worktree")
	if err := os.Mkdir(wt, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: x"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, path string
		wantErr    bool
	}{
		{"at the top of a repo", filepath.Join(repo, "accounts.json"), true},
		{"deep inside a repo", filepath.Join(deep, "accounts.json"), true},
		{"in a folder that does not exist yet inside a repo", filepath.Join(repo, "new", "x", "accounts.json"), true},
		{"inside a worktree", filepath.Join(wt, "accounts.json"), true},
		{"outside any repo", filepath.Join(outside, "accounts.json"), false},
	} {
		if err := refuseInsideGitTree(tc.path); (err != nil) != tc.wantErr {
			t.Errorf("%s: err = %v, wantErr %v", tc.name, err, tc.wantErr)
		}
	}
}

func TestGeneratePassword(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		p, err := generatePassword()
		if err != nil {
			t.Fatal(err)
		}
		if len(p) < 24 {
			t.Fatalf("password too short: %d", len(p))
		}
		if strings.ContainsAny(p, "0O1lI|/\\ ") {
			t.Fatalf("password has an ambiguous character: %q", p)
		}
		if seen[p] {
			t.Fatal("two passwords were the same")
		}
		seen[p] = true
	}
}

func TestInviteToken(t *testing.T) {
	if got, err := inviteToken("http://localhost:3200/invite/abc_DEF-123"); err != nil || got != "abc_DEF-123" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{"", "http://localhost:3200/other/abc", "http://localhost:3200/invite/"} {
		if _, err := inviteToken(bad); err == nil {
			t.Errorf("%q should not give a token", bad)
		}
	}
}

func TestWriteAccountsFileIsPrivateAtomicAndShaped(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", ".qa-accounts.json")
	made := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	accts := []account{{Role: "owner", Email: "qa-owner@qa.invalid", Password: "pw-one", TOTPSecret: "SECRETONE"}}
	for range 2 { // the second run replaces the first
		if err := writeAccountsFile(path, made, accts); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("a temp file was left behind: %d entries", len(entries))
	}
	raw, _ := os.ReadFile(path)
	var got struct {
		MadeAt   string `json:"made_at"`
		Accounts []struct {
			Role       string `json:"role"`
			Email      string `json:"email"`
			Password   string `json:"password"`
			TOTPSecret string `json:"totp_secret"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.MadeAt == "" || len(got.Accounts) != 1 || got.Accounts[0].Role != "owner" || got.Accounts[0].Password != "pw-one" || got.Accounts[0].TOTPSecret != "SECRETONE" {
		t.Fatalf("unexpected file: %s", raw)
	}
}
