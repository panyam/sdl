package services

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/panyam/sdl/gen/go/sdl/v1/plain"
	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/loader"
	"github.com/panyam/sdl/lib/runtime"
	"github.com/panyam/sdl/lib/value"
)

// DevEnv is the primary simulation coordinator, replacing Canvas + CanvasViewPresenter.
// It is constructed with a FileResolver, owns a Runtime internally, and pushes typed
// updates to an attached WorkspacePage.
type DevEnv struct {
	runtime       *runtime.Runtime
	activeSystem  *runtime.SystemInstance
	loadedSystems map[string]*runtime.SystemInstance

	// Generator management
	generators     map[string]*runtime.Generator
	generatorsLock sync.RWMutex

	// Metrics
	metricTracer *runtime.MetricTracer

	// Flow analysis
	// flowLock guards the three current flow fields. Lock order: flowLock
	// before generatorsLock, since a recompute reads the generators while it
	// holds flowLock (#163).
	flowLock            sync.Mutex
	currentFlowScope    *runtime.FlowScope
	currentFlowRates    runtime.RateMap
	currentFlowStrategy string
	manualRateOverrides map[string]float64

	// Simulation time
	simulationStartTime time.Time
	simulationStarted   bool

	// Page handler (single panel endpoint, like CanvasDashboardPage)
	page     WorkspacePage
	pageLock sync.RWMutex

	// ValidateFile's own loader, apart from the runtime's (#110)
	validator *validator
}

// NewDevEnv creates a new DevEnv with the given file resolver.
func NewDevEnv(resolver loader.FileResolver) *DevEnv {
	sdlLoader := loader.NewLoader(nil, resolver, 10)
	rt := runtime.NewRuntime(sdlLoader.FileSource())
	return &DevEnv{
		runtime:             rt,
		loadedSystems:       make(map[string]*runtime.SystemInstance),
		generators:          make(map[string]*runtime.Generator),
		manualRateOverrides: make(map[string]float64),
		validator:           newValidator(resolver),
	}
}

// SimulationContext implementation

func (d *DevEnv) GetTracer() runtime.Tracer         { return d.metricTracer }
func (d *DevEnv) GetSimulationStartTime() time.Time { return d.simulationStartTime }
func (d *DevEnv) IsSimulationStarted() bool         { return d.simulationStarted }

// GetSimulationTime returns the seconds since the simulation started. The
// generators keep their calls' simulated times in step with it (#234).
func (d *DevEnv) GetSimulationTime() float64 {
	if !d.simulationStarted {
		return 0
	}
	return time.Since(d.simulationStartTime).Seconds()
}

// GeneratorFailed stops g, logs its failed call to the page's console,
// shows g stopped (#120), and recomputes the flow rates without g's traffic,
// as stopping a generator does. It runs on g's goroutine; flowLock keeps the
// recompute from racing with the request goroutines (#163).
func (d *DevEnv) GeneratorFailed(g *runtime.Generator, err error) {
	d.generatorsLock.Lock()
	current := d.generators[g.Name] == g
	if current {
		g.Stop(false)
	}
	d.generatorsLock.Unlock()
	if page := d.getPage(); page != nil {
		page.LogMessage("error", fmt.Sprintf("generator '%s' stopped: %v", g.Name, err), "generator")
		if current {
			page.UpdateGenerator(g.Name, d.generatorProto(g))
		}
	}
	if current {
		if rerr := d.recomputeSystemFlows(); rerr != nil {
			slog.Warn("Failed to recompute flows after a generator failed", "generator", g.Name, "error", rerr)
		}
	}
}

// Page handler management

// SetPage attaches a WorkspacePage that will receive all panel updates.
func (d *DevEnv) SetPage(page WorkspacePage) {
	d.pageLock.Lock()
	defer d.pageLock.Unlock()
	d.page = page
}

// ClearPage removes the current page handler.
func (d *DevEnv) ClearPage() {
	d.pageLock.Lock()
	defer d.pageLock.Unlock()
	d.page = nil
}

func (d *DevEnv) getPage() WorkspacePage {
	d.pageLock.RLock()
	defer d.pageLock.RUnlock()
	return d.page
}

// Core API

