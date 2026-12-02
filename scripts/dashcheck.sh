#!/usr/bin/env bash
# Browser check of the dashboard (#82): serve sdl, load the dashboard pages in
# Playwright in light and dark mode, and fail on console errors. Run
# `make wasmbin dash` first; this script builds only the sdl binary.
set -uo pipefail

cd "$(dirname "$0")/.."

# Non-default ports so a dev server or `make exercise` can run alongside.
export CANVAS_GATEWAY_SERVER_ADDRESS="${CANVAS_GATEWAY_SERVER_ADDRESS:-:16061}"
export CANVAS_GRPC_SERVER_ADDRESS="${CANVAS_GRPC_SERVER_ADDRESS:-:17071}"
PORT="${CANVAS_GATEWAY_SERVER_ADDRESS##*:}"

WORKDIR="$(mktemp -d)"
SHOTS="${DASHCHECK_SHOTS:-$(mktemp -d)}"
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

[ -f dist/.vite/manifest.json ] || fail "dist/ has no dashboard build. Run: make wasmbin dash"
[ -f dist/wasm/sdl.wasm ] || fail "dist/wasm/sdl.wasm is missing. Run: make wasmbin dash"
[ -d web/node_modules/@playwright/test ] || fail "web/node_modules is missing. Run: cd web && pnpm install"

echo "=== Build sdl and start the server ==="
go build -o "$SDL" ./cmd/sdl || fail "go build ./cmd/sdl"
"$SDL" serve >"$SERVER_LOG" 2>&1 &
SERVER_PID=$!
for _ in $(seq 1 30); do
  kill -0 "$SERVER_PID" 2>/dev/null || fail "sdl serve exited during startup"
  if curl -s -o /dev/null "http://localhost:$PORT/workspaces/"; then
    READY=1
    break
  fi
  sleep 1
done
[ -n "${READY:-}" ] || fail "server not answering on :$PORT after 30s"

echo "=== Load the dashboard pages ==="
(cd web && DASHCHECK_URL="http://localhost:$PORT" DASHCHECK_SHOTS="$SHOTS" \
  npx playwright test --config dashcheck/playwright.config.ts) || fail "dashboard check (screenshots in $SHOTS)"

echo
echo "Screenshots:"
ls "$SHOTS"/*.png | sed 's/^/  /'
echo
echo "✅ dashcheck passed"
