#!/bin/sh
# One-command test suite: vet + all tests (goldens, invariants,
# style matrix, determinism). Mirrors .github/workflows/ci.yml.
#   test/run.sh              # check
#   AKVARELO_UPDATE_GOLDEN=1 test/run.sh   # refresh goldens, then review the diff
set -eu
cd "$(dirname "$0")/.."
# Prefer a Go on PATH; fall back to the VM's ~/opt/go.
command -v go >/dev/null 2>&1 || PATH="$HOME/opt/go/bin:$PATH"
export PATH
unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
  echo "gofmt: need formatting:" >&2; echo "$unformatted" >&2; exit 1
fi
go vet ./...
go test ./...