// LoadFile parses an SDL file and makes its systems available. Loading a file that is
// already loaded resets its systems to their declared state.
func (d *DevEnv) LoadFile(filePath string) error {
	fileInst, err := d.runtime.LoadFile(filePath)
	if err != nil {
		return err
	}

	// Other loaded files that import this one link against its new source,
	// and any that no longer load are dropped with a warning (#181).
	changed, failed := d.runtime.Refresh(fileInst.Module.Path)

	// Drop this file's cached systems so the next Use builds them fresh (#62),
	// and any whose file no longer declares them (#135). An active system
	// from this file or a changed importer is rebuilt now, with its
	// generators stopped. An active system whose file no longer loads stops.
	activeName := d.GetActiveSystemName()
	rebuildActive := false
	available := d.runtime.AvailableSystems()
	for name := range d.loadedSystems {
		if available[name] == nil {
			delete(d.loadedSystems, name)
		}
	}
	for _, inst := range append([]*runtime.FileInstance{fileInst}, changed...) {
		for _, sys := range inst.Module.Systems {
			if _, ok := d.loadedSystems[sys.Name]; ok {
				delete(d.loadedSystems, sys.Name)
				rebuildActive = rebuildActive || sys.Name == activeName
			}
		}
	}
	for _, path := range slices.Sorted(maps.Keys(failed)) {
		msg := fmt.Sprintf("%s stopped loading after %s changed: %v", path, fileInst.Module.Path, failed[path])
		slog.Warn(msg)
		if page := d.getPage(); page != nil {
			page.LogMessage("warning", msg, "loader")
		}
	}
	if activeName != "" && available[activeName] == nil {
		d.stopActiveSystem()
	} else if rebuildActive {
		if err := d.Use(activeName); err != nil {
			return err
		}
	}

	if page := d.getPage(); page != nil {
		page.OnAvailableSystemsChanged(d.AvailableSystems())
	}
	return nil
}

// stopActiveSystem stops the active system's generators and clears it, its
// generators, metrics and flow state, and tells the page no system is
// active.
func (d *DevEnv) stopActiveSystem() {
	d.stopAllGeneratorsInternal()
	d.generatorsLock.Lock()
	d.generators = make(map[string]*runtime.Generator)
	d.generatorsLock.Unlock()
	if d.metricTracer != nil {
		d.metricTracer.Clear()
		d.metricTracer = nil
	}
	d.flowLock.Lock()
	d.currentFlowScope = nil
	d.currentFlowRates = nil
	d.flowLock.Unlock()
	d.activeSystem = nil
	d.simulationStarted = false
	if page := d.getPage(); page != nil {
		page.OnSystemChanged("", d.AvailableSystems())
	}
}

// AvailableSystems returns the names of all systems discovered across loaded files.
func (d *DevEnv) AvailableSystems() []string {
	systems := d.runtime.AvailableSystems()
	return slices.Collect(maps.Keys(systems))
}

// ActiveSystem returns the currently active system instance, or nil.
func (d *DevEnv) ActiveSystem() *runtime.SystemInstance {
	return d.activeSystem
}

// GetActiveSystemName returns the name of the active system, or empty string.
func (d *DevEnv) GetActiveSystemName() string {
	if d.activeSystem == nil {
		return ""
	}
	return d.activeSystem.GetSystemName()
}

// ListGenerators returns proto Generator copies for all registered generators.
func (d *DevEnv) ListGenerators() []*plain.Generator {
	d.generatorsLock.RLock()
	defer d.generatorsLock.RUnlock()
	result := make([]*plain.Generator, 0, len(d.generators))
	for _, gen := range d.generators {
		result = append(result, ToPlainGenerator(gen.GeneratorConfig))
	}
	return result
}

// ListMetrics returns proto Metric copies for all tracked metrics.
func (d *DevEnv) ListMetrics() []*plain.Metric {
	if d.metricTracer == nil {
		return nil
	}
	var out []*plain.Metric
	for _, m := range d.metricTracer.ListMetrics() {
		out = append(out, ToPlainMetric(m))
	}
	return out
}

