# Flow Evaluation System Design (`FlowEval`)

**Purpose:** Analytical computation of traffic flow patterns and system performance metrics without running simulations. This is the foundation for real-time dashboard updates in the workshop presentation system.

---

## 🎯 **Core Requirements**

### **Primary Function:**
Given a component.method receiving a specific input rate, compute all outbound traffic rates to downstream components.

### **Key Design Goals:**
1. **Real-time Performance:** Support live parameter changes during conference presentations
2. **Mathematical Accuracy:** Handle retry patterns, conditional flows, and resource constraints
3. **Cycle Robustness:** Gracefully handle recursive calls and feedback loops
4. **Native Component Integration:** Support both SDL and Go-implemented components

---

## 🏗️ **Architecture Overview**

### **Core FlowEval Signature:**

The string-based `FlowEval` and `FlowContext` below are the original design and were deleted in #116. The solver today is `FlowEvalRuntime` and `SolveSystemFlowsRuntime` in `flowrteval.go`, which walk component instances.

```go
// Given: component.method receiving inputRate
// Return: map of {downstreamComponent.method: outputRate}
func FlowEval(component, method string, inputRate float64, context *FlowContext) map[string]float64

type FlowContext struct {
    System *SystemDecl                    // SDL system definition
    Parameters map[string]interface{}     // Current parameter values (hitRate, poolSize, etc.)
    SuccessRates map[string]float64       // Component success rates for retry analysis
    ServiceTimes map[string]time.Duration // Component service times for queueing
    ResourceLimits map[string]int         // Pool sizes, capacities
    
    // Cycle handling configuration
    MaxRetries int                        // Limit exponential growth (recommended: 50)
    ConvergenceThreshold float64          // Fixed-point iteration threshold (recommended: 0.01)
    MaxIterations int                     // Maximum fixed-point iterations (recommended: 10)
    CallStack []string                    // Detect infinite recursion
}
```

---

## 🌊 **Flow Analysis Examples**

### **Simple 1:1 Flow:**
```sdl
method Read() Bool {
    return self.OurDisk.Read()
}
```
```go
// FlowEval("DiskServer", "Read", 5.0, ctx) returns:
// {"DiskWithCapacity.Read": 5.0}
```

### **Conditional Flow (Cache Pattern):**
```sdl
method Read() Bool {
    let cached = self.cache.Read()      // Always called: 10.0 RPS
    if cached { return true }
    return self.disk.Read()             // Called on cache miss: 2.0 RPS (20% miss rate)
}
```
```go
// FlowEval("CacheServer", "Read", 10.0, ctx) returns:
// {"Cache.Read": 10.0, "Disk.Read": 2.0}  // Assuming 80% cache hit rate
```

### **Retry Flow (Exponential Pattern):**
```sdl
method ReadWithRetry() Bool {
    for i in 3 {
        let result = self.disk.Read()   // May fail and retry
        if result { return true }
    }
    return false
}
```
```go
// FlowEval("RetryServer", "ReadWithRetry", 5.0, ctx) returns:
// {"Disk.Read": 6.25}  // Expected calls = 1 + 0.3 + 0.09 = 1.39 (assuming 70% success rate)
```

### **Batch Processing:**
```sdl
method ProcessBatch() Bool {
    for item in self.batchSize {  // batchSize = 10
        self.processor.Process(item)
    }
}
```
```go
// FlowEval("BatchProcessor", "ProcessBatch", 5.0, ctx) returns:
// {"Processor.Process": 50.0}  // 5 batches/sec × 10 items/batch = 50 items/sec
```

---

## 🧮 **Mathematical Flow Computation**

### **Core Algorithm:**
```go
func (fc *FlowContext) FlowEval(component, method string, inputRate float64) map[string]float64 {
    outflows := make(map[string]float64)
    
    // Get method definition from SDL AST
    methodDecl := fc.getMethodDecl(component, method)
    
    // Analyze method body for call patterns
    for _, stmt := range methodDecl.Body.Statements {
        flows := fc.analyzeStatement(stmt, inputRate)
        fc.mergeFlows(outflows, flows)
    }
    
    return outflows
}
```

