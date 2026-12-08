package runtime

import (
	"testing"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// exitCounter counts Exit events by method name.
type exitCounter struct {
	exits map[string]int
}

func (c *exitCounter) Enter(core.Duration, TraceEventKind, *ComponentInstance, *ir.Method, ...string) int64 {
	return 0
}
func (c *exitCounter) Exit(_ core.Duration, _ core.Duration, _ *ComponentInstance, m *ir.Method, _ Value, _ error) {
	if m != nil {
		c.exits[m.Name]++
	}
}
func (c *exitCounter) PushParentID(int64) {}
func (c *exitCounter) PopParent()         {}

// watchingCounter is an exitCounter that watches one method on one instance.
type watchingCounter struct {
	*exitCounter
	comp   *ComponentInstance
	method string
}

func (c *watchingCounter) Watches(comp *ComponentInstance, method string) bool {
	return comp == c.comp && method == c.method
}

// timelineExits counts the Exit events of one fan.Timeline call. With a
// watched path such as "fan.store" and a method, the tracer watches that
// method on that instance; with none, it doesn't implement Watcher.
func timelineExits(t *testing.T, path, method string) map[string]int {
	t.Helper()
	sys := parseAndLoad(t, batchSummarySDL)
	counter := &exitCounter{exits: map[string]int{}}
	var tracer Tracer = counter
	if path != "" {
		comp := sys.FindComponent(path)
		require.NotNil(t, comp)
		tracer = &watchingCounter{exitCounter: counter, comp: comp, method: method}
	}
	evalCalls(t, NewSimpleEvalWithSeed(sys.File, tracer, 1), sys, "fan", "Timeline", 1)
	return counter.exits
}

func TestBatchUnderUnwatchedMetricsTakesOneDraw(t *testing.T) {
	exits := timelineExits(t, "fan", "Timeline")
	assert.Equal(t, 1, exits["Timeline"])
	assert.Zero(t, exits["List"])
}

func TestWatchedMethodInBatchRunsEveryIteration(t *testing.T) {
	assert.Equal(t, 200, timelineExits(t, "fan.store", "List")["List"])
	assert.Equal(t, 200, timelineExits(t, "fan.store.index", "Range")["Range"])
}

func TestTracerWithoutWatchesSeesTheFirstIteration(t *testing.T) {
	assert.Equal(t, 1, timelineExits(t, "", "")["List"])
}

func TestMetricTracerWatchesItsMetricsMethods(t *testing.T) {
	sys := parseAndLoad(t, batchSummarySDL)
	mt := NewMetricTracer(sys, nil)
	defer mt.Clear()
	require.NoError(t, mt.AddMetric(&Metric{MetricConfig: &MetricConfig{
		Name: "list", Component: "fan.store", Methods: []string{"List"}, MetricType: MetricCount, Aggregation: "sum", AggregationWindow: 1,
	}}))
	store, fan := sys.FindComponent("fan.store"), sys.FindComponent("fan")
	assert.True(t, mt.Watches(store, "List"))
	assert.False(t, mt.Watches(fan, "List"))
	assert.False(t, mt.Watches(store, "Other"))
}
