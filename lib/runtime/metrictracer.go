package runtime

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// The main tracer that processes TraceEvents and generates metrics from them
type MetricTracer struct {
	seriesLock sync.RWMutex
	seriesMap  map[string]*Metric
	system     *SystemInstance
	store      MetricStore
	simCtx     SimulationContext // Reference to simulation context for simulation time
}

func NewMetricTracer(system *SystemInstance, simCtx SimulationContext) *MetricTracer {
	// Create default ring buffer store
	store, _ := NewRingBufferStore(MetricStoreConfig{
		Type: "ringbuffer",
		Config: map[string]interface{}{
			ConfigRingBufferSize:     10000,
			ConfigRingBufferDuration: 5 * time.Minute,
		},
	})

	return &MetricTracer{
		seriesMap: map[string]*Metric{},
		system:    system,
		store:     store,
		simCtx:    simCtx,
	}
}

// SetMetricStore sets a custom metric store
func (mt *MetricTracer) SetMetricStore(store MetricStore) {
	mt.seriesLock.Lock()
	defer mt.seriesLock.Unlock()

	// Close old store if it exists
	if mt.store != nil {
		mt.store.Close()
	}
	mt.store = store
}

func (mt *MetricTracer) ListMetric() []*Metric {
	mt.seriesLock.RLock()
	defer mt.seriesLock.RUnlock()
	return slices.Collect(maps.Values(mt.seriesMap))
}

func (mt *MetricTracer) GetMetric(specId string) (spec *Metric) {
	mt.seriesLock.RLock()
	defer mt.seriesLock.RUnlock()
	return mt.seriesMap[specId]
}

func (mt *MetricTracer) AddMetric(spec *Metric) error {
	mt.seriesLock.Lock()
	defer mt.seriesLock.Unlock()

	if spec.Name == "" {
		return fmt.Errorf("%w: measurement ID cannot be empty", ErrInvalidMetric)
	}

	if mt.seriesMap[spec.Name] != nil {
		return fmt.Errorf("%w: %s", ErrMetricExists, spec.Name)
	}

	if spec.Component == "" {
		return fmt.Errorf("%w: component cannot be empty", ErrInvalidMetric)
	}

	// For utilization metrics, methods are optional
	if spec.MetricType != MetricUtilization && len(spec.Methods) == 0 {
		return fmt.Errorf("%w: at least one method must be specified for %s metrics", ErrInvalidMetric, spec.MetricType)
	}

	if spec.MetricType != MetricCount && spec.MetricType != MetricLatency && spec.MetricType != MetricUtilization {
		return fmt.Errorf("%w: invalid metric type: %s", ErrInvalidMetric, spec.MetricType)
	}

	// Set the system reference
	spec.System = mt.system

	// Resolve the component instance from the system
	if mt.system == nil || mt.system.Env == nil {
		return ErrNoActiveSystem
	}
	resolvedComponent := mt.system.FindComponent(spec.Component)
	if resolvedComponent == nil {
		return fmt.Errorf("%w: component '%s' not found in system", ErrInvalidMetric, spec.Component)
	}

	if spec.AggregationWindow < 0 {
		spec.AggregationWindow = 10
	}

	// Create the measurement
	spec.ResolvedComponent = resolvedComponent
	spec.store = mt.store
	spec.simCtx = mt.simCtx
	mt.seriesMap[spec.Name] = spec
	spec.Start()
	return nil
}

func (mt *MetricTracer) Clear() {
	mt.seriesLock.Lock()
	defer mt.seriesLock.Unlock()
	for _, ms := range mt.seriesMap {
		ms.Stop()
	}
	mt.seriesMap = map[string]*Metric{}
}

func (mt *MetricTracer) RemoveMetric(specId string) {
	mt.seriesLock.Lock()
	defer mt.seriesLock.Unlock()
	if spec, ok := mt.seriesMap[specId]; ok && spec != nil {
		spec.Stop()
		delete(mt.seriesMap, specId)
	}
}

