//go:build js && wasm

package main

import (
	"encoding/json"
	"runtime"
	"slices"
	"sync/atomic"
	"syscall/js"
	"time"
)

// maxTickGap is the longest time between two ticks of watchTicks, in ns.
var maxTickGap atomic.Int64

// watchTicks ticks every 100ms and keeps the longest gap between ticks. A gap
// far past 100ms means the worker's one thread ran nothing else for that long.
func watchTicks() {
	last := time.Now()
	for now := range time.Tick(100 * time.Millisecond) {
		if gap := now.Sub(last).Nanoseconds(); gap > maxTickGap.Load() {
			maxTickGap.Store(gap)
		}
		last = now
	}
}

// exposeRuntimeStats sets globalThis.sdlRuntimeStats in the worker. It returns
// the Go runtime's GC numbers and the longest tick gap as JSON, so a failing
// dashcheck can tell a long GC pause from a frozen thread (#245).
func exposeRuntimeStats() {
	go watchTicks()
	js.Global().Set("sdlRuntimeStats", js.FuncOf(func(js.Value, []js.Value) any {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		out, _ := json.Marshal(map[string]any{
			"numGC":        m.NumGC,
			"gcPauseMs":    m.PauseTotalNs / 1e6,
			"maxGCPauseMs": slices.Max(m.PauseNs[:]) / 1e6,
			"heapMB":       m.HeapAlloc >> 20,
			"maxTickGapMs": maxTickGap.Load() / 1e6,
		})
		return string(out)
	}))
}