// Use activates a system by name. Creates the SystemInstance if needed,
// wires up declared generators and metrics, and notifies the page handler.
func (d *DevEnv) Use(systemName string) error {
	if d.loadedSystems[systemName] == nil {
		system, err := d.runtime.NewSystem(systemName)
		if err != nil {
			return err
		}
		d.loadedSystems[systemName] = system
	}

	// Stop existing generators before switching
	d.stopAllGeneratorsInternal()

	d.activeSystem = d.loadedSystems[systemName]

	// Reset metric tracer
	if d.metricTracer != nil {
		d.metricTracer.Clear()
	}
	d.metricTracer = runtime.NewMetricTracer(d.activeSystem, d)

	// Reset simulation time
	d.simulationStarted = false

	// Initialize flow contexts
	d.initializeFlowContexts()

	// Auto-create generators and metrics declared in the system block
	if err := d.createDeclaredGenerators(); err != nil {
		return err
	}
	if err := d.createDeclaredMetrics(); err != nil {
		return err
	}

	// Notify page handler
	if page := d.getPage(); page != nil {
		page.OnSystemChanged(systemName, d.AvailableSystems())

		// Push diagram
		if diagram, err := d.GetSystemDiagram(); err == nil {
			page.UpdateDiagram(diagram)
		}

		// Push generators
		d.generatorsLock.RLock()
		for name, gen := range d.generators {
			page.UpdateGenerator(name, ToPlainGenerator(gen.GeneratorConfig))
		}
		d.generatorsLock.RUnlock()

		// Push metrics
		if d.metricTracer != nil {
			for _, m := range d.metricTracer.ListMetrics() {
				page.UpdateMetric(m.Name, ToPlainMetric(m))
			}
		}
	}

	return nil
}

// Generator management

// AddGenerator adds and starts a new generator.
func (d *DevEnv) AddGenerator(gen *runtime.Generator) error {
	if gen.Name == "" {
		return fmt.Errorf("generator ID cannot be empty")
	}
	if d.activeSystem == nil {
		return fmt.Errorf("no active system: %w", runtime.ErrNoActiveSystem)
	}

	gen.SimCtx = d
	gen.System = d.activeSystem

	// Resolve component and method if not already resolved. A target that doesn't
	// resolve is rejected here: its first generated call would panic the evaluator.
	if gen.ResolvedComponent == nil && gen.Component != "" {
		gen.ResolvedComponent = d.activeSystem.FindComponent(gen.Component)
	}
	if gen.ResolvedComponent == nil {
		return fmt.Errorf("generator '%s': component '%s' not found in system", gen.Name, gen.Component)
	}
	if gen.ResolvedComponent.Component.Method(gen.Method) == nil {
		return fmt.Errorf("generator '%s': method '%s' not found on '%s'", gen.Name, gen.Method, gen.Component)
	}

	d.generatorsLock.Lock()
	if d.generators[gen.Name] != nil {
		d.generatorsLock.Unlock()
		return fmt.Errorf("generator '%s' already exists", gen.Name)
	}
	d.generators[gen.Name] = gen
	gen.Start()
	d.generatorsLock.Unlock()

	if page := d.getPage(); page != nil {
		page.UpdateGenerator(gen.Name, d.generatorProto(gen))
	}

	return nil
}

// UpdateGenerator updates an existing generator's rate. A running generator
// is restarted, since its loop reads the rate only when it starts.
func (d *DevEnv) UpdateGenerator(name string, rate float64) error {
	d.generatorsLock.Lock()
	gen, ok := d.generators[name]
	if !ok {
		d.generatorsLock.Unlock()
		return fmt.Errorf("generator '%s' not found", name)
	}
	wasRunning := gen.IsRunning()
	if wasRunning {
		gen.Stop(true)
	}
	gen.Rate = rate
	var err error
	if wasRunning {
		err = gen.Start()
	}
	d.generatorsLock.Unlock()
	if err != nil {
		return err
	}

	if page := d.getPage(); page != nil {
		page.UpdateGenerator(name, d.generatorProto(gen))
	}
	return d.recomputeSystemFlows()
}

// RemoveGenerator stops and removes a generator by name.
func (d *DevEnv) RemoveGenerator(name string) error {
	d.generatorsLock.Lock()
	gen, ok := d.generators[name]
	if !ok {
		d.generatorsLock.Unlock()
		return fmt.Errorf("generator '%s' not found", name)
	}
	delete(d.generators, name)
	gen.Stop(false)
	d.generatorsLock.Unlock()

	if page := d.getPage(); page != nil {
		page.RemoveGenerator(name)
	}
	return nil
}