### **Conditional Analysis:**
```go
func (fc *FlowContext) analyzeConditional(ifStmt *IfStmt, inputRate float64) map[string]float64 {
    // Determine condition probability from parameters or heuristics
    conditionProb := fc.evaluateConditionProbability(ifStmt.Condition)
    
    // Analyze both branches with probability-weighted rates
    thenFlows := fc.analyzeStatement(ifStmt.Then, inputRate * conditionProb)
    elseFlows := fc.analyzeStatement(ifStmt.Else, inputRate * (1 - conditionProb))
    
    return fc.mergeFlows(thenFlows, elseFlows)
}
```

### **Sampled values (#224, `flowdist.go`):**
`FlowScope.Sampled` maps a local to the values a `sample` can give it, each with its chance. It covers a local sampled from a `dist`, a param holding one, an Int range, or a List.
- `x == k` and `x != k` take the chance of `k`. Each `if` branch sees only the values that reach it, and the statements after the `if` see the values that fall through.
- A call on a sampled local charges each component its chance times `callScale`.
- Only Int, enum, component and List types are tracked. Tracking Bool cost up to 24% more allocations on the Flows benchmarks for no gain.
- A loop's measuring pass snapshots `Sampled` and restores it afterwards.

### **Retry Analysis with Exponential Limiting:**
```go
func (fc *FlowContext) computeExpectedRetries(successRate float64, maxRetries int) (float64, string) {
    // Option 1: Reasonable cap on max retries to prevent absurd inputs
    warning := ""
    if maxRetries > 50 {
        maxRetries = 50
        warning = "Capped max retries at 50"
    }
    
    // Geometric series: 1 + (1-p) + (1-p)² + ... + (1-p)^(n-1)
    if successRate >= 1.0 {
        return 1.0, warning
    }
    
    failureRate := 1.0 - successRate
    var expectedCalls float64
    
    if maxRetries == 0 {
        expectedCalls = 1.0 / successRate  // Infinite retries
    } else {
        numerator := 1.0 - math.Pow(failureRate, float64(maxRetries))
        expectedCalls = numerator / successRate
    }
    
    // Option 2: Detect pathological results and cap them
    if expectedCalls > 20.0 {
        return 20.0, "Pathological retry pattern detected, capped at 20x"
    }
    
    return expectedCalls, warning
}
```

---

## 🔄 **Cycle Resolution Strategies**

### **Problem: Recursive Calls and Feedback Loops**

**Direct Cycle Example:**
```sdl
component A {
    uses b B
    method Process() Bool {
        if (failed) {
            return self.b.Retry()  // A → B
        }
        return true
    }
}

component B {  
    uses a A
    method Retry() Bool {
        return self.a.Process()  // B → A (cycle!)
    }
}
```

### **Solution: Fixed-Point Iteration (Primary)**
```go
func (fc *FlowContext) SolveSystemFlows(entryPoints map[string]float64) map[string]float64 {
    arrivalRates := make(map[string]float64)
    
    // Initialize with entry points
    for component, rate := range entryPoints {
        arrivalRates[component] = rate
    }
    
    // Iterate until convergence
    for iteration := 0; iteration < fc.MaxIterations; iteration++ {
        oldRates := copyMap(arrivalRates)
        
        // Update success rates based on current loads (affects retry patterns)
        fc.updateSuccessRates(arrivalRates)
        
        // Recompute outgoing flows for each component
        newRates := make(map[string]float64)
        for component, inRate := range arrivalRates {
            outflows := fc.FlowEval(component, "method", inRate)
            for target, outRate := range outflows {
                newRates[target] += outRate
            }
        }
        
        // Check convergence (all rates changed by < 1%)
        maxChange := 0.0
        for component := range arrivalRates {
            change := math.Abs(newRates[component] - oldRates[component])
            if change > maxChange {
                maxChange = change
            }
        }
        
        if maxChange < fc.ConvergenceThreshold {
            return newRates  // Converged!
        }
        
        // Apply damping to prevent oscillation
        for component := range arrivalRates {
            arrivalRates[component] = oldRates[component] + 0.5*(newRates[component] - oldRates[component])
        }
    }
    
    log.Warn("Fixed-point iteration did not converge after %d iterations", fc.MaxIterations)
    return arrivalRates  // Best approximation
}
```

