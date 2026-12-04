package runtime

import (
	"log/slog"
	"strings"

	"github.com/panyam/sdl/lib/ir"
)

// GeneratorEntryPointRuntime represents an entry point with runtime component instance
type GeneratorEntryPointRuntime struct {
	Component   *ComponentInstance // Component instance
	Method      string             // Method name
	Rate        float64            // requests per second
	GeneratorID string             // generator identifier
}

// FlowEvalRuntime computes outbound traffic rates from a given component instance and method
// Returns RateMap of downstream component instances and their methods with rates
func FlowEvalRuntime(component *ComponentInstance, method string, inputRate float64, scope *FlowScope) RateMap {
	if component == nil || method == "" || scope == nil {
		return NewRateMap()
	}

	outflows := NewRateMap()

	// Check for cycles using component instance
	if scope.IsInCallStack(component) {
		Warn("FlowEvalRuntime: Cycle detected for %s.%s, breaking recursion", component.ID(), method)
		return outflows
	}

	// Prevent infinite recursion
	if len(scope.CallStack) >= 20 {
		Debug("FlowEvalRuntime: Maximum call depth reached, stopping recursion")
		return outflows
	}

	// For native components, use GetFlowPattern directly
	if component.IsNative {
		pattern := component.GetFlowPattern(method, inputRate)
		// TODO: Convert pattern.Outflows (string-based) to ComponentInstance refs
		// For now, we'll need a resolver in scope to handle this
		for target, rate := range pattern.Outflows {
			targetComp, targetMethod := scope.ResolveTarget(target)
			if targetComp != nil {
				outflows.AddFlow(targetComp, targetMethod, rate)
				// Debug("FlowEvalRuntime: Native component %s.%s flows to %s.%s (%.2f RPS)", component.ID(), method, targetComp.ID(), targetMethod, rate)
			} else {
				Debug("FlowEvalRuntime: Failed to resolve target '%s' from %s.%s",
					target, component.ID(), method)
			}
		}
		return outflows
	}

	// For SDL components, get the method
	m := component.Component.Method(method)
	if m == nil {
		Debug("FlowEvalRuntime: Method %s.%s not found", component.ID(), method)
		return outflows
	}

	// Push new scope for this method evaluation
	newScope := scope.Push(component, m)

	// Clear variable outcomes for this method analysis
	newScope.VariableOutcomes = make(map[string]float64)

	// Analyze method body for call patterns
	if m.Body != nil {
		analyzeStatementsRuntime(m.Body.Stmts, inputRate, newScope, outflows)
	}

	return outflows
}

// The analysis below counts a call only where it is the whole of an
// expression statement, a let's value, an assignment's value or a returned
// value. A call inside a condition or an argument is not counted.

// analyzeStatementsRuntime processes a list of statements with runtime flow analysis
func analyzeStatementsRuntime(statements []ir.Stmt, inputRate float64, scope *FlowScope, outflows RateMap) {
	for _, stmt := range statements {
		analyzeStatementRuntime(stmt, inputRate, scope, outflows)
	}
}

// analyzeStatementRuntime processes a single statement with runtime flow analysis
func analyzeStatementRuntime(stmt ir.Stmt, inputRate float64, scope *FlowScope, outflows RateMap) {
	switch s := stmt.(type) {
	case *ir.ExprStmt:
		if call, ok := s.X.(*ir.Call); ok {
			analyzeCallExprRuntime(call, inputRate, scope, outflows)
		}
	case *ir.If:
		analyzeIfStatementRuntime(s, inputRate, scope, outflows)
	case *ir.Assign:
		if call, ok := s.Value.(*ir.Call); ok {
			analyzeCallExprRuntime(call, inputRate, scope, outflows)
		}
	case *ir.Return:
		if call, ok := s.Value.(*ir.Call); ok {
			analyzeCallExprRuntime(call, inputRate, scope, outflows)
		}
	case *ir.For:
		// For now, assume the loop body executes once per input
		// TODO: Implement proper loop analysis based on loop bounds
		if s.Body != nil {
			analyzeStatementRuntime(s.Body, inputRate, scope, outflows)
		}
	case *ir.Block:
		analyzeStatementsRuntime(s.Stmts, inputRate, scope, outflows)
	case *ir.Let:
		analyzeLetStatementRuntime(s, inputRate, scope, outflows)
	default:
		// Other statement types don't generate flows
		Debug("analyzeStatementRuntime: Unhandled statement type: %T", stmt)
	}
}

