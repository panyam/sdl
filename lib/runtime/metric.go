package runtime

import (
	"context"
	"math"
	"slices"
	"sync/atomic"
	"time"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// MetricType constants
const (
	MetricCount       = "count"
	MetricLatency     = "latency"
	MetricUtilization = "utilization"
)

// MetricConfig is what a metric measures: MetricType ("count", "latency" or
// "utilization") of calls to Component's Methods, aggregated by Aggregation
// over AggregationWindow seconds. MatchResult and MatchResultType keep only
// calls that returned that value. The last three fields are filled only in
// the copies MetricTracer.ListMetrics returns. services converts it to and
// from the wire's sdl.v1.Metric.
type MetricConfig struct {
	Name              string
	Component         string
	Methods           []string
	Enabled           bool
	MetricType        string
	Aggregation       string
	AggregationWindow float64
	MatchResult       string
	MatchResultType   string
	OldestTimestamp   float64
	NewestTimestamp   float64
	NumDataPoints     int64
}

// Metric represents a metric bound to a system: its config plus the state
// of its collection.
type Metric struct {
	*MetricConfig

	// Resolved references
	System            *SystemInstance
	Matcher           ResultMatcher
	ResolvedComponent *ComponentInstance
	ResolvedMethod    *ir.Method

	// Runtime collection state
	stopped   bool
	stopChan  chan bool
	eventChan chan *TraceEvent
	idCounter atomic.Int64
	store     MetricStore
	simCtx    SimulationContext
}

// ProcessTraceEvent handles a trace event. Returns true if accepted.
func (m *Metric) ProcessTraceEvent(ts core.Duration, duration core.Duration, comp *ComponentInstance, method *ir.Method, retVal value.Value, err error) bool {
	if method == nil || comp == nil {
		return false
	}

	if m.ResolvedComponent != nil && comp != m.ResolvedComponent {
		return false
	}

	methodName := method.Name
	methodMatches := false
	for _, mn := range m.Methods {
		if methodName == mn {
			methodMatches = true
			break
		}
	}
	if !methodMatches {
		return false
	}

	if m.Matcher != nil && m.Matcher.Matches(retVal) {
		return false
	}

	nextId := m.idCounter.Add(1)
	event := &TraceEvent{
		Kind:      EventExit,
		ID:        nextId,
		Timestamp: ts,
		Duration:  duration,
		Component: comp,
		Method:    method,
	}

	m.eventChan <- event
	return true
}

func (m *Metric) Stop() {
	if m.stopped || m.stopChan == nil {
		return
	}
	m.stopped = true
	m.stopChan <- true
}

func (m *Metric) Start() {
	if m.stopChan != nil {
		return
	}
	m.stopped = false
	m.eventChan = make(chan *TraceEvent, 1000)
	m.stopChan = make(chan bool)
	go m.run()
}

func (m *Metric) run() {
	defer func() {
		close(m.stopChan)
		close(m.eventChan)
		m.stopChan = nil
		m.eventChan = nil
		m.stopped = true
	}()

	ctx := context.Background()

	if m.MetricType == MetricUtilization {
		m.runUtilizationCollection(ctx)
		return
	}

	window := time.Duration(m.AggregationWindow) * time.Second
	if window <= 0 {
		window = 10 * time.Second
	}
	aggregationTicker := time.NewTicker(window)
	defer aggregationTicker.Stop()

	// Windows are spans of simulated time, keyed by the index of the span a
	// call started in, so a window holds the same calls however fast the
	// simulation runs against the wall clock (#234).
	type pending struct {
		values []float64
		start  time.Time
	}
	windows := map[int64]*pending{}
	flushed, newest := int64(math.MinInt64), int64(math.MinInt64)
	sawEvents := false

	flushThrough := func(last int64) {
		keys := make([]int64, 0, len(windows))
		for k := range windows {
			if k <= last {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
		for _, k := range keys {
			m.flushAggregatedWindow(ctx, windows[k].values, windows[k].start)
			delete(windows, k)
			flushed = k
		}
	}

	addEvent := func(evt *TraceEvent) {
		if evt == nil || m.store == nil {
			return
		}
		var value float64
		if m.MetricType == MetricLatency {
			value = float64(evt.Duration)
		} else {
			value = 1.0
		}

		var at time.Time
		if m.simCtx != nil && m.simCtx.IsSimulationStarted() {
			// Stamp at the call's start: its finish time runs ahead of the wall clock by its latency (#80).
			callStart := evt.Timestamp - evt.Duration
			at = m.simCtx.GetSimulationStartTime().Add(time.Duration(callStart * float64(time.Second)))
		} else {
			at = time.Now()
		}
		k := at.UnixNano() / int64(window)
		if k <= flushed {
			// A call that starts in a window already written counts in the next one.
			k = flushed + 1
		}
		w := windows[k]
		if w == nil {
			w = &pending{start: at}
			windows[k] = w
		}
		w.values = append(w.values, value)
		sawEvents = true

		// Calls arrive a little out of order, so a window is written once
		// calls reach the window after it.
		if k > newest {
			newest = k
			flushThrough(newest - 1)
		}
	}

	for {
		select {
		case <-m.stopChan:
			// select picks among ready cases at random, so events can still be queued (#91).
			for drained := false; !drained; {
				select {
				case evt := <-m.eventChan:
					addEvent(evt)
				default:
					drained = true
				}
			}
			flushThrough(math.MaxInt64)
			return
		case evt := <-m.eventChan:
			addEvent(evt)
		case <-aggregationTicker.C:
			// With no calls for a window, traffic has stopped: write what's left.
			if !sawEvents {
				flushThrough(math.MaxInt64)
			}
			sawEvents = false
		}
	}
}

func (m *Metric) flushAggregatedWindow(ctx context.Context, values []float64, windowStart time.Time) {
	if len(values) == 0 {
		return
	}
	aggregatedValue := m.computeAggregation(values)
	point := &MetricPoint{
		Timestamp: windowStart,
		Value:     aggregatedValue,
		Tags:      make(map[string]string),
	}
	m.store.WritePoint(ctx, m.MetricConfig, point)
}

func (m *Metric) computeAggregation(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}

	switch m.Aggregation {
	case "sum":
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		return sum
	case "avg":
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		return sum / float64(len(values))
	case "min":
		min := values[0]
		for _, v := range values[1:] {
			if v < min {
				min = v
			}
		}
		return min
	case "max":
		max := values[0]
		for _, v := range values[1:] {
			if v > max {
				max = v
			}
		}
		return max
	case "count":
		return float64(len(values))
	case "p50", "p90", "p95", "p99":
		sorted := make([]float64, len(values))
		copy(sorted, values)
		for i := range sorted {
			for j := 0; j < len(sorted)-1-i; j++ {
				if sorted[j] > sorted[j+1] {
					sorted[j], sorted[j+1] = sorted[j+1], sorted[j]
				}
			}
		}
		var percentile float64
		switch m.Aggregation {
		case "p50":
			percentile = 0.50
		case "p90":
			percentile = 0.90
		case "p95":
			percentile = 0.95
		case "p99":
			percentile = 0.99
		}
		idx := int(float64(len(sorted)-1) * percentile)
		return sorted[idx]
	default:
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		return sum
	}
}

func (m *Metric) runUtilizationCollection(ctx context.Context) {
	interval := time.Duration(m.AggregationWindow) * time.Second
	if interval <= 0 {
		interval = 10 * time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-m.stopChan:
			return
		case <-ticker.C:
			m.collectUtilizationMetrics(ctx)
		}
	}
}

func (m *Metric) collectUtilizationMetrics(ctx context.Context) {
	if m.ResolvedComponent == nil || m.store == nil {
		return
	}

	infos := m.ResolvedComponent.GetUtilizationInfo()

	if len(infos) > 0 {
		var utilValue float64
		found := false

		for _, info := range infos {
			if info.IsBottleneck || !found {
				utilValue = info.Utilization
				found = true
				if info.IsBottleneck {
					break
				}
			}
		}

		var timestamp time.Time
		if m.simCtx != nil && m.simCtx.IsSimulationStarted() {
			simTime := m.simCtx.GetSimulationTime()
			timestamp = m.simCtx.GetSimulationStartTime().Add(time.Duration(simTime * float64(time.Second)))
		} else {
			timestamp = time.Now()
		}

		point := &MetricPoint{
			Timestamp: timestamp,
			Value:     utilValue,
			Tags:      make(map[string]string),
		}
		m.store.WritePoint(ctx, m.MetricConfig, point)
	}
}

// ResultMatcher determines if a return value matches the expected result
type ResultMatcher interface {
	Matches(returnValue value.Value) bool
}

// ExactMatcher matches an exact value
type ExactMatcher struct {
	Value value.Value
}

func (m *ExactMatcher) Matches(returnValue value.Value) bool {
	if m.Value == value.Nil {
		return true
	}
	return returnValue.Equals(&m.Value)
}

// NotMatcher inverts the match result
type NotMatcher struct {
	Inner ResultMatcher
}

func (m *NotMatcher) Matches(returnValue value.Value) bool {
	return !m.Inner.Matches(returnValue)
}

// CreateResultMatcher creates a result matcher from a string specification
func CreateResultMatcher(spec string) ResultMatcher {
	if spec == "*" {
		return &ExactMatcher{Value: value.Nil}
	}
	if len(spec) > 2 && spec[:2] == "!=" {
		return &NotMatcher{
			Inner: &ExactMatcher{Value: value.StringValue(spec[2:])},
		}
	}
	return &ExactMatcher{Value: value.StringValue(spec)}
}