### **Solution: Call Stack Limiting (Fallback)**
```go
func (fc *FlowContext) FlowEvalWithCallStack(component, method string, inputRate float64) map[string]float64 {
    callKey := fmt.Sprintf("%s.%s", component, method)
    
    // Detect direct cycles
    if fc.isInCallStack(callKey) {
        log.Debug("Cycle detected: %s, breaking recursion", callKey)
        return map[string]float64{}  // Break cycle
    }
    
    // Prevent infinite recursion
    if len(fc.CallStack) >= 20 {
        log.Warn("Maximum call depth reached, stopping recursion")
        return map[string]float64{}
    }
    
    // Add to call stack and proceed
    fc.CallStack = append(fc.CallStack, callKey)
    defer func() { fc.CallStack = fc.CallStack[:len(fc.CallStack)-1] }()
    
    return fc.FlowEval(component, method, inputRate)
}
```

### **When to Use Each Approach:**
- **Fixed-Point Iteration:** Retry loops, feedback systems, complex interdependencies
- **Call Stack Limiting:** Rapid prototyping, debugging, when fixed-point fails to converge

---

## 🔧 **Parameter Dependencies**

### **Three Approaches Analyzed:**

#### **Strategy 1: Parameter Snapshot (Recommended for Initial Implementation)**
```go
func (fe *FlowEvaluator) ComputeFlows() map[string]float64 {
    snapshot := fe.freezeParameters()  // {hitRate: 0.8, poolSize: 10, etc.}
    flows := fe.analyzeWithFrozenParams(snapshot)
    return flows
}
```

**Pros:**
- Simple to implement and debug
- Predictable behavior - same inputs always give same outputs
- Fast computation - single pass through the system
- Perfect for demo scenarios where parameters change every 1-5 seconds

**Cons:**
- Ignores feedback loops (e.g., load affecting cache hit rates)
- Less realistic than systems with dynamic parameters

**When to Use:** Initial implementation, educational demos, systems without strong parameter interdependencies

#### **Strategy 2: Dependency Graph (For Specific Relationships)**
```go
type ParameterDependency struct {
    parameter string      // "cache.effectiveHitRate"
    dependsOn []string   // ["cache.load", "cache.configuredHitRate"]  
    computeFunc func(deps map[string]interface{}) interface{}
}

// Example: effectiveHitRate = configuredHitRate * (1.0 - overloadPenalty(load))
```

**When to Use:** When you have specific, well-understood parameter relationships to model

#### **Strategy 3: Multi-Pass Resolution (For Complex Feedback)**
```go
func (fe *FlowEvaluator) ResolveSystem() {
    for iteration := 0; iteration < 5; iteration++ {
        fe.updateParametersBasedOnLoad()    // Hit rates, success rates
        fe.recomputeFlows()                 // Traffic patterns
        if fe.parametersConverged() { break }
    }
}
```

**When to Use:** Complex systems with multiple feedback loops, advanced modeling scenarios

### **Migration Path:**
1. Start with Strategy 1 (Parameter Snapshot)
2. Add Strategy 2 for specific parameter relationships  
3. Upgrade to Strategy 3 when modeling complex feedback systems

---

## 🎭 **Native Component Integration**

### **Problem:**
Native Go components are "black boxes" to FlowEval. We need visibility into their traffic patterns without running simulations.

