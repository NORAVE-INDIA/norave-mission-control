package ci

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const stagingScript = "../../../../norave-workspace/08-strategy/tech/infra/gcp-staging-setup.sh"

// vaultKeyBlock returns the part of the staging setup script that gives the two
// Vault keys their first version.
func vaultKeyBlock(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(stagingScript)
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("the workspace repo is not next to this checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(raw), "# Vault keys:")
	if !ok {
		t.Fatal("no Vault keys block in the staging script")
	}
	block, _, ok := strings.Cut("# "+rest, "say \"Runtime service accounts")
	if !ok {
		t.Fatal("the Vault keys block has no end marker")
	}
	return block
}

// runVaultKeyBlock runs the block against a fake gcloud. mode is "has" (one enabled
// version), "none" (no enabled version) or "fail" (the listing itself fails). It
// returns the calls gcloud received and whether the block exited cleanly.
func runVaultKeyBlock(t *testing.T, mode string) (calls string, ok bool) {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	fake := `#!/bin/bash
echo "$*" >> "` + log + `"
case "$*" in
  *"versions list"*)
    case "$FAKE_MODE" in
      has) echo "projects/1/secrets/x/versions/1";;
      fail) echo "PERMISSION_DENIED" >&2; exit 1;;
    esac;;
  *"versions add"*) cat > /dev/null;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "gcloud"), []byte(fake), 0o700); err != nil {
		t.Fatal(err)
	}
	script := "set -euo pipefail\ng() { gcloud --project p --quiet \"$@\"; }\n" + vaultKeyBlock(t)
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "FAKE_MODE="+mode)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("script output: %s", out)
	}
	raw, _ := os.ReadFile(log)
	return string(raw), err == nil
}

func TestVaultKeysGetAVersionOnlyWhenNoneIsEnabled(t *testing.T) {
	calls, ok := runVaultKeyBlock(t, "has")
	if !ok || strings.Contains(calls, "versions add") {
		t.Fatalf("an existing key must never be replaced (ok=%v):\n%s", ok, calls)
	}
	calls, ok = runVaultKeyBlock(t, "none")
	if !ok || strings.Count(calls, "versions add") != 3 {
		t.Fatalf("a missing key must get a first version for all three secrets (ok=%v):\n%s", ok, calls)
	}
	if !strings.Contains(calls, "--filter state=enabled") || !strings.Contains(calls, "--limit 1") {
		t.Fatalf("the check must list enabled versions:\n%s", calls)
	}
}

func TestVaultKeysStopWhenTheCheckFails(t *testing.T) {
	calls, ok := runVaultKeyBlock(t, "fail")
	if ok {
		t.Fatal("a failed check must stop the script")
	}
	if strings.Contains(calls, "versions add") {
		t.Fatalf("a failed check must not add a key:\n%s", calls)
	}
}

func TestStagingScriptIsValidBash(t *testing.T) {
	if _, err := os.Stat(stagingScript); err != nil {
		t.Skip("the workspace repo is not next to this checkout")
	}
	if out, err := exec.Command("bash", "-n", stagingScript).CombinedOutput(); err != nil {
		t.Fatalf("bash -n: %v %s", err, out)
	}
}