// generatorProto snapshots gen for the page under the generators lock, since a
// failed call can stop gen from a generator's goroutine (#120).
func (d *DevEnv) generatorProto(gen *runtime.Generator) *plain.Generator {
	d.generatorsLock.RLock()
	defer d.generatorsLock.RUnlock()
	return ToPlainGenerator(gen.GeneratorConfig)
}

// StartGenerator starts a generator by name.
func (d *DevEnv) StartGenerator(name string) error {
	d.generatorsLock.Lock()
	gen, ok := d.generators[name]
	var err error
	if ok {
		err = gen.Start()
	}
	d.generatorsLock.Unlock()
	if !ok {
		return fmt.Errorf("generator '%s' not found", name)
	}
	if err != nil {
		return err
	}

	// Mark simulation as started on first generator start
	if !d.simulationStarted {
		d.simulationStarted = true
		d.simulationStartTime = time.Now()
	}

	if page := d.getPage(); page != nil {
		page.UpdateGenerator(name, d.generatorProto(gen))
	}
	return d.recomputeSystemFlows()
}

// StopGenerator stops a generator by name.
func (d *DevEnv) StopGenerator(name string) error {
	d.generatorsLock.Lock()
	gen, ok := d.generators[name]
	if ok {
		gen.Stop(false)
	}
	d.generatorsLock.Unlock()
	if !ok {
		return fmt.Errorf("generator '%s' not found", name)
	}

	if page := d.getPage(); page != nil {
		page.UpdateGenerator(name, d.generatorProto(gen))
	}
	return d.recomputeSystemFlows()
}

// StartAllGenerators starts all registered generators and reports how many
// it started and how many were already running.
func (d *DevEnv) StartAllGenerators() (total, started, alreadyRunning int, err error) {
	d.generatorsLock.Lock()
	total = len(d.generators)
	if !d.simulationStarted && total > 0 {
		d.simulationStarted = true
		d.simulationStartTime = time.Now()
	}
	var updates []*plain.Generator
	for _, gen := range d.generators {
		if gen.IsRunning() {
			alreadyRunning++
			continue
		}
		if err = gen.Start(); err != nil {
			break
		}
		started++
		updates = append(updates, ToPlainGenerator(gen.GeneratorConfig))
	}
	d.generatorsLock.Unlock()

	if page := d.getPage(); page != nil {
		for _, g := range updates {
			page.UpdateGenerator(g.Name, g)
		}
	}
	if err != nil {
		return total, started, alreadyRunning, err
	}
	return total, started, alreadyRunning, d.recomputeSystemFlows()
}

// StopAllGenerators stops all registered generators and reports how many
// it stopped and how many were already stopped.
func (d *DevEnv) StopAllGenerators() (total, stopped, alreadyStopped int, err error) {
	total, stopped, alreadyStopped = d.stopAllGeneratorsInternal()
	return total, stopped, alreadyStopped, d.recomputeSystemFlows()
}

func (d *DevEnv) stopAllGeneratorsInternal() (total, stopped, alreadyStopped int) {
	d.generatorsLock.Lock()
	total = len(d.generators)
	var updates []*plain.Generator
	for _, gen := range d.generators {
		if !gen.IsRunning() {
			alreadyStopped++
			continue
		}
		gen.Stop(false)
		stopped++
		updates = append(updates, ToPlainGenerator(gen.GeneratorConfig))
	}
	d.generatorsLock.Unlock()

	if page := d.getPage(); page != nil {
		for _, g := range updates {
			page.UpdateGenerator(g.Name, g)
		}
	}
	return total, stopped, alreadyStopped
}

// Metric management

// AddMetric adds a new metric to the tracer and notifies the page.
func (d *DevEnv) AddMetric(spec *runtime.Metric) error {
	if d.metricTracer == nil {
		return fmt.Errorf("no active system: %w", runtime.ErrNoActiveSystem)
	}
	if err := d.metricTracer.AddMetric(spec); err != nil {
		return err
	}
	if page := d.getPage(); page != nil {
		page.UpdateMetric(spec.Name, ToPlainMetric(spec.MetricConfig))
	}
	return nil
}

