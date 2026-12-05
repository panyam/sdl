#!/usr/bin/env bash
# End-to-end check of the simulation loop (#58): serve, load the Uber MVP,
# drive traffic, read metrics and utilization, raise the rate, read again.
# Exits non-zero on the first step that fails. Many sdl commands print an
# error and still exit 0, so each step also checks the output.
set -uo pipefail

cd "$(dirname "$0")/.."

SDL_FILE="${SDL_FILE:-examples/uber/mvp.sdl}"
SYSTEM="${SYSTEM:-UberMVP}"
WAIT="${WAIT:-10}"
# Non-default ports so a running dev server doesn't collide with this one.
export CANVAS_GATEWAY_SERVER_ADDRESS="${CANVAS_GATEWAY_SERVER_ADDRESS:-:16060}"

WORKDIR="$(mktemp -d)"
SDL="$WORKDIR/sdl"
SERVER_LOG="$WORKDIR/server.log"
SERVER_PID=""

cleanup() {
  if [ -n "$SERVER_PID" ]; then
    kill "$SERVER_PID" 2>/dev/null
    wait "$SERVER_PID" 2>/dev/null
  fi
  rm -rf "$WORKDIR"
}
trap cleanup EXIT

fail() {
  echo
  echo "❌ FAILED: $*"
  if [ -f "$SERVER_LOG" ]; then
    echo "--- last 20 lines of server log ---"
    tail -20 "$SERVER_LOG"
  fi
  exit 1
}

step() {
  echo
  echo "=== $* ==="
}

# run <cmd...>: runs an sdl command, prints its output, fails on a non-zero exit.
# The output is left in $OUT for checks.
run() {
  echo "\$ sdl $*"
  OUT="$("$SDL" "$@" 2>&1)"
  local rc=$?
  echo "$OUT"
  [ $rc -eq 0 ] || fail "sdl $* exited with $rc"
}

# reject <pattern> <why>: fails if the last output matches the pattern.
reject() {
  if echo "$OUT" | grep -qE "$1"; then
    fail "$2"
  fi
}

# check_metrics: every metric in `metrics list` has at least one point.
check_metrics() {
  local empty
  empty="$(echo "$OUT" | awk 'NR>2 && NF>=6 && $6=="0" {print $1}')"
  [ -z "$empty" ] || fail "metrics with no data points: $(echo $empty)"
}

# check_utilization: at least one resource has non-zero utilization.
check_utilization() {
  echo "$OUT" | grep -qE '[1-9][0-9]*\.[0-9]%|0\.[1-9]%' \
    || fail "utilization shows no load on any resource"
}

# max_utilization: the highest UTIL % in the last `sdl utilization` output.
max_utilization() {
  echo "$OUT" | sed 's/\x1b\[[0-9;]*m//g' | grep -oE '[0-9]+\.[0-9]+%' | tr -d % | sort -n | tail -1
}

report() {
  run metrics list
  check_metrics
  run metrics query request_latency
  reject 'not yet available' "sdl metrics query is not implemented (#60)"
  run utilization
  check_utilization
}

step "1. Build sdl, validate the design from outside the repo, start the server"
go build -o "$SDL" ./cmd/sdl || fail "go build ./cmd/sdl"
echo "\$ (cd $WORKDIR && sdl validate $PWD/$SDL_FILE)"
(cd "$WORKDIR" && "$SDL" validate "$OLDPWD/$SDL_FILE") >"$WORKDIR/validate.log" 2>&1 \
  || { cat "$WORKDIR/validate.log"; fail "sdl validate $SDL_FILE"; }
echo "validated"
BAD="lib/loader/testdata/errors/return_type_mismatch.sdl"
echo "\$ sdl validate $BAD   # must exit 1 with file:line:col and no panic (#194)"
"$SDL" validate "$BAD" >"$WORKDIR/bad.log" 2>&1
BAD_EXIT=$?
cat "$WORKDIR/bad.log"
[ "$BAD_EXIT" = 1 ] || fail "sdl validate $BAD exited $BAD_EXIT, want 1"
grep -q "^$BAD:3:9: " "$WORKDIR/bad.log" || fail "sdl validate $BAD didn't print $BAD:3:9"
grep -q -e "^panic:" -e "^goroutine " "$WORKDIR/bad.log" && fail "sdl validate $BAD panicked"
"$SDL" serve >"$SERVER_LOG" 2>&1 &
SERVER_PID=$!
for _ in $(seq 1 30); do
  kill -0 "$SERVER_PID" 2>/dev/null || fail "sdl serve exited during startup"
  if nc -z localhost "${CANVAS_GATEWAY_SERVER_ADDRESS##*:}" 2>/dev/null; then
    READY=1
    break
  fi
  sleep 1
done
[ -n "${READY:-}" ] || fail "server not listening on $CANVAS_GATEWAY_SERVER_ADDRESS after 30s"
echo "server pid $SERVER_PID, http $CANVAS_GATEWAY_SERVER_ADDRESS"

step "2. Load $SDL_FILE and use $SYSTEM"
run load "$SDL_FILE"
reject '❌|[Ee]rror' "load failed"
run use "$SYSTEM"
reject '❌|[Ee]rror' "use failed"

step "3. Start the generators and wait ${WAIT}s"
run gen start
reject '❌|[Ee]rror' "gen start failed"
reject 'No generators configured' "gen start found no generators (#59)"
sleep "$WAIT"

step "4. Metrics and utilization at the baseline rate"
report
run flows show
reject '❌|[Ee]rror' "flows show failed (#64)"
echo "$OUT" | grep -qE '^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)+ +[0-9]+\.[0-9]+' \
  || fail "flows show listed no rates under component paths"

BEFORE_UTIL="$(max_utilization)"

step "5. Raise baseline to 20 and wait ${WAIT}s"
run gen update baseline 20
reject '❌|[Ee]rror' "gen update failed"
sleep "$WAIT"
report
AFTER_UTIL="$(max_utilization)"
echo "peak utilization: ${BEFORE_UTIL}% -> ${AFTER_UTIL}%"
awk -v a="$BEFORE_UTIL" -v b="$AFTER_UTIL" 'BEGIN { exit !(b > a) }' \
  || fail "utilization did not rise after raising the rate (${BEFORE_UTIL}% -> ${AFTER_UTIL}%)"

echo
echo "✅ exercise passed"
