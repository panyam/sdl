#!/usr/bin/env bash
# Exercise for the engine boundary mission (#113). It runs each check, prints
# PASS or FAIL for it, and exits non-zero if any failed.
set -uo pipefail

cd "$(dirname "$0")/.."

# Gzipped wasm ceiling in KiB: the size after #140 took out the protobuf
# runtime (2496) plus about 5%, raised to 2680 when lists of components
# (#224) took the build from 2614 to 2630. Lower it when a cut lands; raise
# it only with a reason in the PR.
WASM_GZ_CEILING_KIB=2680

WORKDIR="$(mktemp -d)"
trap 'rm -rf "$WORKDIR"' EXIT

FAILED=()
report() {
  if [ "$2" = 0 ]; then
    echo "PASS  $1"
  else
    echo "FAIL  $1"
    FAILED+=("$1")
  fi
}

# Lists the packages in $2 (one per line) whose import path matches $1.
matching() { grep -E "$1" <<<"$2" | sed 's/^/        /'; }

echo "== 1. golden traces, error positions and ir snapshots"
go test ./lib/runtime/ -run Golden -count=1 && go test ./lib/loader/ -run 'CompileErrorPositions|Lower|Link|LiteralValues|ValidateLeavesTheASTAlone' -count=1
report "goldens" $?

echo "== 2. lib/runtime imports no AST, front-end, proto models or grpc"
RUNTIME_BANNED='^github.com/panyam/sdl/lib/(decl|loader|parser)$|^github.com/panyam/sdl/gen/go/sdl/v1/models$|^google.golang.org/grpc(/|$)'
DEPS="$(go list -deps ./lib/runtime)"
HITS="$(matching "$RUNTIME_BANNED" "$DEPS")"
[ -n "$HITS" ] && echo "$HITS"
[ -z "$HITS" ]
report "runtime imports" $?

IR_BANNED='^github.com/panyam/sdl/lib/(decl|loader|parser|runtime)$|^github.com/panyam/sdl/gen/go/sdl/v1/models$'
DEPS="$(go list -deps ./lib/ir)"
HITS="$(matching "$IR_BANNED" "$DEPS")"
[ -n "$HITS" ] && echo "$HITS"
[ -z "$HITS" ]
report "ir imports" $?

# The parse tree imports no values, no ir and no engine (#131).
DECL_BANNED='^github.com/panyam/sdl/lib/(value|ir|runtime|loader|parser)$'
DEPS="$(go list -deps ./lib/decl)"
HITS="$(matching "$DECL_BANNED" "$DEPS")"
[ -n "$HITS" ] && echo "$HITS"
[ -z "$HITS" ]
report "decl imports" $?

echo "== 3. wasm worker imports no grpc, connect, net/http or protobuf runtime"
DEPS="$(go list -deps ./lib/loader)"
HITS="$(matching '^net/http$' "$DEPS")"
[ -n "$HITS" ] && echo "$HITS"
[ -z "$HITS" ]
report "loader imports" $?

WASM_BANNED='^google.golang.org/grpc(/|$)|^connectrpc.com/connect(/|$)|^net/http$|^google.golang.org/protobuf(/|$)|^github.com/panyam/sdl/gen/go/sdl/v1/models$'
DEPS="$(GOOS=js GOARCH=wasm go list -deps ./cmd/wasm)"
HITS="$(matching "$WASM_BANNED" "$DEPS")"
[ -n "$HITS" ] && echo "$HITS"
[ -z "$HITS" ]
report "wasm imports" $?

if GOOS=js GOARCH=wasm go build -o "$WORKDIR/sdl.wasm" ./cmd/wasm; then
  RAW=$(wc -c <"$WORKDIR/sdl.wasm" | tr -d ' ')
  GZ=$(gzip -9 -c "$WORKDIR/sdl.wasm" | wc -c | tr -d ' ')
  echo "        wasm size: $((RAW / 1024)) KiB raw, $((GZ / 1024)) KiB gzipped (ceiling ${WASM_GZ_CEILING_KIB} KiB)"
  report "wasm build" 0
  [ $((GZ / 1024)) -le "$WASM_GZ_CEILING_KIB" ]
  report "wasm size" $?
else
  report "wasm build" 1
fi

echo "== 4. make exercise"
make exercise
report "exercise" $?

echo
if [ ${#FAILED[@]} -eq 0 ]; then
  echo "enginecheck: all checks passed"
else
  echo "enginecheck: failed: ${FAILED[*]}"
  exit 1
fi