// analyzeCallExprRuntime processes a call expression and adds it to outflows
func analyzeCallExprRuntime(call *ir.Call, inputRate float64, scope *FlowScope, outflows RateMap) {
	// Extract the target component and method from the call
	targetComp, targetMethod := extractCallTargetRuntime(call, scope)

	// Handle native method calls
	if targetComp == nil && targetMethod != "" {
		// This might be a native method
		delay := analyzeNativeMethodCall(targetMethod, call, inputRate, scope, outflows)
		// TODO: Track cumulative delay for the method
		_ = delay
		return
	}

	// Handle regular component method calls
	if targetComp != nil && targetMethod != "" {
		outflows.AddFlow(targetComp, targetMethod, inputRate)

		// Record the flow edge if we have a current component context
		if scope.CurrentComponent != nil && scope.CurrentMethod != nil && scope.FlowEdges != nil {
			scope.FlowEdges.AddEdge(
				scope.CurrentComponent,
				scope.CurrentMethod.Name,
				targetComp,
				targetMethod,
				inputRate,
			)
		}
	}
}

// extractCallTargetRuntime extracts the target component instance and method
// from a call. A call with no receiver, or on the implicit self (a bare
// `Foo()`), goes to a registered native function of that name if there is
// one, else to the current component. A call through fields, such as
// `self.db.Insert()` or `db.Insert()`, goes to the instance the first field
// holds. A call written `self.Foo()` isn't followed.
func extractCallTargetRuntime(call *ir.Call, scope *FlowScope) (*ComponentInstance, string) {
	if call == nil {
		return nil, ""
	}
	methodName := call.Method.Name
	if i := strings.LastIndex(methodName, "."); i >= 0 {
		methodName = methodName[i+1:]
	}

	if self, ok := call.Recv.(*ir.SelfRef); call.Recv == nil || (ok && self.Implicit) {
		if GetFlowNativeMethodInfo(methodName) != nil {
			return nil, methodName
		}
		return scope.CurrentComponent, methodName
	}

	componentPath := receiverPath(call.Recv)
	if len(componentPath) == 0 {
		return nil, ""
	}
	return resolveComponentPath(componentPath, scope), methodName
}

// receiverPath names the fields a call's receiver reads, from the outermost:
// `self.cache.inner` gives [cache inner]. A local at the root is named too.
func receiverPath(e ir.Expr) []string {
	switch r := e.(type) {
	case *ir.FieldRef:
		return append(receiverPath(r.Recv), r.Name)
	case *ir.LocalRef:
		return []string{r.Local.Name}
	}
	return nil
}
// resolveComponentPath resolves a component path to an actual ComponentInstance
func resolveComponentPath(path []string, scope *FlowScope) *ComponentInstance {
	if len(path) == 0 || scope.CurrentComponent == nil {
		return nil
	}

	// Look up the first element in the path
	depName := path[0]

	// First, try to find the dependency in the current component instance
	if scope.CurrentComponent != nil {
		depValue, exists := scope.CurrentComponent.Get(depName)
		if exists && !depValue.IsNil() {
			if depValue.Value != nil {
				compInst, ok := depValue.Value.(*ComponentInstance)
				if ok {
					// Debug("resolveComponentPath: Found dependency '%s' in component instance", depName)
					// TODO: Handle nested paths (e.g., cache.inner) if needed
					if len(path) > 1 {
						Debug("resolveComponentPath: Nested paths not yet implemented: %v", path)
					}
					return compInst
				}
			}
		}
	}

	// If not found in component, try the system environment
	depValue, exists := scope.SysEnv.Get(depName)
	if !exists {
		Debug("resolveComponentPath: Dependency '%s' not found in component or system scope", depName)
		return nil
	}

	// Extract the ComponentInstance from the Value
	if depValue.Value == nil {
		return nil
	}

	compInst, ok := depValue.Value.(*ComponentInstance)
	if !ok {
		slog.Warn("resolveComponentPath: Value for '%s' is not a ComponentInstance", "dep", depName)
		return nil
	}

	// TODO: Handle nested paths (e.g., cache.inner) if needed
	if len(path) > 1 {
		Debug("resolveComponentPath: Nested paths not yet implemented: %v", path)
	}

	return compInst
}

// analyzeIfStatementRuntime handles conditional flows with runtime analysis
func analyzeIfStatementRuntime(stmt *ir.If, inputRate float64, scope *FlowScope, outflows RateMap) {
	conditionProb := evaluateConditionProbabilityRuntime(stmt.Cond, scope)

	if stmt.Then != nil {
		Debug("analyzeIfStatementRuntime: Then branch with rate %.2f (%.2f * %.2f)", inputRate*conditionProb, inputRate, conditionProb)
		analyzeStatementRuntime(stmt.Then, inputRate*conditionProb, scope, outflows)
	}
	if stmt.Else != nil {
		Debug("analyzeIfStatementRuntime: Else branch with rate %.2f (%.2f * %.2f)", inputRate*(1.0-conditionProb), inputRate, 1.0-conditionProb)
		analyzeStatementRuntime(stmt.Else, inputRate*(1.0-conditionProb), scope, outflows)
	}
}

