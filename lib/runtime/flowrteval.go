package runtime

import (
	"log/slog"
	"math"
	"strings"

	"github.com/panyam/sdl/lib/components"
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
	newScope.VariableOutcomes = make(map[string]expectation)

	// Analyze method body for call patterns
	if m.Body != nil {
		analyzeStatementsRuntime(m.Body.Stmts, inputRate, newScope, outflows)
	}

	return outflows
}

// The analysis below counts a call only where it is the whole of an
// expression statement, a let's value, an assignment's value or a returned
// value, or inside a go body in one of those places. A call inside a
// condition or an argument is not counted.
//
// Each analyze function returns the chance that the statement returns from
// the method, so the statements after it see only the rate that gets past
// it, and a loop can count how many tries run before one returns.

// analyzeStatementsRuntime runs each statement at the rate left after the
// ones before it returned, scaled by any RateScaler call before it.
func analyzeStatementsRuntime(statements []ir.Stmt, inputRate float64, scope *FlowScope, outflows RateMap) float64 {
	returned := 0.0
	for _, stmt := range statements {
		rate := inputRate * (1 - returned)
		r := analyzeStatementRuntime(stmt, rate, scope, outflows)
		returned += (1 - returned) * r
		inputRate *= rateScale(stmt, rate, scope)
	}
	return returned
}

// rateScale is the factor a statement applies to the rate of the statements
// after it: a native RateScaler's, when the statement is a call to one on its
// own or as a let's value, and 1 otherwise.
func rateScale(stmt ir.Stmt, rate float64, scope *FlowScope) float64 {
	var call *ir.Call
	switch s := stmt.(type) {
	case *ir.ExprStmt:
		call, _ = s.X.(*ir.Call)
	case *ir.Let:
		call, _ = s.Value.(*ir.Call)
	}
	if call == nil || rate <= 0 {
		return 1
	}
	comp, method := extractCallTargetRuntime(call, scope)
	if comp == nil || !comp.IsNative {
		return 1
	}
	scaler, ok := comp.NativeInstance.(components.RateScaler)
	if !ok {
		return 1
	}
	return scaler.RateScale(method, rate)
}

// analyzeStatementRuntime processes a single statement with runtime flow analysis
func analyzeStatementRuntime(stmt ir.Stmt, inputRate float64, scope *FlowScope, outflows RateMap) float64 {
	switch s := stmt.(type) {
	case *ir.ExprStmt:
		analyzeValueRuntime(s.X, inputRate, scope, outflows)
	case *ir.If:
		return analyzeIfStatementRuntime(s, inputRate, scope, outflows)
	case *ir.Assign:
		analyzeValueRuntime(s.Value, inputRate, scope, outflows)
		if target, ok := s.Target.(*ir.LocalRef); ok {
			trackLocal(target.Local, s.Value, scope)
		}
	case *ir.Return:
		analyzeValueRuntime(s.Value, inputRate, scope, outflows)
		return 1
	case *ir.For:
		return analyzeForStatementRuntime(s, inputRate, scope, outflows)
	case *ir.Block:
		return analyzeStatementsRuntime(s.Stmts, inputRate, scope, outflows)
	case *ir.Let:
		analyzeLetStatementRuntime(s, inputRate, scope, outflows)
	default:
		// Other statement types don't generate flows
		Debug("analyzeStatementRuntime: Unhandled statement type: %T", stmt)
	}
	return 0
}