### **Solution: FlowAnalyzable Interface**
```go
type FlowAnalyzable interface {
    GetFlowPattern(methodName string, inputRate float64, params map[string]interface{}) FlowPattern
}

type FlowPattern struct {
    // Output traffic to other components
    Outflows map[string]float64     // {"disk.Read": 5.0, "cache.Read": 10.0}
    
    // Method behavior characteristics  
    SuccessRate float64             // 0.0 - 1.0
    Amplification float64           // outputRate / inputRate
    
    // Optional: detailed conditional flows
    ConditionalFlows []ConditionalFlow
}

type ConditionalFlow struct {
    Condition string                // "cache_miss", "retry", "batch_processing"
    Probability float64             // 0.0 - 1.0  
    Outflows map[string]float64
}
```

### **Example Implementations:**

#### **ResourcePool (Leaf Component):**
```go
func (rp *ResourcePool) GetFlowPattern(methodName string, inputRate float64, params map[string]interface{}) FlowPattern {
    switch methodName {
    case "Acquire":
        utilization := inputRate * rp.serviceTime.Seconds() / float64(rp.size)
        successRate := computeMMcSuccessRate(utilization)
        
        return FlowPattern{
            Outflows: map[string]float64{},  // ResourcePool is a leaf node
            SuccessRate: successRate,
            Amplification: 1.0,
        }
    }
    return FlowPattern{}
}
```

#### **Cache (Conditional Component):**
```go
func (cache *Cache) GetFlowPattern(methodName string, inputRate float64, params map[string]interface{}) FlowPattern {
    switch methodName {
    case "Read":
        hitRate := cache.hitRate
        
        return FlowPattern{
            Outflows: map[string]float64{
                "disk.Read": inputRate * (1.0 - hitRate),  // Only on cache miss
            },
            SuccessRate: 1.0,
            Amplification: 1.0,
            ConditionalFlows: []ConditionalFlow{
                {
                    Condition: "cache_hit", 
                    Probability: hitRate,
                    Outflows: map[string]float64{},
                },
                {
                    Condition: "cache_miss",
                    Probability: 1.0 - hitRate, 
                    Outflows: map[string]float64{"disk.Read": inputRate},
                },
            },
        }
    }
    return FlowPattern{}
}
```

### **Integration with FlowEvaluator:**
```go
func (fe *FlowEvaluator) analyzeNativeCall(component, method string, inputRate float64) map[string]float64 {
    nativeComp := fe.getNativeComponent(component)
    
    if flowAnalyzable, ok := nativeComp.(FlowAnalyzable); ok {
        pattern := flowAnalyzable.GetFlowPattern(method, inputRate, fe.getComponentParams(component))
        return pattern.Outflows
    }
    
    // Fallback: assume no outflows (leaf component)
    log.Warn("Component %s doesn't implement FlowAnalyzable, assuming leaf node", component)
    return map[string]float64{}
}
```

---

## 🎪 **Workshop Integration**

### **Real-time Dashboard Updates:**
```javascript
// User changes load generation in web UI
apiCall('/api/generate', {target: 'server.Read', rate: 10})

// FlowEval computes system-wide impact instantly:
flowResults = FlowEval("server", "Read", 10.0, context)
// Returns: {"disk.Read": 10.0, "pool.Acquire": 10.0}

// All downstream metrics update immediately:
// - Disk utilization: 50% → 100%  
// - Queue length: 0.5 → ∞ (overloaded!)
// - Wait time: 2ms → ∞
```

### **Parameter Sensitivity Analysis:**
```javascript
// User modifies cache hit rate
apiCall('/api/set', {path: 'cache.HitRate', value: 0.9})

// FlowEval recomputes traffic flows:
oldFlows = {"cache": 10.0, "disk": 2.0}  // 80% hit rate
newFlows = {"cache": 10.0, "disk": 1.0}  // 90% hit rate

// Dashboard shows immediate impact:
// - Disk load drops 50%
// - System-wide latency improves
```