// ListMetrics returns all configured metrics with statistics
func (mt *MetricTracer) ListMetrics() []*MetricConfig {
	mt.seriesLock.RLock()
	defer mt.seriesLock.RUnlock()

	metrics := make([]*MetricConfig, 0, len(mt.seriesMap))
	for _, spec := range mt.seriesMap {
		if spec.MetricConfig != nil {
			// Create a copy of the metric with updated statistics
			metricCopy := &MetricConfig{
				Name:              spec.Name,
				Component:         spec.Component,
				Methods:           spec.Methods,
				Enabled:           spec.Enabled,
				MetricType:        spec.MetricType,
				Aggregation:       spec.Aggregation,
				AggregationWindow: spec.AggregationWindow,
				MatchResult:       spec.MatchResult,
				MatchResultType:   spec.MatchResultType,
			}

			// Get statistics from the store
			if mt.store != nil {
				stats := mt.store.GetMetricStats(spec.MetricConfig)
				metricCopy.NumDataPoints = stats.TotalPoints
				metricCopy.OldestTimestamp = stats.OldestTimestamp
				metricCopy.NewestTimestamp = stats.NewestTimestamp
			}

			metrics = append(metrics, metricCopy)
		}
	}
	return metrics
}

// GetMetricByID finds a metric by its ID
func (mt *MetricTracer) GetMetricByID(id string) *MetricConfig {
	mt.seriesLock.RLock()
	defer mt.seriesLock.RUnlock()

	if spec, ok := mt.seriesMap[id]; ok && spec.MetricConfig != nil {
		return spec.MetricConfig
	}
	return nil
}

// Watches reports whether a metric counts calls to method on comp. A metric
// with no resolved component counts that method on any instance.
func (mt *MetricTracer) Watches(comp *ComponentInstance, method string) bool {
	mt.seriesLock.RLock()
	defer mt.seriesLock.RUnlock()
	for _, m := range mt.seriesMap {
		if (m.ResolvedComponent == nil || m.ResolvedComponent == comp) && slices.Contains(m.Methods, method) {
			return true
		}
	}
	return false
}

// Main Tracer interface methods
func (mt *MetricTracer) Exit(ts core.Duration, duration core.Duration, comp *ComponentInstance, method *ir.Method, retVal value.Value, err error) {
	// Only care about events on exit
	mt.seriesLock.RLock()
	defer mt.seriesLock.RUnlock()

	// Find matching measurements
	for _, m := range mt.seriesMap {
		m.ProcessTraceEvent(ts, duration, comp, method, retVal, err)
	}
}

func (mt *MetricTracer) Enter(ts core.Duration, kind TraceEventKind, comp *ComponentInstance, method *ir.Method, args ...string) int64 {
	return 0
}

// PushParentID manually pushes a parent ID onto the stack.
// Used by the aggregator to set the context for evaluating futures.
func (mt *MetricTracer) PushParentID(id int64) {}

// PopParent removes the most recent event ID from the stack.
func (mt *MetricTracer) PopParent() {}

// GetMetricStore returns the current metric store
func (mt *MetricTracer) GetMetricStore() MetricStore {
	mt.seriesLock.RLock()
	defer mt.seriesLock.RUnlock()
	return mt.store
}

// QueryMetrics queries metrics from the store
func (mt *MetricTracer) QueryMetrics(ctx context.Context, specId string, opts QueryOptions) (QueryResult, error) {
	mt.seriesLock.RLock()
	spec := mt.seriesMap[specId]
	store := mt.store
	mt.seriesLock.RUnlock()

	if spec == nil {
		return QueryResult{}, fmt.Errorf("metric spec %s not found", specId)
	}

	if store == nil {
		return QueryResult{}, fmt.Errorf("no metric store configured")
	}

	return store.Query(ctx, spec.MetricConfig, opts)
}

// AggregateMetrics computes aggregations for a metric
func (mt *MetricTracer) AggregateMetrics(ctx context.Context, specId string, opts AggregateOptions) (AggregateResult, error) {
	mt.seriesLock.RLock()
	spec := mt.seriesMap[specId]
	store := mt.store
	mt.seriesLock.RUnlock()

	if spec == nil {
		return AggregateResult{}, fmt.Errorf("metric spec %s not found", specId)
	}

	if store == nil {
		return AggregateResult{}, fmt.Errorf("no metric store configured")
	}

	return store.Aggregate(ctx, spec.MetricConfig, opts)
}

// ResultMatcher, ExactMatcher, NotMatcher, CreateResultMatcher are in metric.go
