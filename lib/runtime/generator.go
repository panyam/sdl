package runtime

import (
	"log"
	goruntime "runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
)

// GeneratorConfig is what a generator is set to do: drive Component.Method at
// Rate calls per RateInterval, for Duration seconds (0 = until stopped).
// services converts it to and from the wire's sdl.v1.Generator.
type GeneratorConfig struct {
	Name      string
	Component string
	Method    string
	Rate      float64
	Duration  float64
	Enabled   bool
}

// Generator represents a traffic generator bound to a system: its config
// plus the state of its run loop.
type Generator struct {
	*GeneratorConfig

	// Rate configuration not in proto
	RateInterval core.Duration // Interval in seconds (default 1.0 = per second)

	// Resolved references (populated during system init)
	ResolvedComponent *ComponentInstance
	ResolvedMethod    *ir.Method

	// Runtime execution state
	stopped         atomic.Bool
	failed          atomic.Bool   // set by the first failing call; reset by Start
	stopChan        chan bool     // closed by Stop; owned by Start/Stop, never touched by the run loop
	done            chan struct{} // closed when the run loop exits
	SimCtx          SimulationContext
	System          *SystemInstance
	nextVirtualTime core.Duration
	timeMutex       sync.Mutex
	GenFunc         func(iter int)
	newTicker       func(time.Duration) *time.Ticker // tests stand in a slower clock
}

// RPS returns the effective requests per second.
func (g *Generator) RPS() float64 {
	if g.RateInterval <= 0 {
		return g.Rate // assume per second
	}
	return g.Rate / g.RateInterval
}

// IsRunning returns true if the generator is currently running.
func (g *Generator) IsRunning() bool {
	return g.Enabled && !g.stopped.Load()
}

// Stop stops the generator. With wait, it returns once the run loop has exited.
// Start and Stop are not safe to call concurrently with each other; DevEnv
// serializes them under its generators lock. The run loop itself writes none of
// Enabled, stopChan or done, so readers holding that lock see a stable value.
func (g *Generator) Stop(wait bool) error {
	if g.stopChan == nil {
		return nil
	}
	log.Printf("Generator %s: Stopping...", g.Name)
	g.stopped.Store(true)
	close(g.stopChan)
	g.stopChan = nil
	g.Enabled = false
	if wait {
		<-g.done
	}
	return nil
}

// Start starts a generator. It is a no-op if the generator is already enabled,
// and a generator with a non-positive rate stays stopped.
func (g *Generator) Start() error {
	if g.Enabled {
		return nil
	}
	if g.Rate <= 0 {
		log.Printf("Generator %s: rate %v is not positive, not running", g.Name, g.Rate)
		return nil
	}
	g.Enabled = true
	// A generator started late, or again after a stop, picks up at the
	// simulation's clock rather than where it left off (#234).
	if g.SimCtx != nil && g.SimCtx.IsSimulationStarted() {
		g.timeMutex.Lock()
		g.nextVirtualTime = max(g.nextVirtualTime, core.Duration(g.SimCtx.GetSimulationTime()))
		g.timeMutex.Unlock()
	}
	g.stopped.Store(false)
	g.failed.Store(false)
	g.stopChan = make(chan bool)
	g.done = make(chan struct{})
	go g.run(g.stopChan, g.done)
	return nil
}

func (g *Generator) run(stop <-chan bool, done chan<- struct{}) {
	defer func() {
		log.Printf("Generator %s: Stopped", g.Name)
		close(done)
	}()

	// Low rates tick once a call, high rates every 10ms with a batch per tick.
	interval := 10 * time.Millisecond
	if g.Rate <= 100 {
		interval = time.Duration(float64(time.Second) / g.Rate)
	}
	newTicker := time.NewTicker
	if g.newTicker != nil {
		newTicker = g.newTicker
	}
	ticker := newTicker(interval)
	defer ticker.Stop()

	log.Printf("Generator %s: Starting at %v RPS, ticking every %v", g.Name, g.Rate, interval)

	maxConcurrent := goruntime.NumCPU() * 2
	sem := make(chan struct{}, maxConcurrent)
	start := time.Now()
	var made int64
	batchCount := 0

	defer func() { log.Printf("Generator %s: Stopped after %d batches", g.Name, batchCount) }()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			// A tick can arrive late or not at all, as in a browser worker,
			// so the calls due come from the time elapsed, not the tick count (#234).
			due := int64(time.Since(start).Seconds() * g.Rate)
			batchSize := int(due - made)
			made = due

			if batchSize > 0 {
				batchCount++
				if batchCount%100 == 0 {
					log.Printf("Generator %s: Processed %d batches, current batch size: %d, Stopped: %v", g.Name, batchCount, batchSize, g.stopped.Load())
				}
			}

			virtualTimes := make([]core.Duration, batchSize)
			for i := range batchSize {
				virtualTimes[i] = g.getNextVirtualTime()
			}

			for i := range batchSize {
				if g.stopped.Load() {
					return
				}
				vTime := virtualTimes[i]
				if g.GenFunc != nil {
					g.GenFunc(i)
					continue
				}

				select {
				case <-stop:
					return
				case sem <- struct{}{}:
					go func(virtualTime core.Duration) {
						defer func() { <-sem }()
						g.executeAtVirtualTime(virtualTime)
					}(vTime)
				}
			}
		}
	}
}

func (g *Generator) getNextVirtualTime() core.Duration {
	g.timeMutex.Lock()
	defer g.timeMutex.Unlock()
	current := g.nextVirtualTime
	g.nextVirtualTime += core.Duration(1.0 / float64(g.Rate))
	return current
}

func (g *Generator) executeAtVirtualTime(virtualTime core.Duration) {
	eval := NewSimpleEval(g.System.File, g.SimCtx.GetTracer())
	env := g.System.Env.Push()
	currTime := virtualTime

	// Component may be a dotted path into system parameters, e.g. "arch.webserver"
	if _, err := eval.Call(env, g.Component, g.Method, &currTime); err != nil {
		g.fail(err)
	}
}

// fail stops the run loop on a call's error. Calls already in flight may fail
// too, but only the first is reported.
func (g *Generator) fail(err error) {
	if !g.failed.CompareAndSwap(false, true) {
		return
	}
	g.stopped.Store(true)
	log.Printf("Generator %s: stopped after a failed call: %v", g.Name, err)
	g.SimCtx.GeneratorFailed(g, err)
}