// RemoveMetric removes a metric by ID and notifies the page.
func (d *DevEnv) RemoveMetric(id string) error {
	if d.metricTracer == nil {
		return fmt.Errorf("no active system: %w", runtime.ErrNoActiveSystem)
	}
	metric := d.metricTracer.GetMetricByID(id)
	d.metricTracer.RemoveMetric(id)
	if page := d.getPage(); page != nil && metric != nil {
		page.RemoveMetric(metric.Name)
	}
	return nil
}

// Parameter management

// GetParameters returns parameter values from the active system, keyed by dotted
// path. path names one parameter ("arch.server.pool.Size"), a component
// ("arch.server.pool", listing its parameters), or nothing (every component's
// parameters). A component reached by several paths is listed once, under its
// shortest path. Natives list the fields their wrapper can convert. A path that
// matches nothing wraps runtime.ErrPathNotFound, and no active system wraps
// runtime.ErrNoActiveSystem.
func (d *DevEnv) GetParameters(path string) (map[string]string, error) {
	if d.activeSystem == nil || d.activeSystem.Env == nil {
		return nil, runtime.ErrNoActiveSystem
	}
	out := map[string]string{}
	if path == "" {
		for ci, compPath := range d.activeSystem.ComponentPaths() {
			addComponentParams(out, ci, compPath)
		}
		return out, nil
	}
	if ci := d.activeSystem.FindComponent(path); ci != nil {
		addComponentParams(out, ci, path)
		return out, nil
	}
	if i := strings.LastIndex(path, "."); i > 0 {
		if ci := d.activeSystem.FindComponent(path[:i]); ci != nil {
			if v, ok := ci.Get(path[i+1:]); ok {
				out[path] = formatParamValue(v)
				return out, nil
			}
		}
	}
	return nil, fmt.Errorf("%w: %s", runtime.ErrPathNotFound, path)
}

func addComponentParams(out map[string]string, ci *runtime.ComponentInstance, compPath string) {
	var names []string
	if ci.IsNative {
		if lister, ok := ci.NativeInstance.(interface{ ParamNames() []string }); ok {
			names = lister.ParamNames()
		}
	} else {
		for _, f := range ci.Component.Fields {
			if f.Kind == ir.FieldParam {
				names = append(names, f.Name)
			}
		}
	}
	for _, name := range names {
		if v, ok := ci.Get(name); ok {
			out[compPath+"."+name] = formatParamValue(v)
		}
	}
}

// formatParamValue prints simple values the way `sdl set` takes them (20, 0.5,
// true), and anything else, such as a distribution, in Value's own format.
func formatParamValue(v value.Value) string {
	switch v.Type {
	case value.IntType, value.FloatType, value.BoolType, value.StrType:
		return fmt.Sprint(v.Value)
	}
	return v.String()
}

// SetParameter modifies a component parameter at runtime.
func (d *DevEnv) SetParameter(path string, val any) error {
	if d.activeSystem == nil || d.activeSystem.Env == nil {
		return fmt.Errorf("no active system: %w", runtime.ErrNoActiveSystem)
	}

	parts := strings.Split(path, ".")
	componentPath, paramName := strings.Join(parts[:len(parts)-1], "."), parts[len(parts)-1]
	componentInstance := d.activeSystem.FindComponent(componentPath)
	if componentInstance == nil {
		return fmt.Errorf("component '%s' not found", componentPath)
	}

	var newValue value.Value
	var err error
	switch v := val.(type) {
	case int:
		newValue, err = value.NewValue(value.IntType, int64(v))
	case int64:
		newValue, err = value.NewValue(value.IntType, v)
	case float64:
		newValue, err = value.NewValue(value.FloatType, v)
	case bool:
		newValue, err = value.NewValue(value.BoolType, v)
	case string:
		newValue, err = value.NewValue(value.StrType, v)
	default:
		err = fmt.Errorf("unsupported value type: %T", val)
	}
	if err != nil {
		return err
	}

	return componentInstance.Set(paramName, newValue)
}

// Diagram

