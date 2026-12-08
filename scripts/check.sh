#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

step() { printf '\n==> %s\n' "$1"; }

step "mod";       go mod tidy -diff
step "fmt";       test -z "$(golangci-lint fmt --diff 2>&1)" || { golangci-lint fmt --diff; exit 1; }
step "vet";       go vet ./...
step "lint";      golangci-lint run ./...
step "build";     go build ./...
step "tests";     go test -race -shuffle=on -count=1 ./...
step "vuln";      govulncheck ./...
step "typos";     typos

if [ "${FULL:-0}" = "1" ]; then
  step "coverage"
  go test -race -count=1 -covermode=atomic -coverprofile=coverage.out ./...
  total=$(go tool cover -func=coverage.out | awk '/^total:/ {sub("%","",$3); print $3}')
  awk -v t="$total" 'BEGIN { if (t + 0 < 85) { printf "coverage %.1f%% is below 85%%\n", t; exit 1 } }'
  rm -f coverage.out
fi

printf '\nall gates green\n'
