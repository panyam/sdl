package runtime

import (
	"log"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/decl"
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
	ResolvedMethod    *MethodDecl

	// Runtime execution state
	stopped         atomic.Bool
	stopChan        chan bool     // closed by Stop; owned by Start/Stop, never touched by the run loop
	done            chan struct{} // closed when the run loop exits
	SimCtx          SimulationContext
	System          *SystemInstance
	nextVirtualTime core.Duration
	timeMutex       sync.Mutex
	GenFunc         func(iter int)
}

// RPS returns the effective requests per second.
func (g *Generator) RPS() float64 {
	if g.RateInterval <= 0 {
		return g.Rate // assume per second
	}
	return g.Rate / g.RateInterval
}

// NewGeneratorFromSpec creates a Generator from a compile-time GeneratorSpec.
func NewGeneratorFromSpec(spec *GeneratorSpec) *Generator {
	return &Generator{
		GeneratorConfig: &GeneratorConfig{

			Name:      spec.Name,
			Component: spec.ComponentPath,
			Method:    spec.MethodName,
			Rate:      spec.Rate,
			Duration:  spec.Duration,
			Enabled:   true,
		},
		RateInterval: spec.RateInterval,
	}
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
	g.stopped.Store(false)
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

	if g.Rate > 100 {
		g.runBatched(stop)
	} else {
		g.runSimple(stop)
	}
}

func (g *Generator) runSimple(stop <-chan bool) {
	interval := time.Duration(float64(time.Second) / g.Rate)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	log.Printf("Generator %s: Starting Simple execution at %v RPS", g.Name, g.Rate)

	genFunc := g.GenFunc
	if genFunc == nil {
		genFunc = func(iter int) { g.executeAtVirtualTime(g.getNextVirtualTime()) }
	}

	for i := 0; ; i++ {
		if i%100 == 0 {
			log.Printf("Low RPS Generator %s: Processed %d iterations, Stopped: %t, Rate: %f, interval: %v", g.Name, i, g.stopped.Load(), g.Rate, interval)
		}
		select {
		case <-stop:
			return
		case <-ticker.C:
			genFunc(i)
		}
	}
}

func (g *Generator) runBatched(stop <-chan bool) {
	batchInterval := 10 * time.Millisecond
	ticker := time.NewTicker(batchInterval)
	defer ticker.Stop()

	eventsPerBatch := float64(g.Rate) * batchInterval.Seconds()

	log.Printf("Generator %s: Starting batched execution at %v RPS (%.2f events per %v batch)",
		g.Name, g.Rate, eventsPerBatch, batchInterval)

	maxConcurrent := goruntime.NumCPU() * 2
	sem := make(chan struct{}, maxConcurrent)
	batchCount := 0
	eventAccumulator := 0.0

	defer func() { log.Printf("Generator %s: Stopped after %d batches", g.Name, batchCount) }()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			eventAccumulator += eventsPerBatch
			batchSize := int(eventAccumulator)
			eventAccumulator -= float64(batchSize)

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
	callExpr := &decl.CallExpr{
		Function: buildMemberAccessExpr(append(strings.Split(g.Component, "."), g.Method)),
	}

	result, _ := eval.Eval(callExpr, env, &currTime)
	if eval.HasErrors() {
		log.Printf("Generator %s error during eval", g.Name)
	} else if result.IsNil() {
		// Normal for void methods
	}
}