// GetSystemDiagram builds and returns the current system topology.
func (d *DevEnv) GetSystemDiagram() (*SystemDiagram, error) {
	if d.activeSystem == nil {
		return nil, fmt.Errorf("no active system: %w", runtime.ErrNoActiveSystem)
	}
	d.flowLock.Lock()
	defer d.flowLock.Unlock()
	d.generatorsLock.RLock()
	defer d.generatorsLock.RUnlock()
	return BuildSystemDiagram(d.activeSystem, d.generators, d.currentFlowScope, d.flowRatesLocked())
}

// Flow analysis

// EvaluateFlows evaluates and applies flow rates using the given strategy,
// then notifies the page handler.
func (d *DevEnv) EvaluateFlows(strategy string) (*runtime.FlowAnalysisResult, error) {
	if d.activeSystem == nil {
		return nil, fmt.Errorf("no active system: %w", runtime.ErrNoActiveSystem)
	}

	// Build generator configs
	var generators []runtime.GeneratorConfigAPI
	d.generatorsLock.RLock()
	for _, gen := range d.generators {
		if gen.Enabled {
			generators = append(generators, runtime.GeneratorConfigAPI{
				ID:        gen.Name,
				Component: gen.Component,
				Method:    gen.Method,
				Rate:      float64(gen.Rate),
			})
		}
	}
	d.generatorsLock.RUnlock()

	d.flowLock.Lock()
	result, err := runtime.EvaluateFlowStrategy(strategy, d.activeSystem, generators)
	if err != nil {
		d.flowLock.Unlock()
		return nil, err
	}

	// Apply results
	d.currentFlowScope = runtime.NewFlowScope(d.activeSystem.Env)
	d.currentFlowRates = d.convertFlowResultToRateMap(result)
	d.currentFlowScope.ArrivalRates = d.currentFlowRates
	d.currentFlowStrategy = strategy

	// Populate FlowEdges
	if d.currentFlowScope.FlowEdges != nil {
		d.currentFlowScope.FlowEdges.Clear()
		for _, edge := range result.Flows.Edges {
			fromComp := d.activeSystem.FindComponent(edge.From.Component)
			toComp := d.activeSystem.FindComponent(edge.To.Component)
			if fromComp != nil && toComp != nil {
				d.currentFlowScope.FlowEdges.AddEdge(fromComp, edge.From.Method, toComp, edge.To.Method, edge.Rate)
			}
		}
	}

	// Apply arrival rates to components
	if err := d.currentFlowScope.ApplyToComponents(); err != nil {
		slog.Warn("Failed to apply some arrival rates", "error", err)
	}
	rates := d.flowRatesLocked()
	d.flowLock.Unlock()

	// Notify page
	if page := d.getPage(); page != nil {
		page.UpdateFlowRates(rates, strategy)
	}

	return result, nil
}

// Close stops all generators, clears metrics, and releases resources.
func (d *DevEnv) Close() error {
	d.stopAllGeneratorsInternal()
	if d.metricTracer != nil {
		d.metricTracer.Clear()
		d.metricTracer = nil
	}
	return nil
}

// GetGenerator returns a generator by name, or nil.
func (d *DevEnv) GetGenerator(name string) *runtime.Generator {
	d.generatorsLock.RLock()
	defer d.generatorsLock.RUnlock()
	return d.generators[name]
}

// GetFlowState returns the current flow rates and strategy.
func (d *DevEnv) GetFlowState() (map[string]float64, string) {
	d.flowLock.Lock()
	defer d.flowLock.Unlock()
	return d.flowRatesLocked(), d.currentFlowStrategy
}

// BatchSetParameters sets multiple parameters and re-evaluates flows.
func (d *DevEnv) BatchSetParameters(updates map[string]any) error {
	for path, value := range updates {
		if err := d.SetParameter(path, value); err != nil {
			return err
		}
	}
	d.recomputeSystemFlows()
	return nil
}

