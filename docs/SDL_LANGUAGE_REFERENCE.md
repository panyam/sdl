# SDL Language Reference

## Table of Contents
1. [Introduction](#introduction)
2. [Language Philosophy](#language-philosophy)
3. [Basic Syntax](#basic-syntax)
4. [Type System](#type-system)
5. [Components](#components)
6. [Systems](#systems)
7. [Methods](#methods)
8. [Statements](#statements)
9. [Expressions](#expressions)
10. [Probabilistic Modeling](#probabilistic-modeling)
11. [Import System](#import-system)
12. [Native Extensions](#native-extensions)
13. [Common Patterns](#common-patterns)
14. [Language Limitations](#language-limitations)

## Introduction

SDL (System Design Language) is a domain-specific language for modeling and simulating distributed systems. It focuses on capturing system behavior, capacity constraints, and failure modes rather than implementation details.

## Language Philosophy

SDL is intentionally simple and limited. It is **not** a general-purpose programming language. Instead, it's designed to:

- Model system capacities and performance characteristics
- Simulate distributed system behavior under load
- Analyze bottlenecks and failure modes
- Predict system behavior without implementation

Key principles:
- **Simplicity over features**: Limited operators and control flow
- **Probabilistic by design**: Built-in support for uncertainty
- **Performance focused**: Models latency, throughput, and capacity
- **Declarative**: Describes what systems do, not how

## Basic Syntax

### Comments
```sdl
// Single-line comment

/* 
   Multi-line comment
   Can span multiple lines
*/
```

### Identifiers
- Must start with a letter or underscore
- Can contain letters, digits, and underscores
- Case-sensitive

Valid identifiers: `myComponent`, `_internal`, `Service2`, `MAX_CONNECTIONS`

### Literals
```sdl
// Integers
42
1000
-15

// Floats
3.14
100.0
-0.5

// Strings
"Hello, World!"
"Error message"

// Booleans
true
false

// Durations
10ms    // 10 milliseconds
1s      // 1 second
100us   // 100 microseconds
20ns    // 20 nanoseconds
5min    // 5 minutes
2hr     // 2 hours
```

## Type System

### Primitive Types

| Type | Description | Example |
|------|-------------|---------|
| `Int` | Integer values | `42` |
| `Float` | Floating-point values | `3.14` |
| `String` | Text values | `"hello"` |
| `Bool` | Boolean values | `true`, `false` |
| `Duration` | Time durations | `100ms`, `1s` |

### Complex Types

#### Lists
```sdl
List[Int]     // List of integers
List[String]  // List of strings
List[Bool]    // List of booleans
```

#### Tuples
```sdl
(Int, String)           // 2-tuple
(Bool, Int, String)     // 3-tuple
```

#### Outcomes
```sdl
Outcomes[Bool]          // Probabilistic boolean outcome
Outcomes[Int]           // Probabilistic integer outcome
Outcomes[(Bool, Int)]   // Probabilistic tuple outcome
```

#### Ranges
```sdl
Range[Int]              // Draws whole numbers between two bounds
Range[Float]            // Draws numbers between two bounds
Range[Duration]         // Same as Range[Float]: durations are seconds
```

See [Ranges](#ranges) for the `low .. high` syntax.

## Components

Components are the building blocks of SDL systems. They model individual services, databases, caches, or any system element.

### Basic Component
```sdl
component UserService {
    // Component body
}
```

### Native Component
Native components are implemented in the host language (Go). Each `param` names a settable field of the Go struct. A param with no default keeps the Go constructor's value, so `lib/stdlib/common.sdl` declares its natives' params without defaults:
```sdl
native component Database {
    param ConnectionPoolSize Int = 10
    param QueryTimeout Duration = 100ms
}
```

### Component Parameters
```sdl
component Cache {
    param Capacity Int = 1000
    param TTL Duration = 5min
    param HitRate Float = 0.8
}
```

A default can use the params declared above it, as in `param Shards Int = self.Capacity / 100`. A parent's arguments apply before any default runs, so `Cache(Capacity = 5000)` gives `Shards` 50. A default that refers to its own param, or to one declared below it, is a compile error (#149). A default or a child's argument that reads a param follows it at runtime too: after `sdl set arch.cache.Capacity 8000`, `Shards` becomes 80, and `uses pool = ResourcePool(Size = self.Shards)` resizes. A value set by hand on `Shards` is replaced the next time `Capacity` changes (#224).

### Component Dependencies

`uses x Foo` with no parentheses declares a dependency that the enclosing component must provide. `uses x = Foo()` creates a default instance, and `uses x = Foo(dep = y)` creates one and wires `dep` to the sibling `y`.

```sdl
component AppServer {
    uses db Database
    uses cache Cache
    
    method HandleRequest() Bool {
        // Method implementation
    }
}
```

### Parameterized Dependencies
```sdl
component WebServer {
    uses db = Database(ConnectionPoolSize = 50)
    uses cache = Cache(Capacity = 10000, HitRate = 0.9)
}
```

An argument is evaluated in the enclosing component, so it can use that component's params, as in `uses pool = ResourcePool(Size = self.Instances * self.Concurrency)`. Its type must match the param's, and an Int is accepted for a Float. The child gets its arguments before its own defaults and `uses` run (#149).

A component wired into a dependency must be the type the dependency declares. If `Store` declares `uses d Disk` and `Disk` is a component, then `Store(d = disk)` with `uses disk = MyDisk()` is a compile error, even when `MyDisk` has the same methods (#130). To accept any component with the right methods, type the dependency with an interface or a native component.

### Interfaces

An interface lists method signatures. It types a dependency that a parent wires, and any component with each of its methods satisfies it. The methods must match on parameter and return types. No `implements` clause is needed.

```sdl
interface Disk {
    method Read() Bool
    method Write() Bool
}

component Store {
    uses d Disk

    method Get() Bool {
        return self.d.Read()   // runs the wired component's Read
    }
}

component Arch {
    uses disk = MyDisk()
    uses store = Store(d = disk)
}
```

- A call through `self.d` runs the method of the component wired into `d`. The flow solver and generators follow the wired instance too.
- A native component also serves as an interface for its own methods. `uses p ResourcePool` accepts any component with an `Acquire() Bool` method.
- The check runs where the parent wires the field. `MyDisk` without `Write` gives `dependency 'store': 'd' needs Disk, but MyDisk has no method 'Write'`.
- An interface can't be constructed. `uses d = Disk()` and a system parameter typed `Disk` are compile errors.
- Interfaces declare methods only, with no params and no bodies.
- Path traces stop at the interface's method, such as `Disk.Read`, because they follow declared types (#193).

### Owned and reference fields

A `uses` field either owns its instance or refers to one a parent wires. [designs/FIELDS.md](../designs/FIELDS.md) has the design (#130, #187).

```sdl
component Cache {
    param Capacity Int = 1000          // value, copied
    uses disk = Disk(Profile = "SSD")  // owned: Cache constructs and configures it
    uses otel OtelCollector            // reference: a parent wires it
}

component Arch {
    uses collector = OtelCollector()
    uses cache = Cache(Capacity = 5000, otel = collector)
}
```

- `uses x = Foo(...)` constructs an instance, and the component owns it. A parent can't replace it, so `Cache(disk = other)` is a compile error. To make a field shareable, declare it as a reference.
- `uses x Foo` is a reference. Whoever creates the component wires it, and several components can share the instance.
- Only a constructor call constructs. `uses d = otherDisk` is a compile error, because a component is never copied.
- `uses x Foo(...)` without `=` is a syntax error. It was the owned form before #187.
- A reference field's type can be an interface (see [Interfaces](#interfaces), #188).
- Overrides name the component's own params and references only. `Cache(disk.Profile = "HDD")` stays a syntax error. A component exposes a knob as its own param instead.

### Lists of components

A List field holds several identical instances of one component, such as the servers behind a load balancer or the disks in an array (#224).

```sdl
component Farm {
    param N Int = 4
    uses boxes = List[Box](self.N, HoldTime = 10ms)  // owned: N boxes, each built with HoldTime
    uses shared List[Disk]                            // reference: a parent wires a List[Disk]
    uses log = ResourcePool(Size = 4, AvgHoldTime = 1ms)

    method Handle() Bool {
        let box = sample self.boxes   // any one box
        return box.Handle()
    }

    method WriteAll() Bool {
        for b in self.boxes {         // every box
            b.Write()
            self.log.Acquire()
        }
        return true
    }
}
```

- `List[T](count, overrides...)` constructs `count` items. Each one gets the overrides. The count is an Int and can read params, so `sdl set farm.N 8` changes it while the system runs.
- `sample xs` picks one item uniformly. `for x in xs` runs its body once for each item. `gobatch x in xs { ... }` makes one call for each item and gives a batch future to `wait`, as `gobatch n` does. `len(xs)` is the count.
- An index such as `xs[0]` into a List of components is a compile error for now. To send more traffic to some items, make them their own List and pick between the Lists:

```sdl
uses hot  = List[Shard](1)
uses rest = List[Shard](15)

method Get() Bool {
    let run = sample dist { 50 => self.hot, 50 => self.rest }   // half the traffic goes to one shard
    let s = sample run
    return s.Get()
}
```
- The items are identical, so the simulator keeps one and evaluates it at one item's rate. Everything an item owns, such as its pools and caches, sees that rate too. Flow analysis scales each call by the copies on each side: a `sample` sends one item 1/count of the calls, `for x in xs` sends every item all of them, and a shared reference that every item calls gets all of their calls.
- A path through a List reaches the item: a metric or generator on `arch.farm.boxes.cpu` reads one item's pool. A generator on `arch.farm.boxes` spreads its rate over the items. The diagram labels the item `Box ×4`, and its rates are one item's.

## Systems

A system names an architecture and the traffic and metrics to run against it. Components do all the wiring with `uses`. The system takes the top-level component as a typed parameter, and its body holds only `generator(...)` and `metric(...)` calls.

### Basic System
```sdl
component ShopArch {
    uses web = WebServer(db = database)
    uses database = Database()
}

system Shop(arch ShopArch) {
}
```

### Generators and Metrics
```sdl
system Shop(arch ShopArch) {
    generator("baseline", arch.web.HandleRequest, rate(100))
    generator("batch", arch.web.Reindex, rate(1, 5s))
    metric("request_latency", arch.web.HandleRequest, "latency", "p95", 5s)
    metric("request_count", arch.web.HandleRequest, "count", "sum", 1s)
}
```

- `generator(name, target, rate(count [, interval]) [, duration])` sends traffic to a method. `rate(100)` is 100 calls a second, and `rate(1, 5s)` is one call every 5 seconds.
- `metric(name, target, type, aggregation, window)` records a method's results. The type is `"latency"`, `"count"` or `"utilization"`.
- Both are ordinary function calls. Inference checks their arguments when the file loads.

### Configured Dependencies
```sdl
component EcommerceArch {
    uses frontend = WebServer(MaxConnections = 1000, api = api)
    uses api = APIServer(db = database, cache = redis)
    uses database = Database(ConnectionPoolSize = 100)
    uses redis = Cache(Capacity = 50000)
}

system Ecommerce(arch EcommerceArch) {
    generator("browse", arch.frontend.HandleRequest, rate(500))
}
```

## Methods

Methods define component behavior and interactions.

### Basic Method
```sdl
method ProcessRequest() {
    // Method body
}
```

### Method with Return Type
```sdl
method CheckHealth() Bool {
    return true
}
```

### Method with Complex Return
```sdl
method LookupUser() (Bool, String) {
    // Returns tuple (success, userId)
    return (true, "user123")
}
```

### Method Parameters
**Important**: In SDL, methods model behaviors, not function calls. They don't take runtime parameters:
```sdl
// SDL methods model behaviors
method GetUser() Bool {
    // No parameters - models the behavior of getting a user
}

// NOT: method GetUser(userId String) - SDL doesn't support this
```

## Statements

### Let Statement (Variable Declaration)
```sdl
let result = self.db.Query()
let success, data = self.api.Fetch()  // Tuple unpacking
```

### If Statement
```sdl
if success {
    self.cache.Store(data)
} else {
    self.logger.Error("Fetch failed")
}

// With else-if
if load > 0.9 {
    return false  // Reject request
} else if load > 0.7 {
    delay(10ms)   // Add backpressure
    return true
} else {
    return true   // Normal processing
}
```

### Return Statement
```sdl
return true
return (success, data)
return  // Void return
```

### Routing on a sampled value

Flow analysis follows a local set by `sample` from a `dist`, a param holding one, or an Int range. A test `x == k` or `x != k` gets the chance of `k`. Inside each branch, `x` holds only the values that lead there, and after the `if`, the values whose branch can fall through (#224):

```sdl
let r = sample dist { 60 => Region.US, 30 => Region.EU, 10 => Region.AP }
if r == Region.US { return self.us.Get() }   // 60% of the calls
if r == Region.EU { return self.eu.Get() }   // 30%: EU is 30 of the 40 left
return self.ap.Get()                         // 10%
```

A `dist` of components or Lists works the same way: `let s = sample dist { 70 => self.a, 30 => self.b }` sends 70% of the calls on `s` to `a`.

### For Loop
A `for` over an Int runs its body that many times. A `for` over a Bool checks the condition before each pass and stops when it's false. Locals can't be reassigned, so a Bool loop samples its condition fresh each time:
```sdl
for self.MaxTries {
    let success = self.db.Connect()
    if success {
        return true
    }
}

for sample dist { 0.1 => true  0.9 => false } {
    self.db.Connect()   // a retry, 1 time in 10
}
```

`for x in xs` runs once for each item of a List of components, with `x` bound to the item (see [Lists of components](#lists-of-components)).

Flow analysis multiplies the calls in a loop by its expected number of passes. A count gives its mean, and a `return` inside the loop ends it early with the chance its branch is taken. A Bool loop that is true with chance q runs q / (1 - q) times. A `go` or `gobatch` body counts the same way (#150).

### Switch Statement
```sdl
switch statusCode {
    200 => return true
    404 => return false
    500 => self.logger.Error("Server error")
    default => return false
}
```

## Expressions

### Member Access
```sdl
self.cache.Get(key)           // Access component dependency
result.success                // Access struct field
```

### Method Calls
```sdl
// No parameters (SDL pattern)
self.db.Query()
self.cache.Invalidate()

// Native functions can have parameters
delay(100ms)
log("Processing request")
```

### Operators

| Operators | Operands | Result |
|---|---|---|
| `+ - * /` | Int and Int | Int; `/` truncates, so `10 / 3` is 3 |
| `+ - * /` | Int or Float, at least one Float | Float |
| `%` | Int and Int | Int |
| `+` | String and String | String |
| `< <= > >=` | Int or Float | Bool |
| `== !=` | any two values of one type, enums included | Bool |
| `&& \|\|` | Bool | Bool; the right side runs only when it's needed |

Precedence follows Go, from tightest to loosest: `* / %`, then `+ -`, then comparisons, then `&&`, then `||`. An operand can't be a distribution or a range, so `(sample d) + 1` works and `d + 1` is a type error. Write `x * 1.0 / y` to divide two Ints as Floats (#148).

### Distributions (Probabilistic Values)
```sdl
// Simple distribution
dist {
    80 => true,   // 80% chance
    20 => false   // 20% chance
}

// Distribution with explicit total
dist 100 {
    70 => "success",
    20 => "retry",
    10 => "failure"
}
```

### Ranges

A range is a sampled value with two bounds, and every draw lies between them (#201):

```sdl
param Lat = 8ms .. 12ms          // uniform between the bounds
let n = sample 1 .. 3            // 1, 2 or 3
delay(sample 8ms .. 9ms .. 12ms) // a triangle with its peak at 9ms
```

- `low .. high` draws uniformly. Between two Ints it draws whole numbers, and both ends can come up.
- `low .. mode .. high` draws from a triangle that peaks at `mode`.
- The bounds can be any Int or Float expressions, such as `self.Base * 0.8 .. self.Base * 1.2`. They're evaluated each time the range is. Constant bounds out of order are a compile error, and computed ones are an evaluation error.
- A range is `Range[Int]` when every bound is an Int, and `Range[Float]` otherwise.
- `..` binds looser than arithmetic, so `a .. b + 1` means `a .. (b + 1)`.
- A range takes no operators. Sample it first.
- A `Range[T]` param accepts a plain T, which becomes the range `T .. T`. So `Hop(Lat = 10ms)` gives a fixed 10ms.
- A `dist` bucket can hold a range. The plain buckets beside it become one-point ranges, and one `sample` picks a bucket and then draws from its range:

```sdl
delay(sample dist {
    90 => 2ms,
    10 => 20ms .. 30ms .. 80ms
})
```

A two-part range can draw from a named family instead of uniformly (#202):

```sdl
delay(sample 5ms .. 500ms using lognormal(20ms, 120ms))
```

- `lognormal(median, p99)` is a log-normal curve with the given median and 99th percentile. Both numbers can be read off a latency chart.
- The bounds cut the curve off. Draws outside them are dropped and the rest of the curve is rescaled to fill the range. So the arguments describe the curve before the cut. Bounds well outside the curve's body leave the median and p99 close to the arguments. The range above draws a median near 20.7ms and a p99 near 121ms.
- A bound that cuts into the body moves them further. `15ms .. 500ms` with the same curve draws a median near 28.5ms.
- `lognormal` needs `0 < median`, `low <= median < p99 <= high`, and Float bounds, so write durations or floats. Constant arguments out of order are a compile error, and computed ones are an evaluation error.
- `using` takes no three-part range, since the mode already names the triangle.
- A family name means something only after `using`, so `let lognormal = 3` still works. An unknown name is a compile error that lists the known families.

Flow analysis uses a range's mean: `(low + high) / 2`, `(low + mode + high) / 3` for a triangle, or the cut-off curve's mean for a family. `x == k` and `x != k` on a local sampled from a `dist` or an Int range get the chance of `k` (see [Routing on a sampled value](#routing-on-a-sampled-value)). Other comparisons with a sampled value, such as `<`, split 50/50. `designs/JITTER.md` has the design.

### Sample Expression
```sdl
// Sample from a distribution
let outcome = sample dist {
    90 => true,
    10 => false
}

// Sample from a range
delay(sample 8ms .. 12ms)

// Pick one item of a List of components
let box = sample self.boxes
```

`sample` takes the whole expression to its right, so `sample d < 3` means `sample (d < 3)`. Write `(sample d) < 3` to compare the draw.

### Asynchronous Execution

#### Simple Async Operations
```sdl
// Fire and forget
go self.notificationService.Send()

// Async with block
go {
    delay(1s)
    self.cleanup.Run()
}

// Store future for later
let future = go self.slowOperation()
// ... do other work ...
let result = wait future
```

#### Batch Processing
```sdl
// Execute N operations concurrently
gobatch 10 {
    self.worker.Process()
}

// Batch with variable concurrency
component BatchProcessor {
    param Concurrency Int = 5
    
    method ProcessBatch() Bool {
        gobatch self.Concurrency {
            let item = self.queue.Dequeue()
            self.processItem(item)
        }
        return true
    }
}
```

#### Complex Async Patterns
```sdl
component ParallelService {
    uses services List[Service]

    method FanOut() Bool {
        // One call to each service, all at once
        let calls = gobatch s in self.services {
            return s.Process()
        }
        // Wait for every call to finish
        let done = wait calls using WaitAll(HttpStatusCode.Ok)
        return done == HttpStatusCode.Ok
    }
    
    method FirstToRespond() Bool {
        // Launch competing requests
        let f1 = go self.primary.Query()
        let f2 = go self.secondary.Query()
        let f3 = go self.tertiary.Query()
        
        // Return first successful response
        return wait f1, f2, f3 using WaitAny()
    }
}
```

### Wait Expression
```sdl
// Wait for single future
let future = go self.slowOperation()
let result = wait future

// Wait for multiple futures
let f1 = go self.service1.Call()
let f2 = go self.service2.Call()
let results = wait f1, f2 using WaitAll()

// Count only these codes as success
let status = wait f1, f2 using WaitAll(HttpStatusCode.Ok)

// Return at the first success
let first = wait f1, f2 using WaitAny(HttpStatusCode.Ok)

// Return once 2 of 3 replicas succeed
let acks = gobatch 3 {
    let ok = self.replicas.Acquire()
    if not ok {
        return HttpStatusCode.ServiceUnavailable
    }
    return HttpStatusCode.Ok
}
let committed = wait acks using WaitQuorum(2, HttpStatusCode.Ok)
```

`WaitAll` takes as long as the slowest future, runs a `gobatch` future once per iteration, and fails if any iteration fails (#203). `WaitQuorum(k, codes)` takes as long as the k-th fastest success, counting a `gobatch` future once per iteration, and returns `InternalError` at the reply that rules k successes out. `WaitAny` is `WaitQuorum` with k = 1 (#152). A trace shows the calls of a `gobatch` future's first iteration only. An untraced wait samples a large batch in one draw from the distribution of one iteration, so `gobatch 1000000` costs about as much as `gobatch 10` (#221). The iterations count as independent, except that a value drawn outside the batch is shared by all of them. A `return` inside a `go` block gives the future its value, so it can have a different type than the method's.

## Probabilistic Modeling

SDL's strength lies in modeling uncertainty and probabilistic behavior.

### Understanding Distributions

#### Basic Distribution Syntax
```sdl
// Simple distribution - weights are relative
dist {
    80 => true,   // 80% probability
    20 => false   // 20% probability
}

// Distribution with explicit total
dist 100 {
    75 => "success",
    20 => "retry",
    5 => "failure"
}

// Distribution with variables
let successRate = 0.95
dist {
    successRate * 100 => true,
    (1 - successRate) * 100 => false
}
```

### Modeling Failures
```sdl
method QueryDatabase() Bool {
    // Model 1% failure rate
    return sample dist {
        99 => true,
        1 => false
    }
}

// More complex failure modeling
method ResilientQuery() Bool {
    let result = sample dist {
        95 => "success",
        3 => "timeout",
        2 => "error"
    }
    
    switch result {
        "success" => return true
        "timeout" => {
            delay(1s)
            return false
        }
        "error" => return false
        default => return false
    }
}
```

### Modeling Variable Latency
```sdl
method ProcessRequest() Bool {
    // Model variable processing time
    let processingTime = sample dist {
        70 => 10ms,   // Fast path
        25 => 50ms,   // Normal path
        5 => 500ms    // Slow path
    }
    delay(processingTime)
    return true
}

// Jitter: a fresh latency between 8ms and 12ms on every call
method Hop() Bool {
    delay(sample 8ms .. 12ms)
    return true
}

// Latency that degrades with load
component AdaptiveService {
    param Load Float = 0.5
    
    method Process() Bool {
        let baseLatency = 10ms
        let loadMultiplier = 1 + (self.Load * 4)  // Up to 5x slower
        
        delay(baseLatency * loadMultiplier)
        return true
    }
}
```

### Modeling Cache Behavior
```sdl
component CacheLayer {
    param HitRate Float = 0.8
    param Capacity Int = 10000
    
    method Get() Bool {
        return sample dist 100 {
            self.HitRate * 100 => true,   // Cache hit
            (1 - self.HitRate) * 100 => false   // Cache miss
        }
    }
    
    // Cache with degradation
    method GetWithDegradation() Bool {
        // Hit rate decreases as cache fills
        let effectiveHitRate = self.HitRate * 0.9  // 90% effectiveness
        
        return sample dist {
            effectiveHitRate * 100 => true,
            (1 - effectiveHitRate) * 100 => false
        }
    }
}
```

### Modeling Complex Behaviors
```sdl
component NetworkService {
    param PacketLossRate Float = 0.001
    param LatencyDistribution = dist {
        60 => 10ms,   // Low latency
        30 => 50ms,   // Medium latency
        10 => 200ms   // High latency
    }
    
    method Send() Bool {
        // Model packet loss
        let lost = sample dist {
            self.PacketLossRate * 1000 => true,
            (1 - self.PacketLossRate) * 1000 => false
        }
        
        if lost {
            return false
        }
        
        // Model network latency
        let latency = sample self.LatencyDistribution
        delay(latency)
        
        return true
    }
}
```

## Import System

### Basic Import
```sdl
import Database from "./database.sdl"
import Cache, LoadBalancer from "./infrastructure.sdl"
```

### Import with Aliases
```sdl
import Database as DB from "./database.sdl"
import Cache as RedisCache from "./cache.sdl"
```

### Using Imported Components
```sdl
component MySystemArch {
    uses db = DB(ConnectionPoolSize = 50)
    uses cache = RedisCache(Capacity = 10000)
}

system MySystem(arch MySystemArch) {
}
```

## Native Extensions

### Native Methods
Declare methods implemented in the host language:
```sdl
native method Calculate(x Int, y Int) Int
native method Random() Float
```

### Native Aggregators
For custom wait strategies:
```sdl
native aggregator Quorum(results List[Bool], required Int) Bool
native aggregator FirstSuccess(results List[Outcomes[Bool]]) Bool
```

## Common Patterns

### Service with Cache
```sdl
component ServiceWithCache {
    uses cache Cache
    uses db Database
    
    method GetData() Bool {
        let cached = self.cache.Get()
        if cached {
            return true
        }
        
        let result = self.db.Query()
        if result {
            self.cache.Store()
        }
        return result
    }
}

// More sophisticated cache-aside pattern
component CacheAsideService {
    uses cache = Cache(HitRate = 0.85)
    uses db Database
    uses metrics MetricsCollector
    
    method Get() Bool {
        // Try cache first
        let hit = self.cache.Read()
        if hit {
            self.metrics.RecordCacheHit()
            return true
        }
        
        // Cache miss - record metric
        self.metrics.RecordCacheMiss()
        
        // Load from database
        let data = self.db.Query()
        if data {
            // Update cache for next time
            self.cache.Write()
            return true
        }
        
        return false
    }
}
```

### Retry Pattern
```sdl
method ReliableOperation() Bool {
    let attempts = 0
    for attempts < 3 {
        let success = self.service.Call()
        if success {
            return true
        }
        attempts = attempts + 1
        delay(100ms)
    }
    return false
}
```

### Circuit Breaker (Simplified)
```sdl
component ServiceWithBreaker {
    param FailureThreshold Float = 0.5
    param IsOpen Bool = false
    
    method Call() Bool {
        if self.IsOpen {
            return false  // Fast fail
        }
        
        let result = self.backend.Process()
        // In real implementation, track failures
        return result
    }
}
```

## Language Limitations

SDL has intentional limitations to maintain simplicity:

### No Binary Operators
SDL doesn't support `+`, `-`, `*`, `/`, `%`. Use native functions if needed:
```sdl
// Instead of: x + y
native method plus(a Int, b Int) Int

// Instead of: x * y  
native method multiply(a Int, b Int) Int
```

### No Runtime Method Parameters
Methods model behaviors, not function calls:
```sdl
// SDL way: Methods represent behaviors
method GetUser() Bool

// NOT supported: method GetUser(userId String)
```

### No Complex Data Structures
SDL doesn't support:
- Custom structs/classes
- Maps/dictionaries (except as native components)
- Complex data manipulation

### No State Mutation
SDL models steady-state behavior:
- No global variables
- Limited local state within methods
- Focus on probabilistic outcomes, not state machines

## Best Practices

1. **Keep Components Focused**: Each component should model one system element
2. **Use Meaningful Names**: Components and methods should clearly indicate their purpose
3. **Model Realistic Behavior**: Use actual performance data for distributions
4. **Document Assumptions**: Use comments to explain modeling decisions
5. **Test Edge Cases**: Model both normal and failure scenarios

## Example: Complete System

```sdl
// common.sdl - Shared components
native component Database {
    param ConnectionPoolSize Int = 10
    param QueryLatency Duration = 5ms
}

native component Cache {
    param HitRate Float = 0.8
    param Capacity Int = 1000
}

// service.sdl - Application service
import Database, Cache from "./common.sdl"

component APIService {
    uses cache Cache
    uses db Database
    
    method HandleRequest() Bool {
        // Check cache first
        let hit = sample dist 100 {
            80 => true,   // Cache hit rate
            20 => false
        }
        
        if hit {
            delay(1ms)  // Cache lookup time
            return true
        }
        
        // Cache miss - query database
        delay(self.db.QueryLatency)
        return sample dist {
            99 => true,   // 99% success rate
            1 => false    // 1% failure rate
        }
    }
}

// system.sdl - Complete system
component ProductionArch {
    uses api = APIService(cache = cache, db = db)
    uses cache = Cache(HitRate = 0.85, Capacity = 50000)
    uses db = Database(ConnectionPoolSize = 100)
}

system Production(arch ProductionArch) {
    generator("baseline", arch.api.HandleRequest, rate(200))
    metric("api_latency", arch.api.HandleRequest, "latency", "p95", 5s)
}
```

This reference covers the complete SDL language syntax and semantics. For specific component documentation and usage examples, see the [Component Library Reference](./COMPONENT_LIBRARY.md).