// analyzeValueRuntime counts the calls in an expression, wherever they sit in
// it: a call's receiver and arguments run before the call. The right side of
// && runs only when the left is true, and of || only when it is false, so it
// gets the rate times that chance, or half the rate when the chance is
// unknown. A go body runs its count's expected number of times, and a return
// inside it ends only the go (#231).
func analyzeValueRuntime(e ir.Expr, inputRate float64, scope *FlowScope, outflows RateMap) {
	switch x := e.(type) {
	case *ir.Call:
		analyzeValueRuntime(x.Recv, inputRate, scope, outflows)
		for _, arg := range x.Args {
			analyzeValueRuntime(arg, inputRate, scope, outflows)
		}
		analyzeCallExprRuntime(x, inputRate, scope, outflows)
	case *ir.Binary:
		analyzeValueRuntime(x.Left, inputRate, scope, outflows)
		right := inputRate
		if x.Op == "&&" || x.Op == "||" {
			p, _ := conditionProbability(x.Left, scope)
			if x.Op == "||" {
				p = 1 - p
			}
			right *= p
		}
		analyzeValueRuntime(x.Right, right, scope, outflows)
	case *ir.Unary:
		analyzeValueRuntime(x.X, inputRate, scope, outflows)
	case *ir.Sample:
		analyzeValueRuntime(x.From, inputRate, scope, outflows)
	case *ir.Tuple:
		for _, el := range x.Elems {
			analyzeValueRuntime(el, inputRate, scope, outflows)
		}
	case *ir.Index:
		analyzeValueRuntime(x.Recv, inputRate, scope, outflows)
		analyzeValueRuntime(x.Key, inputRate, scope, outflows)
	case *ir.Wait:
		for _, f := range x.Futures {
			analyzeValueRuntime(f, inputRate, scope, outflows)
		}
		for _, a := range x.Args {
			analyzeValueRuntime(a.Value, inputRate, scope, outflows)
		}
	case *ir.Go:
		count := 1.0
		if x.Var != nil {
			bindItem(x.Var, x.Loop.(*ir.Len).X, scope)
		}
		if x.Loop != nil {
			n, ok := expect(x.Loop, scope)
			if !ok {
				Debug("analyzeValueRuntime: go count %T has no expected value, counting 1", x.Loop)
				n.Mean = 1
			}
			count = n.Mean
		}
		switch body := x.Body.(type) {
		case ir.Stmt:
			analyzeStatementRuntime(body, inputRate*count, scope, outflows)
		case ir.Expr:
			analyzeValueRuntime(body, inputRate*count, scope, outflows)
		}
	}
}

// analyzeForStatementRuntime runs the body at the rate times its expected
// number of iterations. With p the chance one iteration returns, `for n`
// runs 1 + (1-p) + ... + (1-p)^(n-1) times, which is n when nothing returns.
// A loop on a Bool runs while it is true; with q its chance of being true
// on each check, it runs q / (1 - q(1-p)) times, at most 100. The loop
// returns with chance p times its iterations.
func analyzeForStatementRuntime(stmt *ir.For, inputRate float64, scope *FlowScope, outflows RateMap) float64 {
	if stmt.Body == nil {
		return 0
	}
	cond, ok := expect(stmt.Cond, scope)
	if !ok {
		Debug("analyzeForStatementRuntime: loop condition %T has no expected value, counting 1", stmt.Cond)
		cond = expectation{Mean: 1}
	}
	if stmt.Var != nil {
		bindItem(stmt.Var, stmt.Cond.(*ir.Len).X, scope)
	}
	// One pass at rate 1 measures p without counting any calls. It may
	// narrow sampled locals, so the counting pass starts from the same
	// distributions.
	before := scope.snapshotSampled()
	p := analyzeStatementRuntime(stmt.Body, 0, scope, NewRateMap())
	scope.Sampled = before

	var iterations float64
	if cond.Bool {
		q := cond.Mean
		if denom := 1 - q*(1-p); denom > 0 {
			iterations = q / denom
		}
		if iterations > maxExpectedIterations || (q >= 1 && p <= 0) {
			iterations = maxExpectedIterations
		}
	} else if p <= 0 {
		iterations = cond.Mean
	} else {
		iterations = (1 - math.Pow(1-p, cond.Mean)) / p
	}
	analyzeStatementRuntime(stmt.Body, inputRate*iterations, scope, outflows)
	return p * iterations
}

