#!/usr/bin/env bash
# Runs each demo recipe non-interactively against a fresh `sdl serve` (#62).
# A recipe fails if it exits non-zero, prints an error, or pauses on `read`
# outside a START_PROMPTING guard.
set -uo pipefail

cd "$(dirname "$0")/.."

RECIPES=(
  examples/uber/mvp.recipe
  examples/uber/intermediate.recipe
  examples/uber/modern.recipe
  examples/bitly/mvp.recipe.sh
)
export CANVAS_GATEWAY_SERVER_ADDRESS="${CANVAS_GATEWAY_SERVER_ADDRESS:-:16061}"
export CANVAS_GRPC_SERVER_ADDRESS="${CANVAS_GRPC_SERVER_ADDRESS:-:17071}"
unset START_PROMPTING

WORKDIR="$(mktemp -d)"
SERVER_PID=""
cleanup() {
  [ -n "$SERVER_PID" ] && kill "$SERVER_PID" 2>/dev/null && wait "$SERVER_PID" 2>/dev/null
  rm -rf "$WORKDIR"
}
trap cleanup EXIT

go build -o "$WORKDIR/sdl" ./cmd/sdl || { echo "❌ go build ./cmd/sdl"; exit 1; }
export PATH="$WORKDIR:$PATH"

"$WORKDIR/sdl" serve >"$WORKDIR/server.log" 2>&1 &
SERVER_PID=$!
for _ in $(seq 1 30); do
  nc -z localhost "${CANVAS_GRPC_SERVER_ADDRESS##*:}" 2>/dev/null && break
  sleep 1
done

failed=0
for r in "${RECIPES[@]}"; do
  echo "=== $r"
  # Every `read` must sit on the line after a START_PROMPTING check.
  bare="$(awk '/START_PROMPTING/ { guard = NR } /^[[:space:]]*read([[:space:]]|$)/ && NR > guard + 2 { print FILENAME ":" NR ": " $0 }' "$r")"
  if [ -n "$bare" ]; then
    echo "$bare"
    echo "❌ $r pauses on read outside a START_PROMPTING guard"
    failed=1
    continue
  fi
  out="$(bash "$r" </dev/null 2>&1)"
  rc=$?
  if [ $rc -ne 0 ] || echo "$out" | grep -qE '❌|Error|unknown command'; then
    echo "$out" | grep -E '❌|Error|unknown command' | head -10
    echo "❌ $r (exit $rc)"
    failed=1
  else
    echo "✅ $r"
  fi
done

if [ $failed -ne 0 ]; then
  echo "--- last 20 lines of server log ---"
  tail -20 "$WORKDIR/server.log"
fi
exit $failed