// ExecuteTrace runs a single simulated call through a component method
// and returns the full execution trace.
func (d *DevEnv) ExecuteTrace(componentName, methodName string) (*runtime.TraceData, error) {
	if d.activeSystem == nil {
		return nil, fmt.Errorf("no active system: %w", runtime.ErrNoActiveSystem)
	}

	compInst := d.activeSystem.FindComponent(componentName)
	if compInst == nil {
		return nil, fmt.Errorf("component '%s' not found", componentName)
	}

	if compInst.Component.Method(methodName) == nil {
		return nil, fmt.Errorf("method '%s' not found in component '%s'", methodName, componentName)
	}

	tracer := runtime.NewExecutionTracer()
	tracer.SetRuntime(d.runtime)

	eval := runtime.NewSimpleEval(d.activeSystem.File, tracer)
	env := d.activeSystem.Env.Push()
	var currTime core.Duration = 0

	if _, err := eval.Call(env, componentName, methodName, &currTime); err != nil {
		return nil, fmt.Errorf("trace %s.%s: %w", componentName, methodName, err)
	}

	return &runtime.TraceData{
		System:     d.activeSystem.GetSystemName(),
		EntryPoint: fmt.Sprintf("%s.%s", componentName, methodName),
		Events:     tracer.Events,
	}, nil
}

// TraceAllPaths performs breadth-first traversal to discover all possible
// execution paths from a component method.
func (d *DevEnv) TraceAllPaths(componentName, methodName string, maxDepth int32) (*runtime.AllPathsTraceData, error) {
	if d.activeSystem == nil {
		return nil, fmt.Errorf("no active system: %w", runtime.ErrNoActiveSystem)
	}

	compInst := d.activeSystem.FindComponent(componentName)
	if compInst == nil {
		return nil, fmt.Errorf("component '%s' not found", componentName)
	}

	if maxDepth <= 0 {
		maxDepth = 10
	}

	return runtime.TraceAllPaths(d.activeSystem, componentName, methodName, int(maxDepth))
}

// GetUtilization returns utilization info for all components in the active system.
func (d *DevEnv) GetUtilization() []*runtime.ComponentUtilization {
	if d.activeSystem == nil {
		return nil
	}
	return runtime.GetSystemUtilization(d.activeSystem)
}

// QueryMetrics queries metric data points from the tracer's store.
func (d *DevEnv) QueryMetrics(metricName string, opts runtime.QueryOptions) (runtime.QueryResult, error) {
	if d.metricTracer == nil {
		return runtime.QueryResult{}, fmt.Errorf("no metric tracer")
	}
	return d.metricTracer.QueryMetrics(context.Background(), metricName, opts)
}

// Internal helpers

func (d *DevEnv) createDeclaredGenerators() error {
	if d.activeSystem == nil {
		return nil
	}

	// Clear existing generators
	d.generatorsLock.Lock()
	d.generators = make(map[string]*runtime.Generator)
	d.generatorsLock.Unlock()

	for _, gen := range d.activeSystem.Generators {
		genInfo := &runtime.Generator{
			GeneratorConfig: &runtime.GeneratorConfig{
				Name:      gen.Name,
				Component: gen.Component,
				Method:    gen.Method,
				Rate:      gen.RPS(),
				Duration:  gen.Duration,
				// Enabled means running; Start() is a no-op on an enabled generator.
				Enabled: false,
			},
		}
		genInfo.ResolvedComponent = gen.ResolvedComponent
		genInfo.ResolvedMethod = gen.ResolvedMethod
		genInfo.System = d.activeSystem
		genInfo.SimCtx = d

		d.generatorsLock.Lock()
		d.generators[gen.Name] = genInfo
		d.generatorsLock.Unlock()
	}

	// Recompute flows if generators exist
	if len(d.activeSystem.Generators) > 0 {
		return d.recomputeSystemFlows()
	}
	return nil
}

func (d *DevEnv) createDeclaredMetrics() error {
	if d.activeSystem == nil || d.metricTracer == nil {
		return nil
	}
	for _, m := range d.activeSystem.Metrics {
		methods := m.Methods
		metricSpec := &runtime.Metric{
			MetricConfig: &runtime.MetricConfig{
				Name:              m.Name,
				Component:         m.Component,
				Methods:           methods,
				MetricType:        m.MetricType,
				Aggregation:       m.Aggregation,
				AggregationWindow: m.AggregationWindow,
				Enabled:           true,
			},
		}
		if err := d.metricTracer.AddMetric(metricSpec); err != nil {
			log.Printf("Warning: failed to create declared metric '%s': %v", m.Name, err)
		}
	}
	return nil
}

