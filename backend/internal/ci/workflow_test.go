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

// The worker has half the API's memory, so it must not get the API's Go limit, in staging or production.
func TestTheWorkerGetsAGoLimitUnderItsOwnMemory(t *testing.T) {
	b, err := os.ReadFile("../../../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"WORKER_ENV_VARS=${ENV_VARS/GOMEMLIMIT=1600MiB/GOMEMLIMIT=700MiB}", "--cpu 1 --memory 1Gi --max-retries 0"} {
		if n := strings.Count(string(b), want); n != 2 {
			t.Errorf("%q is in %d deploys, want both", want, n)
		}
	}
}

// The worker reads the Razorpay keys and the order alert email settings from the Vault (owner, 5 Dec 2026), so it gets the
// Vault master key; it still never gets the key that encrypts the store's secrets, nor the sign in secrets.
func TestDeployGivesTheAPITheVaultKeysAndTheWorkerOnlyTheVaultMasterKey(t *testing.T) {
	step := deployAPIStep(t)
	for _, want := range []string{"VAULT_MASTER_KEY=mc-vault-master-key:latest", "STORE_SECRETS_KEY=store-secrets-key:latest"} {
		if !strings.Contains(step, want) {
			t.Errorf("mc-api needs %s", want)
		}
	}
	held := regexp.MustCompile(`WORKER_SECRETS=.*grep -vE '\^\(([^)]*)\)='`).FindStringSubmatch(step)
	if held == nil {
		t.Fatal("the worker's secrets are not filtered")
	}
	for _, kept := range []string{"STORE_SECRETS_KEY", "SESSION_SECRET", "TOTP_ENCRYPTION_KEY"} {
		if !strings.Contains(held[1], kept) {
			t.Errorf("the worker job must not get %s", kept)
		}
	}
	if strings.Contains(held[1], "VAULT_MASTER_KEY") {
		t.Error("the worker job needs VAULT_MASTER_KEY for the payouts check and order alerts")
	}
}