---

## 🚀 **Performance Characteristics**

### **Computational Complexity:**
- **Simple Systems:** O(components × methods) - typically 10-50ms
- **Complex Systems:** O(components² × call_depth) - typically 50-200ms  
- **Cyclic Systems:** O(iterations × components × methods) - typically 100-500ms

### **Target Performance (Workshop Use Case):**
- **Parameter changes:** Every 1-5 seconds (user-paced)
- **Acceptable latency:** < 500ms for real-time feedback
- **Current estimates:** Well within acceptable range for 50-component systems

### **Optimization Strategies:**
```go
type FlowCache struct {
    parameterHash string                           // Hash of current parameters
    cachedFlows   map[string]map[string]float64   // Cached flow results
    dirty         bool                            // Invalidation flag
}

func (fc *FlowCache) GetFlowsIfValid(paramHash string) (map[string]map[string]float64, bool) {
    if fc.parameterHash == paramHash && !fc.dirty {
        return fc.cachedFlows, true
    }
    return nil, false
}
```

---

## 📊 **Current Implementation Status**

### **✅ Completed Core Implementation:**
- **Component Standardization:** All components follow consistent initialization patterns
- **Iterative Flow Solver:** Fixed-point computation with convergence detection and damping
- **Back-Pressure Modeling:** Success rate degradation under high utilization
- **Native Component Integration:** FlowAnalyzable interface with ResourcePool and MM1Queue
- **Multi-Component Dependencies:** A→C, B→C scenarios correctly aggregate loads
- **Runtime-Based Analysis:** FlowEval now uses actual ComponentInstance objects instead of string lookups

### **🎯 Core FlowEval Implementation:**
- **Legacy String-Based:** `runtime/floweval.go` (being phased out)
  - `SolveSystemFlows(entryPoints, context)` - String-based flow computation ✅
  - `FlowEval(component, method, inputRate, context)` - String-based component analysis ✅
  
- **New Runtime-Based:** `runtime/flowrteval.go` ✅
  - `SolveSystemFlowsRuntime(generators, scope)` - Runtime component flow computation ✅
  - `FlowEvalRuntime(component, method, inputRate, scope)` - ComponentInstance-based analysis ✅
  - Uses actual instantiated component graph from SimpleEval
  - No duplicate component instances or parameter tracking
  
- **Supporting Infrastructure:**
  - `runtime/ratemap.go` - Type-safe rate tracking per ComponentInstance ✅
  - `runtime/flowscope.go` - Runtime traversal context with environment ✅
  - `FlowAnalyzable` interface - Native component flow pattern reporting ✅

### **🚀 Advanced Features:**
- **Fixed-Point Iteration:** Converges in 7-12 iterations with 0.5 damping factor
- **Back-Pressure Effects:** Components report degraded performance under overload
- **Success Rate Modeling:** ResourcePool drops to 10% success under 15x capacity overload
- **Load Aggregation:** Multiple upstream components correctly combine at shared downstream
- **Convergence Detection:** Configurable threshold (default 0.01) with max iterations (default 10)

### **🧪 Validated Scenarios:**
- **High Load:** A(100 RPS) + B(200 RPS) → C(300 RPS), success rate 10%
- **Low Load:** A(5 RPS) + B(5 RPS) → C(10 RPS), success rate 100%
- **Native Components:** ResourcePool and MM1Queue implement realistic performance degradation
- **Convergence:** System reaches stable state with damped oscillation prevention

---

## 🎯 **Implementation Roadmap**

### **✅ Phase 1: Back-Pressure & Convergence (COMPLETED)**
- [x] Implement iterative fixed-point solver for true convergence
- [x] Add back-pressure propagation for capacity-limited components  
- [x] Enhance component integration with performance feedback loops
- [x] Test with multi-component dependency scenarios (A→C, B→C case)

