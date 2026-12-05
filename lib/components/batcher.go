package components

import (
	"math"

	sc "github.com/panyam/sdl/lib/core"
)

// BatchingPolicy defines the batch formation strategy.
type BatchingPolicy int

const (
	Combined  BatchingPolicy = iota // Batch when N items arrive or T seconds pass, whichever comes first
	SizeBased                       // Batch when N items arrive
	TimeBased                       // Batch every T seconds
)

// Batcher models the wait an item spends while its batch forms. It doesn't
// call the work that processes the batch: SDL does that after Wait, and flow
// analysis runs that work once per batch (see RateScale, #151).
//
// Limitations:
//   - Wait Time Approximation: Uses analytical formulas (e.g., (N-1)/(2*lambda) for SizeBased,
//     T/2 for TimeBased) to estimate average wait time. Does not capture the full variance
//     or impact of non-Poisson arrival patterns.
//   - Cold Starts: Represents steady-state behavior, doesn't model initially empty batches.
type Batcher struct {
	Name string

	// --- Configuration ---
	Policy      BatchingPolicy // Combined (default), SizeBased or TimeBased
	BatchSize   uint           // N: Target/Max size (used by SizeBased, potentially caps TimeBased avg)
	Timeout     Duration       // T: Time window (used by TimeBased)
	ArrivalRate float64        // λ: Assumed average arrival rate (items/sec)

	// Internal derived values
	avgWaitTime  float64 // Estimated average time an item waits
	avgBatchSize float64 // Estimated average batch size (esp. for TimeBased)
}

// Init initializes the Batcher component with defaults and calculates derived values.
func (b *Batcher) Init() {
	// Step 1: No embedded components to initialize

	// Step 2: Set defaults only for uninitialized fields (zero values)
	if b.BatchSize == 0 {
		b.BatchSize = 1
	}
	if b.Timeout == 0 {
		b.Timeout = 1.0
	}
	if b.ArrivalRate == 0 {
		b.ArrivalRate = 1e-9
	}

	// Step 3: Always calculate derived values based on current parameters
	b.calculateMetrics()

	// log.Printf("Batcher '%s' Init: Policy=%v, N=%d, T=%.3fs, lambda=%.2f, AvgWait=%.6fs, AvgN=%.2f",
	//      b.Name, b.Policy, b.BatchSize, b.Timeout, b.ArrivalRate, b.avgWaitTime, b.avgBatchSize)
}

// calculateMetrics computes the estimated average values based on current parameters.
// Call this after changing Policy, BatchSize, Timeout, or ArrivalRate.
func (b *Batcher) calculateMetrics() {
	b.avgWaitTime, b.avgBatchSize = b.metricsAt(b.ArrivalRate)
}

// metricsAt gives the average wait and the average batch size at arrival
// rate lambda.
func (b *Batcher) metricsAt(lambda float64) (avgWait, avgBatch float64) {
	n := float64(max(b.BatchSize, 1))
	// sizeWait is the wait for N items to arrive. A batch of one never
	// waits, and at an unknown rate the batch never fills.
	sizeWait := 0.0
	if n > 1 {
		sizeWait = math.Inf(1)
		if lambda > 1e-9 {
			sizeWait = (n - 1) / (2.0 * lambda)
		}
	}
	timeBatch := max(lambda*b.Timeout, 1.0) // Process at least 1 on average if T>0

	avgBatch = n
	switch b.Policy {
	case SizeBased:
		avgWait = sizeWait
		if math.IsInf(avgWait, 1) {
			avgWait = 0
		}
	case TimeBased:
		avgWait = b.Timeout / 2.0
		avgBatch = timeBatch
	case Combined:
		// The batch closes when it fills, unless the timeout comes first.
		avgWait = min(sizeWait, b.Timeout/2.0)
		avgBatch = min(n, timeBatch)
	}
	return max(avgWait, 0), avgBatch
}

// AvgBatchSize is the average number of items in a batch at the current
// arrival rate.
func (b *Batcher) AvgBatchSize() float64 {
	b.calculateMetrics()
	return b.avgBatchSize
}

// SetArrivalRate records the rate items arrive at, which flow analysis
// supplies. A batch fills faster at a higher rate.
func (b *Batcher) SetArrivalRate(method string, rate float64) error {
	b.ArrivalRate = rate
	return nil
}

// GetArrivalRate returns the rate items arrive at, for every method.
func (b *Batcher) GetArrivalRate(method string) float64 {
	return b.ArrivalRate
}

// RateScale implements RateScaler. After Wait, the work for a batch runs once
// per batch, so it sees the incoming rate divided by the average batch size
// at that rate. Other methods leave the rate alone.
func (b *Batcher) RateScale(method string, inputRate float64) float64 {
	if method != "Wait" {
		return 1
	}
	_, avgBatch := b.metricsAt(inputRate)
	return 1 / avgBatch
}

// NewBatcher creates and initializes a new Batcher component.
func NewBatcher(name string) (out *Batcher) {
	out = &Batcher{Name: name}
	out.Init()
	return
}

// Wait gives the time one item waits for its batch to form, as outcomes
// that always succeed. Its parameters may have changed since Init, as an SDL
// override sets them after construction, so it recomputes the averages first.
func (b *Batcher) Wait() *Outcomes[sc.AccessResult] {
	b.calculateMetrics()
	// This uses an analytical approximation for the average wait time and
	// approximates the distribution around that average. It doesn't track
	// individual arrivals or the current batch fill level.
	waitOutcomes := &Outcomes[sc.AccessResult]{}
	avgWait := b.avgWaitTime
	if avgWait < 1e-9 {
		return waitOutcomes.Add(1.0, sc.AccessResult{Success: true, Latency: 0})
	}
	// Use percentile approximation of an exponential wait
	percentiles := []float64{0.10, 0.30, 0.50, 0.70, 0.90}
	for _, p := range percentiles {
		waitTime := -avgWait * math.Log(1.0-p)
		waitOutcomes.Add(1.0/float64(len(percentiles)), sc.AccessResult{Success: true, Latency: waitTime})
	}
	return waitOutcomes
}