// analyzeCallExprRuntime processes a call expression and adds it to outflows
func analyzeCallExprRuntime(call *ir.Call, inputRate float64, scope *FlowScope, outflows RateMap) {
	if inputRate <= 0 {
		return
	}
	// A receiver that may be one of several components charges each its
	// share.
	if d := receiverChoices(call.Recv, scope); len(d) > 0 {
		_, method := extractCallTargetRuntime(call, scope)
		for _, c := range d {
			chargeCall(c.Inst, method, inputRate*c.P*callScale(scope.CurrentComponent, c.Inst), scope, outflows)
		}
		return
	}
	// Extract the target component and method from the call
	targetComp, targetMethod := extractCallTargetRuntime(call, scope)
	inputRate *= callScale(scope.CurrentComponent, targetComp)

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
		chargeCall(targetComp, targetMethod, inputRate, scope, outflows)
	}
}

// extractCallTargetRuntime extracts the target component instance and method
// from a call. A call with no receiver, or on the implicit self (a bare
// `Foo()`), goes to a registered native function of that name if there is
// one, else to the current component. A call through fields, such as
// `self.db.Insert()` or `db.Insert()`, goes to the instance the first field
// holds.
func extractCallTargetRuntime(call *ir.Call, scope *FlowScope) (*ComponentInstance, string) {
	if call == nil {
		return nil, ""
	}
	methodName := call.Method.Name
	if i := strings.LastIndex(methodName, "."); i >= 0 {
		methodName = methodName[i+1:]
	}

	if self, ok := call.Recv.(*ir.SelfRef); call.Recv == nil || ok {
		if ok && !self.Implicit {
			return scope.CurrentComponent, methodName
		}
		if GetFlowNativeMethodInfo(methodName) != nil {
			return nil, methodName
		}
		return scope.CurrentComponent, methodName
	}

	if d := receiverChoices(call.Recv, scope); len(d) > 0 {
		return mostLikely(d).Inst, methodName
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
				compInst, ok := instanceOK(depValue)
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

	compInst, ok := instanceOK(depValue)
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

// analyzeIfStatementRuntime counts the calls in the condition at the full
// rate, splits the rate between the branches by the condition's chance of
// being true, and returns the chance a branch returns.
// A condition with no known chance, such as a comparison of a call's
// result, splits 50/50 and counts as never returning, so a guard such as
// `if status == Error { return }` doesn't halve the rate after it.
func analyzeIfStatementRuntime(stmt *ir.If, inputRate float64, scope *FlowScope, outflows RateMap) float64 {
	analyzeValueRuntime(stmt.Cond, inputRate, scope, outflows)
	conditionProb, known := conditionProbability(stmt.Cond, scope)
	// A test of a sampled local narrows it: each branch sees only the
	// values that lead there, and the statements after the if see the
	// values whose branch can fall through, weighted by how often it does.
	test, narrows := asKeyTest(stmt.Cond, scope)
	var yes, no sampled
	if narrows {
		yes, no = test.split(scope)
	}
	returned := 0.0
	thenRet, elseRet := 0.0, 0.0
	if stmt.Then != nil {
		Debug("analyzeIfStatementRuntime: Then branch with rate %.2f (%.2f * %.2f)", inputRate*conditionProb, inputRate, conditionProb)
		if narrows {
			scope.setSampled(test.local, yes.normalized())
		}
		thenRet = analyzeStatementRuntime(stmt.Then, inputRate*conditionProb, scope, outflows)
		returned += conditionProb * thenRet
	}
	if stmt.Else != nil {
		Debug("analyzeIfStatementRuntime: Else branch with rate %.2f (%.2f * %.2f)", inputRate*(1.0-conditionProb), inputRate, 1.0-conditionProb)
		if narrows {
			scope.setSampled(test.local, no.normalized())
		}
		elseRet = analyzeStatementRuntime(stmt.Else, inputRate*(1.0-conditionProb), scope, outflows)
		returned += (1 - conditionProb) * elseRet
	}
	if narrows {
		after := append(yes.scaled(1-thenRet), no.scaled(1-elseRet)...).normalized()
		if after == nil {
			after = append(yes, no...)
		}
		scope.setSampled(test.local, after)
	}
	if !known {
		return 0
	}
	return returned
}

// conditionProbability gives a condition its chance of being true from its
// expectation: a local's tracked outcome, a Bool call's success rate, a
// sampled dist's weights, or a param's value. Any other condition gets 0.5
// and reports false.
func conditionProbability(condition ir.Expr, scope *FlowScope) (float64, bool) {
	if e, ok := expect(condition, scope); ok && e.Bool {
		return e.Mean, true
	}
	return 0.5, false
}

// analyzeLetStatementRuntime counts the calls in a let's value and tracks
// the first local's expectation.
func analyzeLetStatementRuntime(stmt *ir.Let, inputRate float64, scope *FlowScope, outflows RateMap) {
	analyzeValueRuntime(stmt.Value, inputRate, scope, outflows)
	if len(stmt.Locals) > 0 && stmt.Locals[0].Name != "" {
		trackLocal(stmt.Locals[0], stmt.Value, scope)
	}
}

// trackLocal records what a local holds: a call's success rate, or the
// expectation of any other value, such as a sampled dist.
func trackLocal(local *ir.Local, value ir.Expr, scope *FlowScope) {
	trackSampled(local, value, scope)
	if call, ok := value.(*ir.Call); ok {
		targetComp, targetMethod := extractCallTargetRuntime(call, scope)
		if targetComp != nil && targetMethod != "" {
			successRate := getMethodSuccessRateRuntime(targetComp, targetMethod, scope)
			scope.TrackVariableOutcome(local.Name, successRate)
			Debug("trackLocal: Variable '%s' assigned from %s.%s with success rate %.2f", local.Name, targetComp.ID(), targetMethod, successRate)
		}
		return
	}
	if e, ok := expect(value, scope); ok {
		scope.VariableOutcomes[local.Name] = e
	} else {
		delete(scope.VariableOutcomes, local.Name)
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
			scope.ArrivalRates.SetRate(gen.Component, gen.Method, gen.Rate*callScale(nil, gen.Component))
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
				newRates.SetRate(gen.Component, gen.Method, gen.Rate*callScale(nil, gen.Component))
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

// flowList returns the List of components e reads, such as self.disks, or
// nil when e reads something else.
func flowList(e ir.Expr, scope *FlowScope) *ComponentList {
	if _, isLocal := e.(*ir.LocalRef); isLocal || scope.CurrentComponent == nil {
		return nil
	}
	path := receiverPath(e)
	cur := scope.CurrentComponent
	for i, name := range path {
		v, ok := cur.Get(name)
		if !ok {
			return nil
		}
		if i == len(path)-1 {
			return componentListOf(v)
		}
		if cur = instanceIn(v); cur == nil {
			return nil
		}
	}
	return nil
}

// bindItem binds local v to the stored item of the list xs, as `for v in xs`
// and `gobatch v in xs` do.
func bindItem(v *ir.Local, xs ir.Expr, scope *FlowScope) {
	if l := flowList(xs, scope); l != nil {
		scope.setSampled(v.Name, sampled{{V: l.Item.self, Inst: l.Item, P: 1}})
	}
}

// chargeCall adds rate to target.method, and records the edge from the
// current method.
func chargeCall(target *ComponentInstance, method string, rate float64, scope *FlowScope, outflows RateMap) {
	outflows.AddFlow(target, method, rate)
	if scope.CurrentComponent != nil && scope.CurrentMethod != nil && scope.FlowEdges != nil {
		scope.FlowEdges.AddEdge(scope.CurrentComponent, scope.CurrentMethod.Name, target, method, rate)
	}
}

// mostLikely is d's choice with the highest chance. A call's success rate
// and a RateScaler read it when the receiver may be one of several.
func mostLikely(d sampled) choice {
	best := d[0]
	for _, c := range d[1:] {
		if c.P > best.P {
			best = c
		}
	}
	return best
}