// evaluateConditionProbabilityRuntime gives a condition that is a bare name,
// a local or a field of self, the success rate tracked for that name, and
// any other condition 0.5.
func evaluateConditionProbabilityRuntime(condition ir.Expr, scope *FlowScope) float64 {
	var varName string
	switch c := condition.(type) {
	case *ir.LocalRef:
		varName = c.Local.Name
	case *ir.FieldRef:
		if self, ok := c.Recv.(*ir.SelfRef); ok && self.Implicit {
			varName = c.Name
		}
	}
	if varName != "" {
		if outcome, exists := scope.VariableOutcomes[varName]; exists {
			return outcome
		}
	}
	// Default to 50% probability for unknown conditions
	return 0.5
}

// analyzeLetStatementRuntime counts a let whose value is a call, and tracks
// the called method's success rate under the first variable's name.
func analyzeLetStatementRuntime(stmt *ir.Let, inputRate float64, scope *FlowScope, outflows RateMap) {
	call, ok := stmt.Value.(*ir.Call)
	if !ok {
		return
	}
	analyzeCallExprRuntime(call, inputRate, scope, outflows)

	if len(stmt.Locals) > 0 && stmt.Locals[0].Name != "" {
		targetComp, targetMethod := extractCallTargetRuntime(call, scope)
		if targetComp != nil && targetMethod != "" {
			successRate := getMethodSuccessRateRuntime(targetComp, targetMethod, scope)
			scope.TrackVariableOutcome(stmt.Locals[0].Name, successRate)
			Debug("analyzeLetStatementRuntime: Variable '%s' assigned from %s.%s with success rate %.2f", stmt.Locals[0].Name, targetComp.ID(), targetMethod, successRate)
		}
	}
}

// getMethodSuccessRateRuntime returns the success rate for a component method
func getMethodSuccessRateRuntime(component *ComponentInstance, method string, scope *FlowScope) float64 {
	// Check if we have a tracked success rate from the flow analysis
	if rate := scope.SuccessRates.GetRate(component, method); rate > 0 {
		return rate
	}

	// For native components, get it from GetFlowPattern
	if component.IsNative {
		pattern := component.GetFlowPattern(method, 1.0)
		return pattern.SuccessRate
	}

	// Default to 100% success rate
	return 1.0
}

// SolveSystemFlowsRuntime performs flow analysis using runtime component instances
// This implements a two-phase approach:
// 1. Flow propagation through the component graph
// 2. Iterative back-pressure adjustment until convergence
func SolveSystemFlowsRuntime(generators []GeneratorEntryPointRuntime, scope *FlowScope) RateMap {
	if scope == nil {
		// Debug("SolveSystemFlowsRuntime: scope is nil")
		return NewRateMap()
	}

	// Initialize arrival rates with entry points
	for _, gen := range generators {
		if gen.Component != nil && gen.Method != "" {
			scope.ArrivalRates.SetRate(gen.Component, gen.Method, gen.Rate)
		}
	}

	// Debug("SolveSystemFlowsRuntime: Starting fixed-point iteration with %d entry points", len(generators))

	// Configuration for convergence
	maxIterations := 30
	convergenceThreshold := 0.01 // Match string-based convergence threshold
	dampingFactor := 0.3

	// Iterate until convergence
	for iteration := 0; iteration < maxIterations; iteration++ {
		// Save old rates for convergence check
		oldRates := scope.ArrivalRates.Copy()

		// Phase 1: Recompute outgoing flows for each component
		newRates := NewRateMap()

		// Start with entry points
		for _, gen := range generators {
			if gen.Component != nil && gen.Method != "" {
				newRates.SetRate(gen.Component, gen.Method, gen.Rate)
			}
		}

		// Create a fresh scope for this iteration to avoid state pollution
		// This ensures variable outcomes and other state don't persist between iterations
		iterScope := NewFlowScope(scope.SysEnv)
		iterScope.ArrivalRates = scope.ArrivalRates.Copy()
		iterScope.SuccessRates = NewRateMap() // Fresh success rates for this iteration
		
		// Clear flow edges at the start of each iteration to prevent accumulation
		// We'll keep the final iteration's edges for visualization
		if scope.FlowEdges != nil {
			scope.FlowEdges.Clear()
		}
		iterScope.FlowEdges = scope.FlowEdges   // Share flow edges for visualization

		// Propagate flows through the system
		for component, methods := range iterScope.ArrivalRates {
			for method, inRate := range methods {
				if inRate > 1e-9 { // Only process non-trivial rates
					Debug("SolveSystemFlowsRuntime: Processing %s.%s with rate %.2f", component.ID(), method, inRate)
					// Get outflows from this component.method
					outflows := FlowEvalRuntime(component, method, inRate, iterScope)

					// Add outflows to the new rates
					for targetComp, targetMethods := range outflows {
						for targetMethod, outRate := range targetMethods {
							Debug("SolveSystemFlowsRuntime:   -> %s.%s: %.2f", targetComp.ID(), targetMethod, outRate)
							newRates.AddFlow(targetComp, targetMethod, outRate)
						}
					}
				}
			}
		}

		// Phase 2: Update success rates based on new arrival rates
		updateSuccessRatesRuntime(newRates, iterScope)

		// Check convergence (all rates changed by < threshold)
		maxChange := computeMaxChange(oldRates, newRates)

		// Debug("SolveSystemFlowsRuntime: Iteration %d, max change: %.6f", iteration, maxChange)

		if maxChange < convergenceThreshold {
			// Debug("SolveSystemFlowsRuntime: Converged after %d iterations", iteration+1)
			scope.ArrivalRates = newRates
			return newRates
		}

		// Apply damping to prevent oscillation
		scope.ArrivalRates = applyDamping(oldRates, newRates, dampingFactor)
	}

	Debug("SolveSystemFlowsRuntime: Did not converge after %d iterations", maxIterations)
	return scope.ArrivalRates
}