### **✅ Phase 2: Native Component Integration (COMPLETED)**
- [x] Implement FlowAnalyzable interface for ResourcePool, Queue, etc.
- [x] Add performance models that compute latency based on arrival rates
- [x] Integration with existing capacity modeling (M/M/c, M/M/1)
- [x] Graceful handling of non-flow-analyzable components via NWBase wrapper

### **✅ Phase 3: Runtime-Based Flow Analysis (COMPLETED - June 2025)**
- [x] Migrated from string-based to ComponentInstance-based flow tracking
- [x] Created RateMap for type-safe rate tracking per component instance
- [x] Implemented FlowScope for runtime traversal with environment context
- [x] Statement analysis now resolves actual component instances from environment
- [x] Fixed-point iteration using runtime component references
- [x] Smart wrapper pattern - NWBase provides default flow behavior for all components

### **✅ Phase 4: Migration & Cleanup (COMPLETED)**
- [x] The string-based solver (`floweval.go`, `FlowContext`) is deleted (#116). Its runtime assertions moved to `flowrteval_native_test.go`.

### **🔮 Phase 4: Advanced Flow Analysis**
- [ ] Confidence bounds and uncertainty propagation
- [ ] Performance optimization and result caching
- [ ] Non-linear dependency modeling (cache hit rates, load balancing)
- [ ] Timeout and circuit breaker pattern support

### **🎪 Phase 5: Dashboard Integration**
- [ ] Real-time flow visualization in web interface
- [ ] Interactive parameter sensitivity analysis
- [ ] Live workshop demonstration capabilities
- [ ] Performance bottleneck identification and recommendations

---

## 🎓 **Key Implementation Learnings (June 2025)**

### **Runtime vs Static Analysis:**
- **Problem:** Original implementation created duplicate component instances and maintained separate parameter maps
- **Solution:** Use actual ComponentInstance objects from SimpleEval's instantiated system
- **Benefits:** No duplication, consistent parameters, type-safe references

### **Smart Wrapper Pattern:**
- **Problem:** Requiring all components to implement FlowAnalyzable was too restrictive
- **Solution:** NWBase wrapper provides smart defaults for non-flow-aware components
- **Pattern:** Decorator that adds behavior without modifying core components
- **Default:** Non-flow-aware components treated as leaf nodes with infinite capacity

### **Environment-Based Resolution:**
- **Challenge:** Converting string targets ("db.Query") to ComponentInstance references
- **Solution:** Use FlowScope's environment to resolve dependency names to actual instances
- **Future:** Support for nested component paths (e.g., "cache.inner.store")

### **Two-Phase Convergence:**
- **Phase 1:** Flow propagation through component graph
- **Phase 2:** Back-pressure adjustment based on arrival rates
- **Damping:** 0.5 factor prevents oscillation, typically converges in 7-12 iterations

---

**Last Updated:** Runtime-Based Flow Analysis Complete (June 2025)
**Next Priority:** Migration of existing code to new runtime-based approach

---

## 🔬 **Current Challenges and Design Decisions (June 2025)**

### **1. SimpleEval vs FlowEval Relationship**

**Core Challenge:** Should FlowEval reuse SimpleEval's evaluation engine?

**Analysis:**
- SimpleEval executes one concrete path through code (like a debugger)
- FlowEval needs to analyze all possible paths statistically
- They have fundamentally different evaluation semantics

**Attempted Approaches:**
1. **Multiple SimpleEval Runs**: Run SimpleEval many times with different random seeds
   - Problem: Expensive and might miss low-probability paths
   
2. **Deterministic Sampling**: Make sample() calls deterministic to explore all paths
   - Problem: Combinatorial explosion (3 samples × 10 buckets = 1000 combinations)
   - Real issue: Only need 8 control flow paths (2³), not 1000 sample combinations
   
3. **Path-Based Analysis**: Track only control flow paths, not all sample combinations
   - Problem: Hard to work backwards from arbitrary conditions to probabilities
   - Example: `if sample(errors) == Error.NetworkTimeout` requires constraint solving
   - Distributions aren't just binary - could be enums with complex conditions

**Current Decision:** Keep FlowEval separate with its own abstract interpretation that tracks probability distributions instead of concrete values.

### **2. Delay-Aware Flow Analysis**

**Challenge:** How should delays affect flow propagation and capacity modeling?

**Current State:**
- FlowEval detects `delay()` calls but doesn't use them for capacity modeling
- Flows propagate without considering if components can handle the load
- Missing the feedback loop where high arrival rates → increased delays → backpressure → reduced effective rates

**Proposed Architecture:**
```go
// In FlowEval's iterative solver:
for iteration := 0; iteration < maxIterations; iteration++ {
    // Phase 1: Propagate flows (current behavior)
    newRates := propagateFlows(currentRates)
    
    // Phase 2: Capacity adjustment based on delays (NEW)
    for component, method, rate := range newRates {
        serviceTime := getServiceTime(component, method)  // From delay() analysis
        capacity := 1.0 / serviceTime  // Single-threaded assumption
        
        if rate > capacity {
            // Component is overloaded - apply backpressure
            successRate = degradeSuccessRate(rate, capacity)
            // This affects downstream flows in next iteration
        }
    }
}
```

**Design Decision:** Add capacity-aware flow adjustment in Phase 2 of the solver, using delay information to calculate component capacity limits.

### **3. Cache Hit Rate Bug**

**Issue:** Cache with 80% hit rate shows ~99 RPS to database instead of expected ~20 RPS

**Root Cause Analysis:**
- Cache hit rate correctly set to 0.80
- Variable tracking correctly identifies 'cached' with 0.80 success rate
- Conditional evaluation uses the tracked 0.80 probability
- BUT: Iterative solver accumulates flows across iterations

**Problem:** Scope state (variable outcomes, success rates) persists across iterations, causing incorrect accumulation.

**Solution:** Create fresh scope for each iteration:
```go
// Create a fresh scope for this iteration to avoid state pollution
iterScope := NewFlowScope(scope.SysEnv)
iterScope.ArrivalRates = scope.ArrivalRates.Copy()
iterScope.SuccessRates = NewRateMap() // Fresh success rates
iterScope.FlowEdges = scope.FlowEdges   // Share for visualization
```

### **4. Native Method Flow Analysis**

**Design Decision:** Separate registry for flow-analyzable native methods

**Rationale:**
- Not all native methods need flow analysis
- Keeps execution (SimpleEval) and analysis (FlowEval) concerns separate
- Allows different evaluation engines to have different method subsets

**Implementation:**
```go
var flowNativeMethods = map[string]*FlowNativeMethodInfo{
    "delay": {
        HasDelay: true,
        ExtractDelay: func(args []Expr) core.Duration { ... }
    }
}
```

---

## 📐 **Architecture Principles**

### **1. Separation of Concerns**
- **SimpleEval**: Concrete execution with real values (single path)
- **FlowEval**: Statistical analysis of all paths (probability distributions)
- Don't mix execution and analysis logic - they have different semantics

### **2. Probabilistic Abstraction**
- Variables hold success rates/probabilities, not concrete values
- Conditions evaluate to probabilities, not booleans
- Flows split based on conditional probabilities
- All paths are explored with their respective weights

### **3. Component Reuse**
- Use ComponentInstance from SimpleEval (no duplication)
- Leverage NWBase wrapper for smart defaults
- Share type system and AST structures
- But maintain separate evaluation semantics

### **4. Iterative Convergence**
- Start with entry point rates
- Propagate flows through system
- Adjust for capacity constraints
- Iterate until steady state
- Use damping to prevent oscillation

---

## 🎯 **Implementation Strategy**

### **Current Approach (June 2025)**
FlowEval maintains its own evaluation engine because:
1. It needs to explore all paths, not just one
2. It tracks probability distributions, not concrete values
3. It models system-wide steady state, not single execution

### **Key Components:**
- **FlowScope**: Maintains evaluation context with fresh state per iteration
- **RateMap**: Tracks component/method → rate mappings
- **FlowEdges**: Records flow paths for visualization
- **VariableOutcomes**: Tracks each local's expectation, a Bool's chance of being true or a number's mean, for conditions and loop counts (#150)

### **Future Considerations:**
1. **Shared Evaluation Infrastructure**: Could extract common AST walking logic
2. **Pluggable Samplers**: SimpleEval could accept custom samplers for different modes
3. **Hybrid Approach**: Use SimpleEval for component behavior, custom logic for flow aggregation

But for now, keeping them separate maintains clarity and avoids over-engineering.

---

## 🚨 **Current Limitations (June 2025)**

### **1. Early Return Control Flow**
**Issue**: FlowEval doesn't properly handle early returns in conditional branches.

**Example**:
```sdl
if cached {
    return true  // Early return
}
// This code is analyzed as unconditional!
// Should only see (1 - cache_hit_rate) of traffic
database.Query()
```

**Impact**: Overestimates downstream traffic. A cache with 80% hit rate sends ~99% of traffic to database instead of 20%.

**Workaround**: Use explicit else blocks or manually adjust arrival rates.

### **2. Delay-Based Capacity Modeling**
**Issue**: FlowEval detects delays but doesn't use them for capacity constraints.

**Impact**: No backpressure modeling - components appear to have infinite capacity.

**Workaround**: Manually set arrival rates based on known capacity limits.

### **3. Complex Control Flow**
**Issue**: Limited support for:
- Multiple early returns at different nesting levels
- Switch/case statements with different flow rates
- Exception handling paths
- Nested conditionals with correlated probabilities

**Impact**: Flow rates may be significantly off for complex business logic.

### **4. State-Dependent Flows**
**Issue**: Cannot model flows that depend on runtime state (e.g., circuit breakers, rate limiters).

**Impact**: Static analysis assumes all paths are always available.

### **Acceptable For:**
- Simple request/response patterns
- Basic conditional flows with explicit else blocks
- Fan-out/fan-in patterns
- Initial system sizing (overestimation is conservative)

### **Not Suitable For:**
- Production capacity planning
- Cost optimization (overestimates lead to overprovisioning)
- Complex business logic with many conditional paths
- Systems with dynamic flow control

---

## 🔄 **Flow Evaluation Strategies**

### **Current Strategies:**
1. **String-Based FlowEval** (legacy)
   - Original implementation
   - Being phased out

2. **Runtime-Based FlowEval** (current)
   - Uses ComponentInstance objects
   - Handles basic conditionals
   - Overestimates due to control flow limitations

### **Planned Strategies:**
1. **Control-Flow Aware**
   - Tracks early returns and their impact
   - More accurate conditional flow analysis
   - Handles complex nesting

2. **Capacity-Aware**
   - Uses delay information for capacity limits
   - Models backpressure and queue buildup
   - Degrades success rates under load

3. **Monte Carlo Simulation**
   - Run SimpleEval many times with different random seeds
   - Statistically analyze flow patterns
   - More accurate but computationally expensive

4. **Feedback-Based**
   - Start with initial estimates
   - Run SimpleEval and observe actual flows
   - Adjust estimates based on observations
   - Converges to accurate values over time

5. **ML-Based**
   - Train on historical flow data
   - Predict flows based on system topology
   - Handles complex patterns

### **Strategy Selection:**
- **Default**: Use Runtime-Based FlowEval for initial estimates
- **Manual Override**: Users can set arrival rates directly
- **CLI Command**: `sdl flows apply <strategy>` to switch strategies
- **Validation**: Compare predicted vs actual flows during simulation