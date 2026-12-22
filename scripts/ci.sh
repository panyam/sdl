#!/usr/bin/env bash
# CI for this repo (#56). GitHub's jobs and a local `make ci` both run this, so they can't drift.
#
#   scripts/ci.sh go|dash|all
#
# go:   workflow check, parser and plain-struct regen checks, go vet, go test, go test -race (lib, services), benchmarks once, make exercise,
#       make recipes
# dash: wasm build, dashboard build, make webtest, Playwright's chromium, make dashcheck
#
# Each server it starts gets its own free ports, so a run can sit beside a dev server or another
# session's run. The last line is `local-ci-summary: ...`, also written to $GITHUB_STEP_SUMMARY.
set -euo pipefail

cd "$(dirname "$0")/.."

GOYACC="golang.org/x/tools/cmd/goyacc@v0.53.0"
SUMMARY=()
LOGDIR="$(mktemp -d)"
trap 'rm -rf "$LOGDIR"' EXIT

free_port() {
  python3 -c 'import socket; s = socket.socket(); s.bind(("", 0)); print(s.getsockname()[1])'
}

# with_ports <cmd...>: runs a command with its own sdl serve ports.
with_ports() {
  CANVAS_GATEWAY_SERVER_ADDRESS=":$(free_port)" "$@"
}

group_go() {
  scripts/local-ci check-workflows
  scripts/local-ci check-binaries

  echo "=== Regenerate the parser and check it matches the committed one"
  (cd lib/parser && go run "$GOYACC" -o parser.go -p "SDL" grammar.y && rm -f y.output)
  git diff --exit-code lib/parser/parser.go || {
    echo "lib/parser/parser.go is stale. Regenerate it with: cd lib/parser && make parser.go"
    exit 1
  }

  echo "=== Regenerate the plain structs and check they match the committed ones"
  go run ./tools/plaingen
  if [ -n "$(git status --porcelain gen/go/sdl/v1/plain)" ]; then
    git status --short gen/go/sdl/v1/plain
    echo "gen/go/sdl/v1/plain is stale. Regenerate it with: go run ./tools/plaingen"
    exit 1
  fi

  echo "=== go vet"
  go vet ./...

  echo "=== go test"
  GOFLAGS=-v go test ./... -count=1 -timeout 5m 2>&1 | tee "$LOGDIR/gotest.log"
  local passed skipped
  passed=$(grep -cE '^[[:space:]]*--- PASS' "$LOGDIR/gotest.log" || true)
  skipped=$(grep -cE '^[[:space:]]*--- SKIP' "$LOGDIR/gotest.log" || true)

  echo "=== go test -race (generators and batch runs share component state across goroutines, #125)"
  go test -race ./lib/... ./services/... -count=1 -timeout 10m

  echo "=== engine benchmarks, once each, so they keep compiling and running (#112)"
  go test ./lib/runtime -run '^$' -bench . -benchtime=1x >/dev/null

  echo "=== make exercise"
  with_ports make exercise

  echo "=== make recipes"
  with_ports make recipes 2>&1 | tee "$LOGDIR/recipes.log"
  local recipes
  recipes=$(grep -c '^✅ ' "$LOGDIR/recipes.log" || true)

  SUMMARY+=("$passed Go tests passed, $skipped skipped, exercise passed, $recipes recipes")
}

group_dash() {
  echo "=== Build wasm"
  make wasmbin

  echo "=== Build the dashboard"
  (cd web && pnpm install --frozen-lockfile && pnpm build)

  echo "=== make webtest"
  make webtest

  echo "=== Install Chromium for Playwright"
  if [ -n "${CI:-}" ]; then
    (cd web && npx playwright install --with-deps chromium)
  else
    (cd web && npx playwright install chromium)
  fi

  echo "=== make dashcheck"
  with_ports make dashcheck 2>&1 | tee "$LOGDIR/dashcheck.log"
  local pages
  pages=$(grep -oE '[0-9]+ passed' "$LOGDIR/dashcheck.log" | tail -1 | grep -oE '[0-9]+' || echo 0)

  SUMMARY+=("$pages dashcheck tests passed")
}

case "${1:-all}" in
  go) group_go ;;
  dash) group_dash ;;
  all) group_go; group_dash ;;
  *) echo "usage: $0 go|dash|all" >&2; exit 2 ;;
esac

line="local-ci-summary: $(IFS=';'; echo "${SUMMARY[*]}" | sed 's/;/, /g')"
echo
echo "$line"
if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then
  echo "$line" >>"$GITHUB_STEP_SUMMARY"
fi
