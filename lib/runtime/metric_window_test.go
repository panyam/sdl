package runtime

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fixedSimCtx struct{ start time.Time }

func (f fixedSimCtx) GetTracer() Tracer                 { return nil }
func (f fixedSimCtx) GetSimulationStartTime() time.Time { return f.start }
func (f fixedSimCtx) GeneratorFailed(*Generator, error) {}
func (f fixedSimCtx) IsSimulationStarted() bool         { return true }
func (f fixedSimCtx) GetSimulationTime() float64        { return 0 }

// A latency window is stamped with the start of its first call, so a slow
// call can't put a point ahead of the wall clock (#80).
func TestLatencyWindowStampedAtCallStart(t *testing.T) {
	store, err := NewRingBufferStore(MetricStoreConfig{Type: "ringbuffer", Config: map[string]any{}})
	require.NoError(t, err)
	start := time.Unix(1_800_000_000, 0)
	m := &Metric{
		MetricConfig: &MetricConfig{Name: "lat", MetricType: MetricLatency, Aggregation: "avg", AggregationWindow: 60},
		store:  store,
		simCtx: fixedSimCtx{start: start},
	}
	m.Start()
	// Finished at 10s after a 4s call, so it started at 6s.
	m.eventChan <- &TraceEvent{Kind: EventExit, Timestamp: 10, Duration: 4}
	m.Stop()

	var points []*MetricPoint
	require.Eventually(t, func() bool {
		res, err := store.Query(context.Background(), m.MetricConfig, QueryOptions{StartTime: start, EndTime: start.Add(time.Hour)})
		points = res.Points
		return err == nil && len(points) == 1
	}, time.Second, 10*time.Millisecond)

	assert.Equal(t, start.Add(6*time.Second), points[0].Timestamp)
	assert.Equal(t, 4.0, points[0].Value)
}

// Stopping a metric counts the events still queued in its last window (#91).
func TestMetricStopKeepsQueuedEvents(t *testing.T) {
	store, err := NewRingBufferStore(MetricStoreConfig{Type: "ringbuffer", Config: map[string]any{}})
	require.NoError(t, err)
	start := time.Unix(1_800_000_000, 0)
	m := &Metric{
		MetricConfig: &MetricConfig{Name: "calls", MetricType: MetricCount, Aggregation: "sum", AggregationWindow: 60},
		store:  store,
		simCtx: fixedSimCtx{start: start},
	}
	m.Start()
	for i := 0; i < 500; i++ {
		m.eventChan <- &TraceEvent{Kind: EventExit, Timestamp: 1, Duration: 0.5}
	}
	m.Stop()

	var points []*MetricPoint
	require.Eventually(t, func() bool {
		res, err := store.Query(context.Background(), m.MetricConfig, QueryOptions{StartTime: start, EndTime: start.Add(time.Hour)})
		points = res.Points
		return err == nil && len(points) == 1
	}, time.Second, 10*time.Millisecond)
	assert.Equal(t, 500.0, points[0].Value)
}

// A count window covers a span of simulated time, however fast the calls
// arrive, so a 1s sum at 960 calls a second reads 960 (#234).
func TestCountWindowsFollowSimulatedTime(t *testing.T) {
	store, err := NewRingBufferStore(MetricStoreConfig{Type: "ringbuffer", Config: map[string]any{}})
	require.NoError(t, err)
	start := time.Unix(1_800_000_000, 0)
	m := &Metric{
		MetricConfig: &MetricConfig{Name: "calls", MetricType: MetricCount, Aggregation: "sum", AggregationWindow: 1},
		store:  store,
		simCtx: fixedSimCtx{start: start},
	}
	m.Start()
	for i := range 3 * 960 {
		callStart := float64(i) / 960
		m.eventChan <- &TraceEvent{Kind: EventExit, Timestamp: callStart + 0.125, Duration: 0.125}
	}
	m.Stop()

	var points []*MetricPoint
	require.Eventually(t, func() bool {
		res, err := store.Query(context.Background(), m.MetricConfig, QueryOptions{StartTime: start, EndTime: start.Add(time.Hour)})
		points = res.Points
		return err == nil && len(points) == 3
	}, time.Second, 10*time.Millisecond)
	slices.SortFunc(points, func(a, b *MetricPoint) int { return a.Timestamp.Compare(b.Timestamp) })
	for k, p := range points {
		assert.Equal(t, start.Add(time.Duration(k)*time.Second), p.Timestamp)
		assert.InDelta(t, 960.0, p.Value, 1)
	}
}
