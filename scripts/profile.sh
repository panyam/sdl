#!/usr/bin/env bash
# Profiles the engine benchmarks in lib/runtime/bench_test.go (#112). It writes
# to dist/profile/: the native bench output, CPU and allocation profiles with
# pprof -top summaries, and the same benchmarks compiled to wasm and run under
# node. Wasm gives numbers only, since go test can't profile under js/wasm.
#   BENCH=Calls BENCHTIME=2s ./scripts/profile.sh
set -euo pipefail

cd "$(dirname "$0")/.."
BENCH="${BENCH:-.}"
BENCHTIME="${BENCHTIME:-1s}"
OUT=dist/profile
mkdir -p "$OUT"

echo "== native"
go test ./lib/runtime -run '^$' -bench "$BENCH" -benchtime "$BENCHTIME" -benchmem \
  -cpuprofile "$OUT/cpu.out" -memprofile "$OUT/mem.out" -o "$OUT/runtime.test" | tee "$OUT/bench-native.txt"
go tool pprof -top -nodecount=40 "$OUT/runtime.test" "$OUT/cpu.out" >"$OUT/cpu-top.txt" 2>/dev/null
go tool pprof -top -nodecount=40 -sample_index=alloc_space "$OUT/runtime.test" "$OUT/mem.out" >"$OUT/mem-top.txt" 2>/dev/null

echo "== wasm (node)"
# wasm_exec refuses to start when the environment is large, so run with a
# minimal one.
GOROOT="$(go env GOROOT)"
env -i HOME="$HOME" PATH="$(dirname "$(command -v node)"):$GOROOT/bin:$GOROOT/lib/wasm:/usr/bin:/bin" \
  GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" GOOS=js GOARCH=wasm \
  go test ./lib/runtime -run '^$' -bench "$BENCH" -benchtime "$BENCHTIME" -benchmem | tee "$OUT/bench-wasm.txt"

echo
echo "Wrote $OUT: bench-native.txt, bench-wasm.txt, cpu.out, mem.out, cpu-top.txt, mem-top.txt"
