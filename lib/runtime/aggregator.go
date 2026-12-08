package runtime

import (
	"fmt"
	"math"
	"slices"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

type Aggregator interface {
	Eval(eval *SimpleEval, currTime *core.Duration, futures []Value) (result Value, returned bool)
}

// WaitAll waits for every future, and a gobatch future runs once per
// iteration, each from the wait's start. The wait takes as long as the
// slowest iteration, and fails if any iteration fails. The trace shows the
// calls of a future's first iteration only.
type WaitAll struct {
	TimeoutValue       core.Duration
	SuccessResultCodes []Value
}

func (t *WaitAll) Eval(eval *SimpleEval, currTime *core.Duration, futures []Value) (result Value, returned bool) {
	maxLatency := 0.0
	allFuturesSucceeded := true

	for _, futureVal := range futures {
		if futureVal.Type.Tag != TypeTagFuture {
			panic(fmt.Sprintf("wait expected a future, but got %s", futureVal.Type.String()))
		}
		fval := futureVal.Value.(*FutureValue)

		// Set the tracer's parent context before evaluating the deferred code
		if eval.Tracer != nil && fval.TraceID > 0 {
			eval.Tracer.PushParentID(fval.TraceID)
		}

		var futureLatency core.Duration
		var res Value
		succeeded := true
		if cdf := batchCDFFor(eval, fval, t.SuccessResultCodes); cdf != nil {
			futureLatency, succeeded = cdf.sampleAll(loopCount(fval), eval.Rand)
		} else {
			for i := range loopCount(fval) {
				var latency core.Duration
				r, ret := runIteration(eval, fval.Body, &latency, i > 0)
				if !ret || !t.isSuccess(r) {
					succeeded = false
				}
				if i == 0 || latency > futureLatency {
					futureLatency = latency
				}
				if i == 0 {
					res = r
				}
			}
		}

		// Emit exit event for the future
		if eval.Tracer != nil && fval.TraceID > 0 {
			// For go expressions, we don't have component/method info
			eval.Tracer.Exit(*currTime, futureLatency, nil, nil, res, nil)
			eval.Tracer.PopParent()
		}

		if !succeeded {
			allFuturesSucceeded = false
		}

		maxLatency = math.Max(maxLatency, futureLatency)
	}

	// For now, let's just assume the aggregation returns the first success code provided.
	if allFuturesSucceeded && len(t.SuccessResultCodes) > 0 {
		// If all futures returned a success code, then the aggregator returns that code.
		// This is a simplification; a real aggregator might return a summary.
		result = t.SuccessResultCodes[0]
	} else {
		// Fallback if any future failed or no success code was provided.
		// Here, we should return a sensible failure value. Let's find "InternalError" in the enum.
		// This is still a placeholder for proper error handling.
		if len(t.SuccessResultCodes) > 0 {
			enumType := t.SuccessResultCodes[0].Type
			if enumType.Tag == value.TypeTagEnum {
				errIndex := slices.Index(enumType.Info.(*ir.EnumTypeInfo).Variants, "InternalError")
				if errIndex >= 0 {
					result, _ = NewValue(enumType, errIndex)
				}
			}
		}
		if result.IsNil() {
			result = BoolValue(false)
		}
	}

	// The latency of the wait is the makespan of the parallel operations.
	result.Time = maxLatency
	*currTime += maxLatency

	return
}

// runIteration runs one iteration of a future's body. With untraced set, the
// body's calls stay out of the trace, unless the tracer is a Watcher, which
// sees every call.
func runIteration(eval *SimpleEval, body ThunkValue, latency *core.Duration, untraced bool) (Value, bool) {
	if _, watcher := eval.Tracer.(Watcher); untraced && eval.Tracer != nil && !watcher {
		tracer := eval.Tracer
		eval.Tracer = nil
		defer func() { eval.Tracer = tracer }()
	}
	return eval.runFuture(body, latency)
}

func (t *WaitAll) isSuccess(res Value) bool {
	for _, code := range t.SuccessResultCodes {
		if res.Equals(&code) {
			return true
		}
	}
	return false
}

// loopCount is the number of iterations a gobatch future runs, or 1 for a
// go future.
func loopCount(fval *FutureValue) int64 {
	if !fval.LoopValue.IsNil() {
		if n, err := fval.LoopValue.GetInt(); err == nil {
			return n
		}
	}
	return 1
}

// WaitAny returns at the first reply with a success code: a quorum of one.
type WaitAny struct {
	TimeoutValue       core.Duration
	SuccessResultCodes []Value
}

func (t *WaitAny) Eval(eval *SimpleEval, currTime *core.Duration, futures []Value) (result Value, returned bool) {
	q := &WaitQuorum{Quorum: 1, SuccessResultCodes: t.SuccessResultCodes}
	return q.Eval(eval, currTime, futures)
}

// WaitQuorum waits for Quorum replies with a success code. Every future
// runs, and a gobatch future runs once per iteration, each from the wait's
// start. The trace shows the calls of a future's first iteration only. The
// wait takes as long as the Quorum-th fastest success. If fewer
// than Quorum can succeed, it fails when the reply that rules the quorum
// out arrives, and returns InternalError.
type WaitQuorum struct {
	Quorum             int
	SuccessResultCodes []Value
}

func (t *WaitQuorum) Eval(eval *SimpleEval, currTime *core.Duration, futures []Value) (result Value, returned bool) {
	if len(futures) == 1 && t.Quorum >= 1 && futures[0].Type.Tag == TypeTagFuture {
		fval := futures[0].Value.(*FutureValue)
		if cdf := batchCDFFor(eval, fval, t.SuccessResultCodes); cdf != nil {
			latency, ok := cdf.sampleQuorum(loopCount(fval), int64(t.Quorum), eval.Rand)
			if ok {
				result = t.successResult()
			} else {
				result = failureResult(t.SuccessResultCodes)
			}
			result.Time = latency
			*currTime += latency
			return
		}
	}
	var successes, failures []float64
	for _, futureVal := range futures {
		if futureVal.Type.Tag != TypeTagFuture {
			panic(fmt.Sprintf("wait expected a future, but got %s", futureVal.Type.String()))
		}
		fval := futureVal.Value.(*FutureValue)
		if eval.Tracer != nil && fval.TraceID > 0 {
			eval.Tracer.PushParentID(fval.TraceID)
		}
		count := loopCount(fval)
		var slowest core.Duration
		var last Value
		for i := range count {
			var latency core.Duration
			res, ret := runIteration(eval, fval.Body, &latency, i > 0)
			if ret && t.isSuccess(res) {
				successes = append(successes, latency)
			} else {
				failures = append(failures, latency)
			}
			slowest = math.Max(slowest, latency)
			last = res
		}
		if eval.Tracer != nil && fval.TraceID > 0 {
			eval.Tracer.Exit(*currTime, slowest, nil, nil, last, nil)
			eval.Tracer.PopParent()
		}
	}
	slices.Sort(successes)
	slices.Sort(failures)

	var latency core.Duration
	if t.Quorum <= len(successes) {
		latency = successes[t.Quorum-1]
		result = t.successResult()
	} else {
		// The quorum fails at the (n-k+1)-th failure, or when the last
		// reply arrives if there were too few futures to reach it.
		allowed := len(successes) + len(failures) - t.Quorum
		if allowed >= 0 && allowed < len(failures) {
			latency = failures[allowed]
		} else {
			latency = slices.Max(append(successes, failures...))
		}
		result = failureResult(t.SuccessResultCodes)
	}
	result.Time = latency
	*currTime += latency
	return
}

func (t *WaitQuorum) successResult() Value {
	if len(t.SuccessResultCodes) > 0 {
		return t.SuccessResultCodes[0]
	}
	return BoolValue(true)
}

// batchCDFFor returns the CDF to sample a gobatch future from in one draw,
// or nil when the batch must run every iteration: the tracer isn't a Watcher
// or watches a call in the body, the evaluator walks batches, the future
// isn't a batch, or its body can't be summarized (#221).
func batchCDFFor(eval *SimpleEval, fval *FutureValue, codes []Value) *batchCDF {
	watcher, ok := eval.Tracer.(Watcher)
	if (eval.Tracer != nil && !ok) || eval.WalkBatches || fval.LoopValue.IsNil() || loopCount(fval) < 1 {
		return nil
	}
	code, ok := fval.Body.Stmt.(irCode)
	if !ok || code.frame.self.Type == nil {
		return nil
	}
	sum := componentOf(code.frame.self).batchSummaryFor(eval, code)
	if sum == nil || (watcher != nil && sum.watched(watcher)) {
		return nil
	}
	return sum.cdf(codes)
}

func (t *WaitQuorum) isSuccess(res Value) bool {
	for _, code := range t.SuccessResultCodes {
		if res.Equals(&code) {
			return true
		}
	}
	return len(t.SuccessResultCodes) == 0 && res.IsTrue()
}

// failureResult is the InternalError variant of the success codes' enum, or
// false when there is none.
func failureResult(codes []Value) Value {
	if len(codes) > 0 && codes[0].Type.Tag == value.TypeTagEnum {
		enumType := codes[0].Type
		if i := slices.Index(enumType.Info.(*ir.EnumTypeInfo).Variants, "InternalError"); i >= 0 {
			v, _ := NewValue(enumType, i)
			return v
		}
	}
	return BoolValue(false)
}

func (r *Runtime) CreateAggregator(name string, aggParams []Value) Aggregator {
	if name == "WaitAll" {
		return &WaitAll{SuccessResultCodes: aggParams}
	}
	if name == "WaitAny" {
		return &WaitAny{SuccessResultCodes: aggParams}
	}
	if name == "WaitQuorum" {
		if len(aggParams) == 0 {
			panic("WaitQuorum needs a quorum")
		}
		k, err := aggParams[0].GetInt()
		ensureNoErr(err)
		if k < 1 {
			panic(fmt.Sprintf("WaitQuorum's quorum must be at least 1, got %d", k))
		}
		return &WaitQuorum{Quorum: int(k), SuccessResultCodes: aggParams[1:]}
	}
	panic(fmt.Sprintf("Native aggregator not registered: %s", name))
}
