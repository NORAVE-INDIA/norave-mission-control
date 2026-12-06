#!/usr/bin/env bash
# Runs the checks GitHub runs before staging deploys (.github/workflows/ci.yml), the same way, on this Mac: Go is the
# version in backend/go.mod (the one GitHub uses), not whatever newer Go the Mac has, and the tests run with -race.
# A newer local Go once let a test pass here and fail on GitHub (7 Dec 2026). Run before every merge to stage:
#   scripts/check-like-ci.sh
# Keep it in step with ci.yml when a check is added there.
set -euo pipefail
cd "$(dirname "$0")/.."

go_version=$(awk '/^go /{print $2; exit}' backend/go.mod)
export GOTOOLCHAIN="go${go_version}"
step() { printf '\n== %s\n' "$*"; }

(
  cd backend
  step "Go ${go_version}: build, vet, tests with -race"
  go version
  go build ./...
  go vet ./...
  go test -race $(go list ./... | grep -v '/internal/media/process$')
  go test ./internal/media/process
  step "golangci-lint"
  golangci-lint run ./...
  step "govulncheck"
  govulncheck ./...
)

(
  cd frontend
  step "Frontend: typecheck, lint, tests, build"
  npm run typecheck
  npm run lint
  npm test
  npm run build
)

printf '\nAll checks GitHub runs passed here.\n'
