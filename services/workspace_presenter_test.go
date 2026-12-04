package services

import (
	"context"
	"testing"
	"time"

	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"github.com/panyam/sdl/lib/runtime"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newPresenterWithMetrics(t *testing.T) (*WorkspacePresenter, *DevEnv) {
	dev := newTestDevEnv()
	require.NoError(t, dev.LoadFile(testFixturePath("system_with_metrics.sdl")))
	require.NoError(t, dev.Use("SimpleAppTest"))
	return NewWorkspacePresenter(dev), dev
}

func writeLatencyPoints(t *testing.T, dev *DevEnv, metric string, start time.Time, values ...float64) {
	ctx := context.Background()
	m := &runtime.MetricConfig{Name: metric}
	for i, v := range values {
		p := &runtime.MetricPoint{Timestamp: start.Add(time.Duration(i) * time.Second), Value: v}
		require.NoError(t, dev.metricTracer.GetMetricStore().WritePoint(ctx, m, p))
	}
}

// TestPresenterGetMetricPoints covers the cursor the dashboard polls with (#65):
// points come oldest first, `after` excludes what the page already has, and
// `limit` keeps the newest.
func TestPresenterGetMetricPoints(t *testing.T) {
	p, dev := newPresenterWithMetrics(t)
	start := time.Unix(1_800_000_000, 250_000_000)
	writeLatencyPoints(t, dev, "request_latency", start, 0.1, 0.2, 0.3)
	ctx := context.Background()

	all, err := p.GetMetricPoints(ctx, &protos.GetMetricPointsRequest{MetricName: "request_latency"})
	require.NoError(t, err)
	require.Len(t, all.Points, 3)
	assert.Equal(t, []float64{0.1, 0.2, 0.3}, []float64{all.Points[0].Value, all.Points[1].Value, all.Points[2].Value})
	assert.InDelta(t, 1_800_000_000.25, all.Points[0].Timestamp, 1e-6)

	newer, err := p.GetMetricPoints(ctx, &protos.GetMetricPointsRequest{MetricName: "request_latency", After: all.Points[1].Timestamp})
	require.NoError(t, err)
	require.Len(t, newer.Points, 1)
	assert.Equal(t, 0.3, newer.Points[0].Value)

	none, err := p.GetMetricPoints(ctx, &protos.GetMetricPointsRequest{MetricName: "request_latency", After: all.Points[2].Timestamp})
	require.NoError(t, err)
	assert.Empty(t, none.Points)

	newest, err := p.GetMetricPoints(ctx, &protos.GetMetricPointsRequest{MetricName: "request_latency", Limit: 2})
	require.NoError(t, err)
	require.Len(t, newest.Points, 2)
	assert.Equal(t, 0.2, newest.Points[0].Value)
	assert.Equal(t, 0.3, newest.Points[1].Value)

	_, err = p.GetMetricPoints(ctx, &protos.GetMetricPointsRequest{MetricName: "no_such_metric"})
	assert.Error(t, err)
}