// computeMaxChange calculates the maximum rate change between old and new rates
func computeMaxChange(oldRates, newRates RateMap) float64 {
	maxChange := 0.0

	// Check all components in both maps
	allComponents := make(map[*ComponentInstance]bool)
	for comp := range oldRates {
		allComponents[comp] = true
	}
	for comp := range newRates {
		allComponents[comp] = true
	}

	// Compare rates for each component and method
	for comp := range allComponents {
		// Get all methods for this component
		allMethods := make(map[string]bool)
		if oldRates[comp] != nil {
			for method := range oldRates[comp] {
				allMethods[method] = true
			}
		}
		if newRates[comp] != nil {
			for method := range newRates[comp] {
				allMethods[method] = true
			}
		}

		// Compare rates for each method
		for method := range allMethods {
			oldRate := oldRates.GetRate(comp, method)
			newRate := newRates.GetRate(comp, method)
			change := abs(newRate - oldRate)
			if change > maxChange {
				maxChange = change
			}
		}
	}

	return maxChange
}

// applyDamping applies damping factor to prevent oscillation
func applyDamping(oldRates, newRates RateMap, dampingFactor float64) RateMap {
	dampedRates := NewRateMap()

	// Get all components from both maps
	allComponents := make(map[*ComponentInstance]bool)
	for comp := range oldRates {
		allComponents[comp] = true
	}
	for comp := range newRates {
		allComponents[comp] = true
	}

	// Apply damping formula: dampedRate = oldRate + dampingFactor * (newRate - oldRate)
	for comp := range allComponents {
		// Get all methods for this component
		allMethods := make(map[string]bool)
		if oldRates[comp] != nil {
			for method := range oldRates[comp] {
				allMethods[method] = true
			}
		}
		if newRates[comp] != nil {
			for method := range newRates[comp] {
				allMethods[method] = true
			}
		}

		// Apply damping to each method
		for method := range allMethods {
			oldRate := oldRates.GetRate(comp, method)
			newRate := newRates.GetRate(comp, method)
			dampedRate := oldRate + dampingFactor*(newRate-oldRate)
			if dampedRate > 1e-9 { // Only store non-trivial rates
				dampedRates.SetRate(comp, method, dampedRate)
			}
		}
	}

	return dampedRates
}

// updateSuccessRatesRuntime updates success rates based on current arrival rates (back-pressure modeling)
func updateSuccessRatesRuntime(arrivalRates RateMap, scope *FlowScope) {
	for component, methods := range arrivalRates {
		for method, arrivalRate := range methods {
			// For native components, get success rate from GetFlowPattern
			if component.IsNative {
				pattern := component.GetFlowPattern(method, arrivalRate)
				scope.SuccessRates.SetRate(component, method, pattern.SuccessRate)
				continue
			}

			// For SDL components, use a simple back-pressure model
			// This is a placeholder - could be enhanced with specific component analysis
			successRate := 1.0

			// Simple back-pressure model: success rate degrades with high arrival rates
			// In a real system, this would consider component-specific capacity limits
			if arrivalRate > 100.0 { // Arbitrary threshold for demonstration
				// Success rate degrades as load increases
				utilization := arrivalRate / 100.0
				successRate = max(0.1, 1.0-utilization*0.5)
			}

			scope.SuccessRates.SetRate(component, method, successRate)
		}
	}
}

// Helper functions
func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
