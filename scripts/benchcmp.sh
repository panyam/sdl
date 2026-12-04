#!/usr/bin/env bash
# Compares the engine benchmarks between BASE and the working tree on this
# machine, with benchstat (#112). Engine PRs paste its table; CI doesn't gate
# on it, since shared runners are too noisy to compare.
#   BASE=origin/main BENCH=Calls COUNT=6 ./scripts/benchcmp.sh
set -euo pipefail

cd "$(dirname "$0")/.."
BASE="${BASE:-origin/main}"
BENCH="${BENCH:-.}"
COUNT="${COUNT:-6}"
BENCHTIME="${BENCHTIME:-1s}"

WORKDIR="$(mktemp -d)"
cleanup() {
  git worktree remove --force "$WORKDIR/base" >/dev/null 2>&1 || true
  rm -rf "$WORKDIR"
}
trap cleanup EXIT

git worktree add --detach "$WORKDIR/base" "$BASE" >/dev/null
if [ ! -f "$WORKDIR/base/lib/runtime/bench_test.go" ]; then
  echo "benchcmp: $BASE predates the benchmarks (#112), so there is nothing to compare against" >&2
  exit 1
fi
run() {
  (cd "$1" && go test ./lib/runtime -run '^$' -bench "$BENCH" -benchtime "$BENCHTIME" -benchmem -count "$COUNT")
}

echo "== base: $BASE ($(git rev-parse --short "$BASE"))"
run "$WORKDIR/base" >"$WORKDIR/base.txt"
echo "== head: working tree ($(git rev-parse --short HEAD))"
run . >"$WORKDIR/head.txt"

go run golang.org/x/perf/cmd/benchstat@latest "base=$WORKDIR/base.txt" "head=$WORKDIR/head.txt"
