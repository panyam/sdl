package runtime

import "time"

// SimulationContext provides the execution context that generators and metrics
// need without coupling them to a specific orchestrator (DevEnv, server, etc.).
type SimulationContext interface {
	// GetTracer returns the tracer used for metric collection during simulation eval.
	GetTracer() Tracer

	// GetSimulationStartTime returns when the simulation was started.
	GetSimulationStartTime() time.Time

	// IsSimulationStarted returns true if the simulation clock is running.
	IsSimulationStarted() bool

	// GetSimulationTime returns the current virtual simulation time in seconds.
	GetSimulationTime() float64

	// GeneratorFailed reports that a call from g failed with err. g has
	// already stopped generating, and reports only its first failure until it
	// is started again. It is called on one of g's call goroutines (#120).
	GeneratorFailed(g *Generator, err error)
}
