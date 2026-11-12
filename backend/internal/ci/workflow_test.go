// Package ci holds checks on the deploy workflow itself, so a careless edit to
// the staging deploy step is caught by the normal test run.
package ci

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
)

// deployAPIStep returns the text of the "Deploy the API" step.
func deployAPIStep(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../../.github/workflows/ci.yml")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("the workflow file is not next to this checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	_, rest, ok := strings.Cut(text, "- name: Deploy the API")
	if !ok {
		t.Fatal("no Deploy the API step in ci.yml")
	}
	step, _, _ := strings.Cut(rest, "- name: Deploy the website")
	return step
}

func TestDeployTellsNoVersionApartFromPermissionDenied(t *testing.T) {
	step := deployAPIStep(t)
	for _, line := range strings.Split(step, "\n") {
		if strings.Contains(line, "secrets versions list") && strings.Contains(line, "/dev/null") {
			t.Fatalf("the secret check must not hide its errors: %s", strings.TrimSpace(line))
		}
	}
	for _, want := range []string{
		"secrets versions list",
		"--filter 'state=enabled'",
		"exit 1", // a failed listing fails the step
		"::error::",
	} {
		if !strings.Contains(step, want) {
			t.Errorf("the deploy step should contain %q", want)
		}
	}
	if !regexp.MustCompile(`if ! found=\$\(gcloud secrets versions list`).MatchString(step) {
		t.Error("the listing must be tested for failure, not only for an empty answer")
	}
}

func TestDeployKeepsTwoGiAndLimitsTheGoHeap(t *testing.T) {
	step := deployAPIStep(t)
	if !strings.Contains(step, "--memory 2Gi") {
		t.Error("mc-api keeps 2Gi")
	}
	if !strings.Contains(step, "GOMEMLIMIT=1600MiB") {
		t.Error("mc-api needs GOMEMLIMIT=1600MiB so the heap stays under the 2Gi limit")
	}
	if !strings.Contains(step, "--timeout 60") {
		t.Error("mc-api needs the 60 second timeout")
	}
}

func TestDeployGivesTheAPITheVaultKeysButNotTheWorker(t *testing.T) {
	step := deployAPIStep(t)
	for _, want := range []string{"VAULT_MASTER_KEY=mc-vault-master-key:latest", "STORE_SECRETS_KEY=store-secrets-key:latest"} {
		if !strings.Contains(step, want) {
			t.Errorf("mc-api needs %s", want)
		}
	}
	if !regexp.MustCompile(`grep -vE '\^\([^)]*VAULT_MASTER_KEY[^)]*STORE_SECRETS_KEY[^)]*\)=`).MatchString(step) &&
		!regexp.MustCompile(`grep -vE '\^\([^)]*STORE_SECRETS_KEY[^)]*VAULT_MASTER_KEY[^)]*\)=`).MatchString(step) {
		t.Error("the worker job must not get the Vault keys")
	}
}