func (d *DevEnv) initializeFlowContexts() {
	if d.activeSystem == nil {
		return
	}
	d.flowLock.Lock()
	defer d.flowLock.Unlock()
	d.currentFlowScope = runtime.NewFlowScope(d.activeSystem.Env)
	d.currentFlowRates = runtime.NewRateMap()
}

// recomputeSystemFlows re-solves the flow rates from the running generators.
// It takes flowLock, then generatorsLock, so callers hold neither.
func (d *DevEnv) recomputeSystemFlows() error {
	if d.activeSystem == nil {
		return nil
	}
	d.flowLock.Lock()
	defer d.flowLock.Unlock()

	var generators []runtime.GeneratorConfigAPI
	d.generatorsLock.RLock()
	for _, gen := range d.generators {
		if gen.Enabled {
			generators = append(generators, runtime.GeneratorConfigAPI{
				ID:        gen.Name,
				Component: gen.Component,
				Method:    gen.Method,
				Rate:      float64(gen.Rate),
			})
		}
	}
	d.generatorsLock.RUnlock()

	strategy := d.currentFlowStrategy
	if strategy == "" {
		strategy = "runtime"
	}

	result, err := runtime.EvaluateFlowStrategy(strategy, d.activeSystem, generators)
	if err != nil {
		return err
	}

	d.currentFlowScope = runtime.NewFlowScope(d.activeSystem.Env)
	d.currentFlowRates = d.convertFlowResultToRateMap(result)
	d.currentFlowScope.ArrivalRates = d.currentFlowRates

	if d.currentFlowScope.FlowEdges != nil {
		d.currentFlowScope.FlowEdges.Clear()
		for _, edge := range result.Flows.Edges {
			fromComp := d.activeSystem.FindComponent(edge.From.Component)
			toComp := d.activeSystem.FindComponent(edge.To.Component)
			if fromComp != nil && toComp != nil {
				d.currentFlowScope.FlowEdges.AddEdge(fromComp, edge.From.Method, toComp, edge.To.Method, edge.Rate)
			}
		}
	}

	if err := d.currentFlowScope.ApplyToComponents(); err != nil {
		slog.Warn("Failed to apply some arrival rates", "error", err)
	}

	return nil
}

// flowRatesLocked returns the current flow rates by name; the caller holds
// flowLock.
func (d *DevEnv) flowRatesLocked() map[string]float64 {
	if d.currentFlowRates == nil {
		return make(map[string]float64)
	}
	return d.rateMapToStringMap(d.currentFlowRates)
}

func (d *DevEnv) rateMapToStringMap(rateMap runtime.RateMap) map[string]float64 {
	result := make(map[string]float64)

	instanceToName := d.activeSystem.ComponentPaths()

	for component, methods := range rateMap {
		if component != nil {
			componentName := component.ID()
			if name, found := instanceToName[component]; found {
				componentName = name
			}
			for method, rate := range methods {
				key := fmt.Sprintf("%s.%s", componentName, method)
				result[key] = rate
			}
		}
	}

	return result
}

func (d *DevEnv) convertFlowResultToRateMap(result *runtime.FlowAnalysisResult) runtime.RateMap {
	rateMap := runtime.NewRateMap()

	for compMethod, rate := range result.Flows.ComponentRates {
		// Keys are "<component path>.<method>", e.g. "arch.database.FindNearestDriver"
		parts := strings.Split(compMethod, ".")
		if len(parts) >= 2 {
			componentName := strings.Join(parts[:len(parts)-1], ".")
			methodName := parts[len(parts)-1]
			compInst := d.activeSystem.FindComponent(componentName)
			if compInst != nil {
				rateMap.SetRate(compInst, methodName, rate)
			}
		}
	}

	for compMethod, rate := range d.manualRateOverrides {
		parts := strings.Split(compMethod, ".")
		if len(parts) >= 2 {
			componentName := strings.Join(parts[:len(parts)-1], ".")
			methodName := parts[len(parts)-1]
			compInst := d.activeSystem.FindComponent(componentName)
			if compInst != nil {
				rateMap.SetRate(compInst, methodName, rate)
			}
		}
	}

	return rateMap
}
